// Package result provides a disk-backed grid. Only a small page of rows is cached.
package result

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Cell struct {
	Text   string  `json:"text,omitempty"`
	Null   bool    `json:"null,omitempty"`
	Binary *[]byte `json:"binary,omitempty"`
}

func BinaryCell(value []byte) Cell {
	if value == nil {
		value = []byte{}
	}
	return Cell{Binary: &value}
}

func (c Cell) DisplayText() string {
	if c.Binary != nil {
		return "0x" + hex.EncodeToString(*c.Binary)
	}
	return c.Text
}

type jsonBinary struct {
	Base64 []byte `json:"base64"`
}

type Store struct {
	mu          sync.Mutex
	dir         string
	data, index *os.File
	writer      *bufio.Writer
	offset      int64
	count       int
	flushed     int
	writeErr    error
	cacheStart  int
	cache       [][]Cell
	Columns     []string
}

func New(columns []string) (*Store, error) {
	dir, e := os.MkdirTemp("", "esquema-results-*")
	if e != nil {
		return nil, e
	}
	s := &Store{dir: dir, Columns: columns, cacheStart: -1}
	s.data, e = openResultScratch(filepath.Join(dir, "rows.jsonl"))
	if e == nil {
		s.index, e = openResultScratch(filepath.Join(dir, "offsets"))
	}
	if e != nil {
		s.Close()
		return nil, e
	}
	s.writer = bufio.NewWriterSize(s.data, 64*1024)
	return s, nil
}
func (s *Store) Append(row []Cell) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writer == nil {
		return os.ErrClosed
	}
	if s.writeErr != nil {
		return s.writeErr
	}
	b, e := json.Marshal(row)
	if e != nil {
		return e
	}
	var offset [8]byte
	binary.LittleEndian.PutUint64(offset[:], uint64(s.offset))
	if _, e = s.index.Write(offset[:]); e != nil {
		s.writeErr = e
		return e
	}
	b = append(b, '\n')
	if _, e = s.writer.Write(b); e != nil {
		s.count = s.flushed
		s.writeErr = e
		return e
	}
	s.offset += int64(len(b))
	s.count++
	return nil
}
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flushLocked()
}
func (s *Store) flushLocked() error {
	if s.writer == nil {
		return os.ErrClosed
	}
	if err := s.writer.Flush(); err != nil {
		s.count = s.flushed
		s.writeErr = err
		return err
	}
	s.flushed = s.count
	return s.writeErr
}
func (s *Store) Count() int { s.mu.Lock(); defer s.mu.Unlock(); return s.count }
func (s *Store) Row(n int) ([]Cell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writer == nil {
		return nil, os.ErrClosed
	}
	if n < 0 || n >= s.count {
		return nil, io.EOF
	}
	if n >= s.cacheStart && n < s.cacheStart+len(s.cache) {
		return s.cache[n-s.cacheStart], nil
	}
	if n >= s.flushed {
		if err := s.flushLocked(); err != nil && n >= s.flushed {
			return nil, err
		}
	}
	start := n / 128 * 128
	var off [8]byte
	if _, e := s.index.ReadAt(off[:], int64(start)*8); e != nil {
		return nil, e
	}
	r := bufio.NewReader(io.NewSectionReader(s.data, int64(binary.LittleEndian.Uint64(off[:])), s.offset))
	s.cache = nil
	s.cacheStart = start
	for j := start; j < s.flushed && j < start+128; j++ {
		b, e := r.ReadBytes('\n')
		if e != nil {
			return nil, e
		}
		var row []Cell
		if e = json.Unmarshal(b, &row); e != nil {
			return nil, e
		}
		s.cache = append(s.cache, row)
	}
	return s.cache[n-start], nil
}
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data != nil {
		s.data.Close()
	}
	if s.index != nil {
		s.index.Close()
	}
	if s.dir != "" {
		os.RemoveAll(s.dir)
	}
	s.writer = nil
	s.data = nil
	s.index = nil
	s.dir = ""
	s.cache = nil
}
func (s *Store) Export(path, format string) error {
	return s.ExportContext(context.Background(), path, format)
}

// ExportContext preserves literal CSV text and JSON for existing consumers.
func (s *Store) ExportContext(ctx context.Context, path, format string) error {
	return s.exportContext(ctx, path, format, false, nil, 0, len(s.Columns), false, false)
}

// ExportSpreadsheetContext makes CSV fields safe to open in spreadsheet apps.
// JSON remains unchanged because it is not a spreadsheet-oriented format.
func (s *Store) ExportSpreadsheetContext(ctx context.Context, path, format string) error {
	return s.exportContext(ctx, path, format, true, nil, 0, len(s.Columns), false, false)
}

// ExportProjectionContext exporta las columnas [first, end) y las filas en el orden indicado.
// Si rows es nil, exporta todas las filas en el orden original.
func (s *Store) ExportProjectionContext(ctx context.Context, path, format string, spreadsheetSafe bool, rows []int, first, end int) error {
	return s.exportContext(ctx, path, format, spreadsheetSafe, rows, first, end, true, false)
}

// ExportProjectionWithCSVBOMContext exporta la proyección con un BOM UTF-8 solo en CSV.
func (s *Store) ExportProjectionWithCSVBOMContext(ctx context.Context, path, format string, spreadsheetSafe bool, rows []int, first, end int) error {
	return s.exportContext(ctx, path, format, spreadsheetSafe, rows, first, end, true, true)
}

func (s *Store) exportContext(ctx context.Context, path, format string, spreadsheetSafe bool, rows []int, first, end int, projected, csvBOM bool) error {
	if first < 0 || end < first || end > len(s.Columns) {
		return fmt.Errorf("export: invalid column range [%d, %d)", first, end)
	}
	if projected {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	columns := s.Columns[first:end]
	rowCount := func() int {
		if rows != nil {
			return len(rows)
		}
		return s.Count()
	}
	readRow := func(i int) ([]Cell, error) {
		if rows != nil {
			i = rows[i]
		}
		r, err := s.Row(i)
		if err != nil {
			return nil, err
		}
		if !projected {
			return r, nil
		}
		if end > len(r) {
			return nil, fmt.Errorf("export: column range [%d, %d) exceeds row %d width %d", first, end, i, len(r))
		}
		return r[first:end], nil
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	success := false
	defer func() {
		f.Close()
		if !success {
			os.Remove(path)
		}
	}()
	w := bufio.NewWriter(f)
	switch format {
	case "csv":
		if csvBOM {
			if _, e = w.WriteString("\xef\xbb\xbf"); e != nil {
				return e
			}
		}
		c := csv.NewWriter(w)
		headers := columns
		if spreadsheetSafe {
			headers = spreadsheetSafeRecord(headers)
		}
		if e = c.Write(headers); e != nil {
			return e
		}
		for i := 0; i < rowCount(); i++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			r, e := readRow(i)
			if e != nil {
				return e
			}
			v := make([]string, len(r))
			for j, x := range r {
				if x.Null {
					v[j] = `\N`
				} else {
					v[j] = x.DisplayText()
					if strings.HasPrefix(v[j], `\`) {
						v[j] = `\` + v[j]
					}
				}
			}
			if spreadsheetSafe {
				v = spreadsheetSafeRecord(v)
			}
			if len(v) == 1 && v[0] == "" {
				c.Flush()
				if e = c.Error(); e != nil {
					return e
				}
				if _, e = w.WriteString("\"\"\n"); e != nil {
					return e
				}
				continue
			}
			if e = c.Write(v); e != nil {
				return e
			}
		}
		c.Flush()
		if e = c.Error(); e != nil {
			return e
		}
	case "json":
		// A column array plus row arrays preserves duplicate column names and SQL NULL.
		cols, _ := json.Marshal(columns)
		if _, e = fmt.Fprintf(w, "{\"columns\":%s,\"rows\":[", cols); e != nil {
			return e
		}
		for i := 0; i < rowCount(); i++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			r, e := readRow(i)
			if e != nil {
				return e
			}
			v := make([]any, len(r))
			for j, x := range r {
				switch {
				case x.Null:
				case x.Binary != nil:
					v[j] = jsonBinary{Base64: *x.Binary}
				default:
					v[j] = x.Text
				}
			}
			b, e := json.Marshal(v)
			if e != nil {
				return e
			}
			if i > 0 {
				if e = w.WriteByte(','); e != nil {
					return e
				}
			}
			if _, e = w.Write(b); e != nil {
				return e
			}
		}
		if _, e = w.WriteString("]}\n"); e != nil {
			return e
		}
	case "xlsx":
		if !projected {
			return fmt.Errorf("format must be csv or json")
		}
		if e = writeXLSX(ctx, w, columns, rowCount(), readRow); e != nil {
			return e
		}
	default:
		return fmt.Errorf("format must be csv or json")
	}
	if projected {
		if e = ctx.Err(); e != nil {
			return e
		}
	}
	if e = w.Flush(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if projected {
		if e = ctx.Err(); e != nil {
			return e
		}
	}
	success = true
	return nil
}

func (s *Store) Find(ctxDone <-chan struct{}, text string, start int) (int, error) {
	for i := 0; i < s.Count(); i++ {
		select {
		case <-ctxDone:
			return -1, fmt.Errorf("search canceled")
		default:
		}
		n := (start + i) % s.Count()
		r, e := s.Row(n)
		if e != nil {
			return -1, e
		}
		for _, v := range r {
			if strings.Contains(strings.ToLower(v.DisplayText()), strings.ToLower(text)) {
				return n, nil
			}
		}
	}
	return -1, nil
}
