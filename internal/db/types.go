package db

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/dcaceresc/esquema/internal/config"
	"strings"
	"time"
)

type Object struct {
	Schema, Name, Kind, ID, Signature string
	Scalar                            bool
}

func (o Object) Label() string {
	s := o.Schema + "." + o.Name
	if o.Signature != "" {
		s += "(" + o.Signature + ")"
	}
	return s
}

type Adapter interface {
	Engine() string
	Catalog(context.Context, *sql.Conn) ([]Object, error)
	Definition(context.Context, *sql.Conn, Object) (string, error)
	Columns(context.Context, *sql.Conn, Object) ([]string, error)
	Databases(context.Context, *sql.Conn) ([]string, error)
	Quote(string) string
}
type Session struct {
	DB             *sql.DB
	Conn           *sql.Conn
	Adapter        Adapter
	Profile        config.Profile
	InitialContext SessionContext
	Messages       chan string
	sqlServerWire  *sqlServerWire
}

func (s *Session) Close() {
	if s.Conn != nil {
		_ = s.Conn.Close()
	}
	if s.DB != nil {
		_ = s.DB.Close()
	}
}
func NewAdapter(engine string) Adapter { return &adapter{engine: engine} }

type adapter struct{ engine string }

func (a *adapter) Engine() string { return a.engine }
func (a *adapter) Quote(s string) string {
	switch a.engine {
	case "sqlserver":
		return "[" + strings.ReplaceAll(s, "]", "]]") + "]"
	case "mysql":
		return "`" + strings.ReplaceAll(s, "`", "``") + "`"
	default:
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
}
func (a *adapter) qualified(o Object) string { return a.Quote(o.Schema) + "." + a.Quote(o.Name) }
func queryStrings(ctx context.Context, c *sql.Conn, q string, args ...any) ([]string, error) {
	r, e := c.QueryContext(ctx, q, args...)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	var out []string
	for r.Next() {
		var s string
		if e = r.Scan(&s); e != nil {
			return nil, e
		}
		out = append(out, s)
	}
	return out, r.Err()
}
func deadline(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 20*time.Second)
}
func unsupported(s string) error { return fmt.Errorf("%s is not supported", s) }
