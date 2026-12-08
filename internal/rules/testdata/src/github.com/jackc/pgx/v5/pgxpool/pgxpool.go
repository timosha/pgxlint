// Package pgxpool is a test stub of github.com/jackc/pgx/v5/pgxpool.
package pgxpool

import (
	"context"
	"time"

	pgx "github.com/jackc/pgx/v5"
)

type Pool struct{}

func New(ctx context.Context, connString string) (*Pool, error) { return nil, nil }

// Config mirrors pgxpool.Config.
type Config struct {
	MaxConns              int32
	MinConns              int32
	MaxConnLifetime       time.Duration
	MaxConnLifetimeJitter time.Duration
	MaxConnIdleTime       time.Duration
	HealthCheckPeriod     time.Duration
	ConnConfig            *pgx.ConnConfig
}

// ParseConfig mirrors pgxpool.ParseConfig.
func ParseConfig(connString string) (*Config, error) { return nil, nil }

// NewWithConfig mirrors pgxpool.NewWithConfig.
func NewWithConfig(ctx context.Context, config *Config) (*Pool, error) { return nil, nil }

func (p *Pool) Close()                                     {}
func (p *Pool) Acquire(ctx context.Context) (*Conn, error) { return nil, nil }
func (p *Pool) Exec(ctx context.Context, sql string, args ...any) (pgx.CommandTag, error) {
	return "", nil
}
func (p *Pool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, nil
}
func (p *Pool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row { return nil }
func (p *Pool) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults  { return nil }
func (p *Pool) Begin(ctx context.Context) (pgx.Tx, error)                     { return nil, nil }
func (p *Pool) BeginTx(ctx context.Context, o pgx.TxOptions) (pgx.Tx, error) {
	return nil, nil
}
func (p *Pool) CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) {
	return 0, nil
}
func (p *Pool) Ping(ctx context.Context) error { return nil }
func (p *Pool) Stat() *Stat                    { return nil }

type Stat struct{}

type Conn struct{}

func (c *Conn) Release() {}
func (c *Conn) Conn() *pgx.Conn { return nil }
func (c *Conn) Hijack() *pgx.Conn { return nil }
func (c *Conn) WaitForNotification(ctx context.Context) (*pgx.Notification, error) {
	return nil, nil
}
func (c *Conn) BeginTx(ctx context.Context, o pgx.TxOptions) (pgx.Tx, error) {
	return nil, nil
}
func (c *Conn) Exec(ctx context.Context, sql string, args ...any) (pgx.CommandTag, error) {
	return "", nil
}
func (c *Conn) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, nil
}
func (c *Conn) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return nil
}
func (c *Conn) Begin(ctx context.Context) (pgx.Tx, error) { return nil, nil }
func (c *Conn) Ping(ctx context.Context) error            { return nil }
