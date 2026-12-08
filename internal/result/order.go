package result

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

const (
	orderKeyBudget = 8 * 1024 * 1024
	orderMergeSize = 16
	orderKeyBytes  = 32
)

type orderKey struct {
	Row  int
	Text string
	Null bool
}

type orderRun struct{ start, size int64 }

func (s *Store) Order(column int, descending bool) ([]int, error) {
	return s.OrderContext(context.Background(), column, descending)
}

func (s *Store) OrderContext(ctx context.Context, column int, descending bool) ([]int, error) {
	return s.orderContext(ctx, column, descending, orderKeyBudget)
}

func (s *Store) orderContext(ctx context.Context, column int, descending bool, budget int) ([]int, error) {
	if column < 0 || column >= len(s.Columns) {
		return nil, fmt.Errorf("invalid column")
	}
	rows, count, err := s.orderReader()
	if err != nil {
		return nil, err
	}
	compare := func(a, b orderKey) int {
		order := cmp.Compare(a.Text, b.Text)
		if a.Null != b.Null {
			order = 1
			if a.Null {
				order = -1
			}
		}
		if descending {
			order = -order
		}
		if order == 0 {
			return cmp.Compare(a.Row, b.Row)
		}
		return order
	}

	var spool *os.File
	var runs []orderRun
	keys := make([]orderKey, 0, min(count, budget/orderKeyBytes))
	used := 0
	spill := func() error {
		if spool == nil {
			dir, err := os.MkdirTemp("", "esquema-order-*")
			if err != nil {
				return err
			}
			spool, err = openResultScratch(filepath.Join(dir, "keys"))
			if err != nil {
				_ = os.Remove(dir)
				return err
			}
		}
		slices.SortFunc(keys, compare)
		run, err := writeOrderRun(spool, func(encode func(orderKey) error) error {
			for _, key := range keys {
				if err := ctx.Err(); err != nil {
					return err
				}
				if err := encode(key); err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			runs = append(runs, run)
			clear(keys)
			keys = keys[:0]
			used = 0
		}
		return err
	}
	defer func() {
		if spool != nil {
			_ = spool.Close()
			_ = os.Remove(filepath.Dir(spool.Name()))
		}
	}()

	// Lee las filas una sola vez en orden físico. Las comparaciones usan solo
	// la columna elegida y mantienen intacta la caché que usa la cuadrícula.
	reader := bufio.NewReader(rows)
	var row []Cell
	for i := 0; i < count; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		clear(row)
		if err := json.Unmarshal(line, &row); err != nil {
			return nil, err
		}
		if column >= len(row) {
			return nil, fmt.Errorf("row %d does not contain column %d", i, column)
		}
		cell := row[column]
		key := orderKey{Row: i, Null: cell.Null, Text: cell.DisplayText()}
		size := len(key.Text) + orderKeyBytes
		if len(keys) > 0 && size > budget-used {
			if err := spill(); err != nil {
				return nil, err
			}
		}
		keys = append(keys, key)
		used += size
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if spool == nil {
		slices.SortFunc(keys, compare)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ids := make([]int, len(keys))
		for i, key := range keys {
			ids[i] = key.Row
		}
		return ids, nil
	}
	if err := spill(); err != nil {
		return nil, err
	}

	// Limita los lectores simultáneos y reutiliza un único archivo de trabajo.
	for len(runs) > orderMergeSize {
		merged := make([]orderRun, 0, (len(runs)+orderMergeSize-1)/orderMergeSize)
		for first := 0; first < len(runs); first += orderMergeSize {
			group := runs[first:min(len(runs), first+orderMergeSize)]
			run, err := writeOrderRun(spool, func(encode func(orderKey) error) error {
				return mergeOrderRuns(ctx, spool, group, compare, encode)
			})
			if err != nil {
				return nil, err
			}
			merged = append(merged, run)
		}
		runs = merged
	}
	ids := make([]int, 0, count)
	err = mergeOrderRuns(ctx, spool, runs, compare, func(key orderKey) error {
		ids = append(ids, key.Row)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Store) orderReader() (*io.SectionReader, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		return nil, 0, os.ErrClosed
	}
	if s.count > s.flushed {
		if err := s.flushLocked(); err != nil {
			return nil, 0, err
		}
	}
	return io.NewSectionReader(s.data, 0, s.offset), s.count, nil
}

func writeOrderRun(file *os.File, write func(func(orderKey) error) error) (orderRun, error) {
	start, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return orderRun{}, err
	}
	buffer := bufio.NewWriter(file)
	encoder := json.NewEncoder(buffer)
	if err := write(func(key orderKey) error { return encoder.Encode(key) }); err != nil {
		return orderRun{}, err
	}
	if err := buffer.Flush(); err != nil {
		return orderRun{}, err
	}
	end, err := file.Seek(0, io.SeekCurrent)
	return orderRun{start: start, size: end - start}, err
}

func mergeOrderRuns(ctx context.Context, file *os.File, runs []orderRun, compare func(orderKey, orderKey) int, emit func(orderKey) error) error {
	type cursor struct {
		read *json.Decoder
		key  orderKey
	}
	cursors := make([]cursor, len(runs))
	for i, run := range runs {
		c := &cursors[i]
		c.read = json.NewDecoder(io.NewSectionReader(file, run.start, run.size))
		if err := c.read.Decode(&c.key); err != nil {
			return err
		}
	}
	for len(cursors) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		first := 0
		for i := 1; i < len(cursors); i++ {
			if compare(cursors[i].key, cursors[first].key) < 0 {
				first = i
			}
		}
		c := &cursors[first]
		if err := emit(c.key); err != nil {
			return err
		}
		if err := c.read.Decode(&c.key); err != nil {
			if !errors.Is(err, io.EOF) {
				return err
			}
			cursors = slices.Delete(cursors, first, first+1)
		}
	}
	return nil
}
