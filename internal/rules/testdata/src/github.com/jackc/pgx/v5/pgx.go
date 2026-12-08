// Package pgx is a test stub of github.com/jackc/pgx/v5 providing only
// the API surface pgxlint tests need. It exists so analysistest fixtures
// type-check without a real pgx dependency; the analyzer itself never
// imports pgx (design decision D9) and identifies the real API by import
// path and types.Info.
package pgx

import "context"

// Tx mirrors pgx.Tx (only the members used by fixtures).
type Tx interface {
	Begin(ctx context.Context) (Tx, error)
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
	Exec(ctx context.Context, sql string, arguments ...any) (CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
	CopyFrom(ctx context.Context, tableName Identifier, columnNames []string, rowSrc CopyFromSource) (int64, error)
	SendBatch(ctx context.Context, b *Batch) BatchResults
	LargeObjects() LargeObjects
	Conn() *Conn
}

type Row interface {
	Scan(dest ...any) error
}

type Rows interface {
	Close()
	Err() error
	Next() bool
	Scan(dest ...any) error
	Values() ([]any, error)
}

type CommandTag string

type Identifier []string

// Sanitize mirrors pgx.Identifier.Sanitize.
func (i Identifier) Sanitize() string { return "" }

// Notification mirrors pgx.Notification.
type Notification struct{}

// Connect mirrors pgx.Connect.
func Connect(ctx context.Context, connString string) (*Conn, error) { return nil, nil }

// ConnectConfig mirrors pgx.ConnectConfig.
func ConnectConfig(ctx context.Context, connConfig *ConnConfig) (*Conn, error) {
	return nil, nil
}

type Batch struct{}

func (b *Batch) Queue(query string, arguments ...any) *QueuedQuery { return nil }

type QueuedQuery struct{}

type BatchResults interface {
	Exec() (CommandTag, error)
	Query() (Rows, error)
	QueryRow() Row
	Close() error
}

type CopyFromSource interface {
	Next() bool
	Values() ([]any, error)
	Err() error
}

type LargeObjects struct{}

type Conn struct{}

func (c *Conn) Begin(ctx context.Context) (Tx, error)                { return nil, nil }
func (c *Conn) BeginTx(ctx context.Context, o TxOptions) (Tx, error) { return nil, nil }
func (c *Conn) Exec(ctx context.Context, sql string, args ...any) (CommandTag, error) {
	return "", nil
}
func (c *Conn) Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	return nil, nil
}
func (c *Conn) QueryRow(ctx context.Context, sql string, args ...any) Row { return nil }
func (c *Conn) SendBatch(ctx context.Context, b *Batch) BatchResults      { return nil }
func (c *Conn) Close(ctx context.Context) error                           { return nil }
func (c *Conn) Ping(ctx context.Context) error                            { return nil }
func (c *Conn) WaitForNotification(ctx context.Context) (*Notification, error) {
	return nil, nil
}

type TxOptions struct{}

// ConnConfig mirrors pgx.ConnConfig (a minimal stub for pool config).
type ConnConfig struct {
	Tracer QueryTracer
}

// RowToStructByPos mirrors pgx.RowToStructByPos.
func RowToStructByPos[T any](row CollectableRow) (T, error) {
	var zero T
	return zero, nil
}

// CollectableRow mirrors pgx.CollectableRow.
type CollectableRow interface {
	Scan(dest ...any) error
}

// QueryTracer mirrors the pgx.QueryTracer interface (minimal stub).
type QueryTracer interface {
	TraceQueryStart(ctx context.Context, conn *Conn, data TraceQueryStartData) context.Context
	TraceQueryEnd(ctx context.Context, conn *Conn, data TraceQueryEndData)
}

// TraceQueryStartData mirrors pgx.TraceQueryStartData.
type TraceQueryStartData struct {
	SQL  string
	Args []any
}

// TraceQueryEndData mirrors pgx.TraceQueryEndData.
type TraceQueryEndData struct {
	CommandTag CommandTag
	Err        error
}

type TxIsoLevel string

type TxAccessMode string

// BeginFunc mirrors pgx.BeginFunc.
func BeginFunc(ctx context.Context, db interface {
	Begin(ctx context.Context) (Tx, error)
}, fn func(Tx) error) error {
	return nil
}

// BeginTxFunc mirrors pgx.BeginTxFunc.
func BeginTxFunc(ctx context.Context, db interface {
	BeginTx(ctx context.Context, txOptions TxOptions) (Tx, error)
}, txOptions TxOptions, fn func(Tx) error) error {
	return nil
}

// ErrNoRows mirrors the pgx sentinel.
var ErrNoRows = errorString("no rows in result set")

// ErrTxClosed mirrors the pgx sentinel.
var ErrTxClosed = errorString("tx is closed")

// NamedArgs mirrors pgx.NamedArgs (a map used as a query argument).
type NamedArgs map[string]any

type errorString string

func (e errorString) Error() string { return string(e) }

// RowScanner mirrors pgx.RowScanner.
type RowScanner interface {
	Scan(dest ...any) error
}

// RowToFunc mirrors pgx.RowToFunc.
type RowToFunc[T any] func(row CollectableRow) (T, error)

// CollectRows mirrors pgx.CollectRows.
func CollectRows[T any](rows Rows, fn RowToFunc[T]) ([]T, error) {
	return nil, nil
}

// AppendRows mirrors pgx.AppendRows.
func AppendRows[T any, S ~[]T](slice S, rows Rows, fn RowToFunc[T]) (S, error) {
	return slice, nil
}

// RowTo mirrors pgx.RowTo.
func RowTo[T any](row CollectableRow) (T, error) {
	var zero T
	return zero, nil
}

// CollectOneRow mirrors pgx.CollectOneRow.
func CollectOneRow[T any](rows Rows, fn RowToFunc[T]) (T, error) {
	var zero T
	return zero, nil
}

// CollectExactlyOneRow mirrors pgx.CollectExactlyOneRow.
func CollectExactlyOneRow[T any](rows Rows, fn RowToFunc[T]) (T, error) {
	var zero T
	return zero, nil
}

// ForEachRow mirrors pgx.ForEachRow.
func ForEachRow(rows Rows, scans []any, fn func() error) (CommandTag, error) {
	return "", nil
}
