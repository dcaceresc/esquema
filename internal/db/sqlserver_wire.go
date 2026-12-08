package db

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
)

type sqlServerDialer struct {
	net.Dialer
	active atomic.Pointer[sqlServerWire]
}

type sqlServerWire struct {
	net.Conn
	dialer    *sqlServerDialer
	firstRead sync.Once
	failed    context.Context
	fail      context.CancelCauseFunc
}

func (d *sqlServerDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, address)
	if err != nil || network != "tcp" {
		return conn, err
	}
	failed, fail := context.WithCancelCause(context.Background())
	return &sqlServerWire{Conn: conn, dialer: d, failed: failed, fail: fail}, nil
}

// El driver entrega los fallos al leer el primer paquete por su canal interno,
// sin despertar a sqlexp. La conexión señala el fallo por separado.
func (c *sqlServerWire) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.firstRead.Do(func() { c.dialer.active.Store(c) })
	}
	if err != nil {
		c.fail(err)
	}
	return n, err
}
