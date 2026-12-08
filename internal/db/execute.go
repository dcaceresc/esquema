package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/golang-sql/sqlexp"
	mssql "github.com/microsoft/go-mssqldb"
	"github.com/dcaceresc/esquema/internal/result"
	"strings"
	"time"
	"unicode/utf8"
)

type Bound struct {
	SQL  string
	Args []any
}

type Event struct {
	Kind      string
	Set, Rows int

	Message  string
	Duration time.Duration
	Store    *result.Store
}

// Run streams events synchronously. The receiver owns each emitted Store.
func (s *Session) Run(ctx context.Context, statements []Bound, emit func(Event)) error {
	return s.run(ctx, statements, emit, false)
}

func (s *Session) RunDefinition(ctx context.Context, statements []Bound, emit func(Event)) error {
	return s.run(ctx, statements, emit, true)
}

func (s *Session) run(ctx context.Context, statements []Bound, emit func(Event), execOnly bool) error {
	start := time.Now()
	set := 0
	defer func() { s.drainMessages(emit); emit(Event{Kind: "done", Duration: time.Since(start)}) }()
	for _, st := range statements {
		if e := ctx.Err(); e != nil {
			return s.executionError(ctx, e, false)
		}
		if !execOnly && s.Adapter.Engine() == "sqlserver" {
			if e := s.runSQLServer(ctx, st, emit, &set); e != nil {
				return s.executionError(ctx, e, true)
			}
			continue
		}
		if execOnly || isExec(st.SQL) {
			r, e := s.Conn.ExecContext(ctx, st.SQL, st.Args...)
			if e != nil {
				return s.executionError(ctx, e, true)
			}
			if n, e := r.RowsAffected(); e == nil {
				emit(Event{Kind: "message", Message: fmt.Sprintf("%d affected rows", n)})
			}
			continue
		}
		rows, e := s.Conn.QueryContext(ctx, st.SQL, st.Args...)
		if e != nil {
			return s.executionError(ctx, e, true)
		}
		e = func() error {
			defer rows.Close()
			for {
				if e := s.scanSet(ctx, rows, emit, &set); e != nil {
					return e
				}
				if !rows.NextResultSet() {
					return rows.Err()
				}
			}
		}()
		if e != nil {
			return s.executionError(ctx, e, true)
		}
	}
	return nil
}
func (s *Session) drainMessages(emit func(Event)) {
	if s.Messages == nil {
		return
	}
	for {
		select {
		case m := <-s.Messages:
			emit(Event{Kind: "message", Message: m})
		default:
			return
		}
	}
}
func (s *Session) scanSet(ctx context.Context, rows *sql.Rows, emit func(Event), set *int) (err error) {
	cols, e := rows.Columns()
	if e != nil {
		return e
	}
	if len(cols) == 0 {
		return nil
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	engine := s.Adapter.Engine()
	guidColumns, binaryColumns := make([]bool, len(cols)), make([]bool, len(cols))
	for i, column := range types {
		name := strings.ToUpper(column.DatabaseTypeName())
		guidColumns[i] = engine == "sqlserver" && name == "UNIQUEIDENTIFIER"
		binaryColumns[i] = isBinaryType(engine, name)
	}
	store, e := result.New(cols)
	if e != nil {
		return e
	}
	defer func() {
		if err != nil {
			if flushErr := store.Flush(); flushErr != nil && !errors.Is(err, flushErr) {
				err = errors.Join(err, flushErr)
			}
		}
	}()
	idx := *set
	*set++
	emit(Event{Kind: "columns", Set: idx, Store: store})
	vals := make([]any, len(cols))
	dest := make([]any, len(cols))
	for i := range vals {
		dest[i] = &vals[i]
	}
	count := 0
	for {
		if e = ctx.Err(); e != nil {
			return e
		}
		if !rows.Next() {
			break
		}
		if e = rows.Scan(dest...); e != nil {
			return e
		}
		r := make([]result.Cell, len(cols))
		for i, v := range vals {
			if guidColumns[i] {
				if raw, ok := v.([]byte); ok {
					// SQL Server encodes the first three UUID groups little-endian.
					// Metadata, not byte length, distinguishes GUIDs from binary data.
					var id mssql.UniqueIdentifier
					if err := id.Scan(raw); err != nil {
						return fmt.Errorf("column %q: %w", cols[i], err)
					}
					v = id.String()
				}
			}
			r[i] = cell(v, binaryColumns[i])
		}
		if e = store.Append(r); e != nil {
			return e
		}
		count++
		if count%256 == 0 {
			if e = store.Flush(); e != nil {
				return e
			}
			emit(Event{Kind: "rows", Set: idx, Rows: count})
		}
	}
	if e = store.Flush(); e != nil {
		return e
	}
	emit(Event{Kind: "rows", Set: idx, Rows: count})
	return rows.Err()
}
func (s *Session) runSQLServer(parent context.Context, st Bound, emit func(Event), set *int) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	waitCtx := ctx
	wire := s.sqlServerWire
	if wire != nil {
		var stopWait context.CancelFunc
		waitCtx, stopWait = context.WithCancel(ctx)
		defer stopWait()
		stop := context.AfterFunc(wire.failed, stopWait)
		defer stop()
	}
	messages := &sqlexp.ReturnMessage{}
	args := append(append([]any{}, st.Args...), messages)
	rows, e := s.Conn.QueryContext(ctx, st.SQL, args...)
	if e != nil {
		return e
	}
	defer func() { cancel(); rows.Close() }()
	for {
		if e = ctx.Err(); e != nil {
			return e
		}
		message := messages.Message(waitCtx)
		if wire != nil {
			if err := context.Cause(wire.failed); err != nil {
				return err
			}
		}
		switch m := message.(type) {
		case sqlexp.MsgNext:
			if e = s.scanSet(ctx, rows, emit, set); e != nil {
				return e
			}
		case sqlexp.MsgNextResultSet:
			if !rows.NextResultSet() {
				return rows.Err()
			}
		case sqlexp.MsgRowsAffected:
			emit(Event{Kind: "message", Message: fmt.Sprintf("%d affected rows", m.Count)})
		case sqlexp.MsgNotice:
			emit(Event{Kind: "message", Message: m.Message.String()})
		case sqlexp.MsgError:
			return m.Error
		}
	}
}
func isBinaryType(engine, name string) bool {
	switch engine {
	case "postgres":
		return name == "BYTEA"
	case "mysql":
		switch name {
		case "BINARY", "VARBINARY", "TINYBLOB", "BLOB", "MEDIUMBLOB", "LONGBLOB", "BIT", "GEOMETRY":
			return true
		}
	case "sqlserver":
		switch name {
		case "BINARY", "VARBINARY", "IMAGE", "TIMESTAMP", "ROWVERSION", "UDT", "GEOMETRY", "GEOGRAPHY", "HIERARCHYID":
			return true
		}
	}
	return false
}

func cell(v any, binary bool) result.Cell {
	if v == nil {
		return result.Cell{Null: true}
	}
	switch x := v.(type) {
	case []byte:
		if binary || !utf8.Valid(x) {
			return result.BinaryCell(x)
		}
		return result.Cell{Text: string(x)}
	case string:
		if binary || !utf8.ValidString(x) {
			return result.BinaryCell([]byte(x))
		}
		return result.Cell{Text: x}
	case time.Time:
		return result.Cell{Text: x.Format(time.RFC3339Nano)}
	default:
		return result.Cell{Text: fmt.Sprint(v)}
	}
}
