package rasp

import (
	"context"
	"database/sql"
	"database/sql/driver"
)

// WrapDriver returns a driver that runs CheckSQL on every statement executed or prepared with a context.
// Register it under a new name:
//
//	sql.Register("postgres-rasp", rasp.WrapDriver(&pq.Driver{}))
//	db, _ := sql.Open("postgres-rasp", dsn)
//
// Queries must use the *Context methods (QueryContext, ExecContext, ...) with the request context for the
// check to see the request's inputs.
func WrapDriver(d driver.Driver) driver.Driver { return &raspDriver{d: d} }

// WrapConnector is WrapDriver for sql.OpenDB:
//
//	db := sql.OpenDB(rasp.WrapConnector(connector))
func WrapConnector(c driver.Connector) driver.Connector { return &raspConnector{c: c} }

// Register wraps d and registers it as name.
func Register(name string, d driver.Driver) { sql.Register(name, WrapDriver(d)) }

type raspDriver struct{ d driver.Driver }

func (d *raspDriver) Open(name string) (driver.Conn, error) {
	c, err := d.d.Open(name)
	if err != nil {
		return nil, err
	}
	return &raspConn{c: c}, nil
}

func (d *raspDriver) OpenConnector(name string) (driver.Connector, error) {
	if dc, ok := d.d.(driver.DriverContext); ok {
		c, err := dc.OpenConnector(name)
		if err != nil {
			return nil, err
		}
		return &raspConnector{c: c, d: d}, nil
	}
	return &raspConnector{c: dsnConnector{name: name, d: d.d}, d: d}, nil
}

type dsnConnector struct {
	name string
	d    driver.Driver
}

func (c dsnConnector) Connect(context.Context) (driver.Conn, error) { return c.d.Open(c.name) }
func (c dsnConnector) Driver() driver.Driver                        { return c.d }

type raspConnector struct {
	c driver.Connector
	d driver.Driver
}

func (c *raspConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.c.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &raspConn{c: conn}, nil
}

func (c *raspConnector) Driver() driver.Driver {
	if c.d != nil {
		return c.d
	}
	return &raspDriver{d: c.c.Driver()}
}

type raspConn struct{ c driver.Conn }

var (
	_ driver.Conn               = (*raspConn)(nil)
	_ driver.ConnPrepareContext = (*raspConn)(nil)
	_ driver.ConnBeginTx        = (*raspConn)(nil)
	_ driver.QueryerContext     = (*raspConn)(nil)
	_ driver.ExecerContext      = (*raspConn)(nil)
	_ driver.Pinger             = (*raspConn)(nil)
	_ driver.SessionResetter    = (*raspConn)(nil)
	_ driver.Validator          = (*raspConn)(nil)
	_ driver.NamedValueChecker  = (*raspConn)(nil)
)

func (c *raspConn) Prepare(query string) (driver.Stmt, error) { return c.c.Prepare(query) }
func (c *raspConn) Close() error                              { return c.c.Close() }

//nolint:staticcheck // Begin is part of driver.Conn.
func (c *raspConn) Begin() (driver.Tx, error) { return c.c.Begin() }

func (c *raspConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if err := CheckSQL(ctx, query); err != nil {
		return nil, err
	}
	if p, ok := c.c.(driver.ConnPrepareContext); ok {
		return p.PrepareContext(ctx, query)
	}
	return c.c.Prepare(query)
}

func (c *raspConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if b, ok := c.c.(driver.ConnBeginTx); ok {
		return b.BeginTx(ctx, opts)
	}
	return c.c.Begin() //nolint:staticcheck // fallback for old drivers
}

func (c *raspConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	q, ok := c.c.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	if err := CheckSQL(ctx, query); err != nil {
		return nil, err
	}
	return q.QueryContext(ctx, query, args)
}

func (c *raspConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	e, ok := c.c.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	if err := CheckSQL(ctx, query); err != nil {
		return nil, err
	}
	return e.ExecContext(ctx, query, args)
}

func (c *raspConn) Ping(ctx context.Context) error {
	if p, ok := c.c.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (c *raspConn) ResetSession(ctx context.Context) error {
	if s, ok := c.c.(driver.SessionResetter); ok {
		return s.ResetSession(ctx)
	}
	return nil
}

func (c *raspConn) IsValid() bool {
	if v, ok := c.c.(driver.Validator); ok {
		return v.IsValid()
	}
	return true
}

func (c *raspConn) CheckNamedValue(nv *driver.NamedValue) error {
	if n, ok := c.c.(driver.NamedValueChecker); ok {
		return n.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}
