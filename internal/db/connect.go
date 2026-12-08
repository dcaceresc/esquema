package db

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	mssql "github.com/microsoft/go-mssqldb"
	"net"
	"net/url"
	"os"
	"github.com/dcaceresc/esquema/internal/config"
	"github.com/dcaceresc/esquema/internal/diagnostic"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var tlsID atomic.Uint64

func Connect(ctx context.Context, p config.Profile, password string) (*Session, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	profile := p
	p = serverProfile(p)
	port := p.EffectivePort()
	addr := net.JoinHostPort(p.Host, strconv.Itoa(port))
	var dsn string
	mode := p.TLSMode()
	switch p.Engine {
	case "sqlserver":
		dsn = sqlServerDSN(p, password, addr, mode)
	case "postgres":
		u := url.URL{Scheme: "postgres", Host: addr, User: url.UserPassword(p.User, password), Path: "/" + p.Database}
		q := url.Values{}
		ssl := "verify-full"
		if mode == "disable" {
			ssl = "disable"
		}
		if mode == "insecure" {
			ssl = "require"
		}
		q.Set("sslmode", ssl)
		q.Set("application_name", "Esquema")
		if p.CAFile != "" && mode == "verify" {
			q.Set("sslrootcert", p.CAFile)
		}
		u.RawQuery = q.Encode()
		dsn = u.String()
	case "mysql":
		c := mysql.NewConfig()
		c.User = p.User
		c.Passwd = password
		c.Net = "tcp"
		c.Addr = addr
		c.DBName = p.Database
		c.ParseTime = true
		if mode != "disable" {
			tc := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: p.Host, InsecureSkipVerify: mode == "insecure"}
			if p.CAFile != "" && mode == "verify" {
				b, e := os.ReadFile(p.CAFile)
				if e != nil {
					return nil, fmt.Errorf("read CA: %w", e)
				}
				pool, e := x509.SystemCertPool()
				if e != nil {
					pool = x509.NewCertPool()
				}
				if !pool.AppendCertsFromPEM(b) {
					return nil, fmt.Errorf("invalid CA certificate")
				}
				tc.RootCAs = pool
			}
			name := fmt.Sprintf("esquema-%d", tlsID.Add(1))
			if e := mysql.RegisterTLSConfig(name, tc); e != nil {
				return nil, e
			}
			defer mysql.DeregisterTLSConfig(name)
			c.TLSConfig = name
		}
		dsn = c.FormatDSN()
	}
	var database *sql.DB
	var e error
	var dialer *sqlServerDialer
	messages := make(chan string, 256)
	switch p.Engine {
	case "sqlserver":
		var connector *mssql.Connector
		connector, e = mssql.NewConnector(dsn)
		if e == nil {
			dialer = &sqlServerDialer{Dialer: net.Dialer{KeepAlive: 30 * time.Second}}
			connector.Dialer = dialer
			database = sql.OpenDB(connector)
		}
	case "postgres":
		var pc *pgx.ConnConfig
		pc, e = pgx.ParseConfig(dsn)
		if e == nil {
			pc.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
				select {
				case messages <- n.Message:
				default:
				}
			}
			database = stdlib.OpenDB(*pc)
		}
	case "mysql":
		database, e = sql.Open("mysql", dsn)
	}
	if e != nil {
		return nil, redact(e, password, dsn)
	}
	database.SetMaxOpenConns(1)
	database.SetMaxIdleConns(1)
	ctx, cancel := deadline(ctx)
	defer cancel()
	conn, e := database.Conn(ctx)
	if e == nil {
		e = conn.PingContext(ctx)
	}
	if e != nil {
		if conn != nil {
			conn.Close()
		}
		database.Close()
		return nil, redact(e, password, dsn)
	}
	session := &Session{DB: database, Conn: conn, Adapter: NewAdapter(p.Engine), Profile: profile, Messages: messages}
	if dialer != nil {
		session.sqlServerWire = dialer.active.Load()
	}
	session.InitialContext, e = session.ReadSessionContext(ctx)
	if e != nil {
		session.Close()
		return nil, redact(e, password, dsn)
	}
	return session, nil
}

// PostgreSQL requires a database even for listing databases. SQL Server uses
// master for server-level browsing instead of an arbitrary login default.
func serverProfile(p config.Profile) config.Profile {
	if strings.TrimSpace(p.Database) == "" {
		p.Database = ""
		switch p.Engine {
		case "sqlserver":
			p.Database = "master"
		case "postgres":
			p.Database = "postgres"
		}
	}
	return p
}
func sqlServerDSN(p config.Profile, password, addr, mode string) string {
	u := url.URL{Scheme: "sqlserver", Host: addr, User: url.UserPassword(p.User, password)}
	q := url.Values{}
	q.Set("database", p.Database)
	q.Set("app name", "Esquema")
	if mode == "disable" {
		q.Set("encrypt", "disable")
	} else {
		q.Set("encrypt", "true")
		q.Set("TrustServerCertificate", strconv.FormatBool(mode == "insecure"))
	}
	if p.CAFile != "" && mode == "verify" {
		q.Set("certificate", p.CAFile)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
func redact(e error, secrets ...string) error {
	return diagnostic.Redact(e, secrets...)
}
