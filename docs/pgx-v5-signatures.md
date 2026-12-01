# pgx v5 API signatures (verified against the local checkout)

Source: a local pgx v5 checkout (module `github.com/jackc/pgx/v5`; the
`pgx` package lives at the repo root, `pgxpool/` and `pgconn/` in subdirectories). All
signatures below were extracted from the actual source files with `file:line` citations.

> **Checkout divergence warning.** This checkout is not identical to published pgx v5.x
> releases. Notable differences: `pgx.Rows.Next()` takes **no** `context.Context`
> (`rows.go:52`), `pgx.BatchResults` has no `ExecValues` method and a ctx-less `Tx()`
> (`batch.go:105-137`), `pgx.Batch` has an extra `BeginTx(TxOptions)` (`batch.go:74`),
> `pgconn.PgError` lives in `pgconn/errors.go` (not `pgerror.go`), and
> `pgconn.SafeToRetry` is a free function `func SafeToRetry(err error) bool`
> (`pgconn/errors.go:13`), not a `*PgError` method. Any catalog assumption taken from
> memory of released v5 must be re-checked here.

## Package `pgx` (repo root)

### `pgx.Tx` (tx.go; concrete impl `pgxpool/tx.go:11-81`)

`*pgxpool.Tx` implements `pgx.Tx`, so the method set below reflects the interface exactly:

```go
Begin(ctx context.Context) (Tx, error)                                                          // pgxpool/tx.go:17
Commit(ctx context.Context) error                                                               // pgxpool/tx.go:25
Rollback(ctx context.Context) error                                                             // pgxpool/tx.go:37
CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) // pgxpool/tx.go:46
SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults                                   // pgxpool/tx.go:50
LargeObjects() pgx.LargeObjects                                                                 // pgxpool/tx.go:54  (no ctx — returns a handle)
Prepare(ctx context.Context, name, sql string) (*pgconn.StatementDescription, error)            // pgxpool/tx.go:65
Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)              // pgxpool/tx.go:69
Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)                           // pgxpool/tx.go:73
QueryRow(ctx context.Context, sql string, args ...any) pgx.Row                                  // pgxpool/tx.go:77
Conn() *pgx.Conn                                                                                // pgxpool/tx.go:81  (no ctx — accessor)
```

Options types: `TxIsoLevel` (tx.go:14), `TxAccessMode` (tx.go:25),
`TxDeferrableMode` (tx.go:34).

### `pgx.BeginFunc` / `pgx.BeginTxFunc` (tx.go:432, tx.go:451)

```go
func BeginFunc(
	ctx context.Context,
	db interface {
		Begin(ctx context.Context) (Tx, error)
	},
	fn func(Tx) error,
) (err error)                                                                      // tx.go:432

func BeginTxFunc(
	ctx context.Context,
	db interface {
		BeginTx(ctx context.Context, txOptions TxOptions) (Tx, error)
	},
	txOptions TxOptions,
	fn func(Tx) error,
) (err error)                                                                      // tx.go:451
```

Both use a deferred `Rollback` and ignore `ErrTxClosed` from it (tx.go:468-483).

### `pgx.Conn` (conn.go, copy_from.go, large_objects.go)

Constructors and configuration:

```go
Connect(ctx context.Context, connString string) (*Conn, error)                                   // conn.go:136
ConnectWithOptions(ctx context.Context, connString string, options ParseConfigOptions) (*Conn, error) // conn.go:146
ConnectConfig(ctx context.Context, connConfig *ConnConfig) (*Conn, error)                        // conn.go:156
ParseConfigWithOptions(connString string, options ParseConfigOptions) (*ConnConfig, error)       // conn.go:166
ParseConfig(connString string) (*ConnConfig, error)                                              // conn.go:239
```

Methods:

```go
Close(ctx context.Context) error                                                                 // conn.go:302
Prepare(ctx context.Context, name, sql string) (*pgconn.StatementDescription, error)             // conn.go:320
Deallocate(ctx context.Context, name string) error                                               // conn.go:381
DeallocateAll(ctx context.Context) error                                                         // conn.go:403
WaitForNotification(ctx context.Context) (*pgconn.Notification, error)                           // conn.go:421
IsClosed() bool                                                                                  // conn.go:440 (no ctx — local check)
Ping(ctx context.Context) error                                                                  // conn.go:459
PgConn() *pgconn.PgConn                                                                          // conn.go:468 (no ctx — accessor)
TypeMap() *pgtype.Map                                                                            // conn.go:471 (no ctx — accessor)
Config() *ConnConfig                                                                             // conn.go:474 (no ctx — returns a copy)
Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)               // conn.go:478
Query(ctx context.Context, sql string, args ...any) (Rows, error)                                // conn.go:760
QueryRow(ctx context.Context, sql string, args ...any) Row                                       // conn.go:940
SendBatch(ctx context.Context, b *Batch) BatchResults                                            // conn.go:951
LoadType(ctx context.Context, typeName string) (*pgtype.Type, error)                             // conn.go:1313
CopyFrom(ctx context.Context, tableName Identifier, columnNames []string, rowSrc CopyFromSource) (int64, error) // copy_from.go:265
LargeObjects() LargeObjects                                                                      // large_objects.go (accessor, no ctx)
```

`type Identifier []string` (conn.go:94). Query-control types: `QueryExecMode`
(conn.go:652), `QueryResultFormats` (conn.go:729), `QueryResultFormatsByOID`
(conn.go:732), `QueryRewriter` interface (conn.go:735).

### `pgx.Batch` / `pgx.BatchResults` (batch.go)

```go
func (b *Batch) BeginTx(txOptions TxOptions)                       // batch.go:74 (no ctx — queues a BEGIN; local)
func (b *Batch) Queue(query string, arguments ...any) *QueuedQuery // batch.go:91 (local append)
func (b *Batch) Len() int                                          // batch.go:101 (local)

type BatchResults interface {                                      // batch.go:105
	Exec() (pgconn.CommandTag, error)                              // batch.go:108 (no ctx)
	Query() (Rows, error)                                          // batch.go:112 (no ctx)
	QueryRow() Row                                                 // batch.go:116 (no ctx)
	Close() error                                                  // batch.go:131 (no ctx)
	Tx() Tx                                                        // batch.go:137 (no ctx)
}
```

Notes: there is no `ExecValues` in this checkout's `BatchResults`. The interface methods
consume results produced by the earlier `SendBatch(ctx, ...)` call — the context was
already captured there. Helper type `QueuedQuery` offers callback-style
`Query(fn)`/`QueryRow(fn)`/`Exec(fn)` (batch.go:23-51).
`FailedBatchResults(b *Batch, err error) BatchResults` exists (batch.go:594).

### `pgx.Rows` / `pgx.Row` (rows.go)

```go
type Rows interface {                                              // rows.go:27
	Close()                                                        // rows.go:30 (no ctx)
	Err() error                                                    // rows.go:35 (no ctx)
	CommandTag() pgconn.CommandTag                                 // rows.go:38 (no ctx)
	FieldDescriptions() []pgconn.FieldDescription                  // rows.go:42 (no ctx)
	Next() bool                                                    // rows.go:52 (NO ctx in this checkout)
	Scan(dest ...any) error                                        // rows.go:60 (no ctx)
	Values() ([]any, error)                                        // rows.go:65 (no ctx)
	RawValues() [][]byte                                           // rows.go:69 (no ctx)
	Conn() *Conn                                                   // rows.go:73 (no ctx)
	TypeMap() *pgtype.Map                                          // rows.go:78 (no ctx)
}

type Row interface {                                               // rows.go:87
	Scan(dest ...any) error                                        // rows.go:91
}
```

Note: in released pgx v5.x `Next` is `Next(ctx context.Context) bool`; in this checkout
it is `Next() bool` (implementations agree: `baseRows` rows.go:242, `pgxpool.poolRows`
pgxpool/rows.go:59, `pgxpool.errRows` pgxpool/rows.go:17).

### Collectors (rows.go)

```go
type CollectableRow interface { ScanRow(rows Rows) error }            // rows.go:457 (via RowScanner rows.go:109)
type RowToFunc[T any] func(row CollectableRow) (T, error)             // rows.go:465
func AppendRows[T any, S ~[]T](slice S, rows Rows, fn RowToFunc[T]) (S, error) // rows.go:470
func RowPlan[P any](row CollectableRow, init func(row CollectableRow) (*P, error)) (*P, error) // rows.go:542
func CollectRows[T any](rows Rows, fn RowToFunc[T]) ([]T, error)      // rows.go:578
func CollectOneRow[T any](rows Rows, fn RowToFunc[T]) (T, error)      // rows.go:586
func CollectExactlyOneRow[T any](rows Rows, fn RowToFunc[T]) (T, error) // rows.go:615
func RowTo[T any](row CollectableRow) (T, error)                      // rows.go:646
func RowToAddrOf[T any](row CollectableRow) (*T, error)               // rows.go:670
func RowToMap(row CollectableRow) (map[string]any, error)             // rows.go:684
func RowToStructByPos[T any](row CollectableRow) (T, error)           // rows.go:728
func RowToAddrOfStructByPos[T any](row CollectableRow) (*T, error)    // rows.go:762
func RowToStructByName[T any](row CollectableRow) (T, error)          // rows.go:1019
func RowToAddrOfStructByName[T any](row CollectableRow) (*T, error)   // rows.go:1027
func RowToStructByNameLax[T any](row CollectableRow) (T, error)       // rows.go:1034
func RowToAddrOfStructByNameLax[T any](row CollectableRow) (*T, error) // rows.go:1042
func ForEachRow(rows Rows, scans []any, fn func() error) (pgconn.CommandTag, error) // rows.go:434
```

All collectors are local/decoding helpers — no I/O, no ctx anywhere.

### `pgx.NamedArgs` (named_args.go)

```go
type NamedArgs map[string]any                                         // named_args.go:23
func (na NamedArgs) RewriteQuery(ctx context.Context, conn *Conn, sql string, args []any) (newSQL string, newArgs []any, err error) // named_args.go:26
type StrictNamedArgs map[string]any                                   // named_args.go:32
func (sna StrictNamedArgs) RewriteQuery(ctx context.Context, conn *Conn, sql string, args []any) (newSQL string, newArgs []any, err error) // named_args.go:35
func StructArgs(sa any) QueryRewriter                                 // named_args.go:55
func StrictStructArgs(sa any) QueryRewriter                           // named_args.go:66
```

`NamedArgs` is a `map[string]any` (no constructor function); `RewriteQuery` is pure
query rewriting — local, despite taking ctx.

### Large objects (large_objects.go)

```go
func (o *LargeObjects) Create(ctx context.Context, oid uint32) (uint32, error)   // large_objects.go:32
func (o *LargeObjects) Open(ctx context.Context, oid uint32, mode LargeObjectMode) (*LargeObject, error) // large_objects.go:39
func (o *LargeObjects) Unlink(ctx context.Context, oid uint32) error             // large_objects.go:49

// *LargeObject handle — ctx bound at Open/Create time; methods below take NO ctx:
func (o *LargeObject) Write(p []byte) (int, error)         // large_objects.go:77 (DB round-trip)
func (o *LargeObject) Read(p []byte) (int, error)          // large_objects.go:110 (DB round-trip)
func (o *LargeObject) Seek(offset int64, whence int) (n int64, err error) // large_objects.go:140 (DB round-trip)
func (o *LargeObject) Tell() (n int64, err error)          // large_objects.go:146 (DB round-trip)
func (o *LargeObject) Truncate(size int64) (err error)     // large_objects.go:152 (DB round-trip)
func (o *LargeObject) Close() error                        // large_objects.go:158
```

## Package `pgxpool`

### `pgxpool.Pool` (pool.go)

```go
func New(ctx context.Context, connString string) (*Pool, error)                       // pool.go:220
func NewWithConfig(ctx context.Context, config *Config) (*Pool, error)                // pool.go:234
func ParseConfig(connString string) (*Config, error)                                  // pool.go:375
func (p *Pool) Close()                                                                // pool.go:483 (NO ctx, no variant)
func (p *Pool) Acquire(ctx context.Context) (*Conn, error)                            // pool.go:628
func (p *Pool) AcquireFunc(ctx context.Context, f func(*Conn) error) error            // pool.go:725
func (p *Pool) AcquireAllIdle(ctx context.Context) []*Conn                            // pool.go:737
func (p *Pool) Reset()                                                                // pool.go:760 (NO ctx, no variant)
func (p *Pool) Config() *Config                                                       // pool.go:765 (accessor, returns copy)
func (p *Pool) Stat() *Stat                                                           // pool.go:768 (local snapshot)
func (p *Pool) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) // pool.go:781
func (p *Pool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)  // pool.go:801
func (p *Pool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row         // pool.go:828
func (p *Pool) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults          // pool.go:841
func (p *Pool) Begin(ctx context.Context) (pgx.Tx, error)                             // pool.go:859
func (p *Pool) BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)  // pool.go:867
func (p *Pool) CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) // pool.go:882
func (p *Pool) Ping(ctx context.Context) error                                        // pool.go:894
```

`pgxpool.Stat` getters (stat.go:18-89: `AcquireCount`, `AcquireDuration`,
`AcquiredConns`, `CanceledAcquireCount`, `ConstructingConns`, `EmptyAcquireCount`,
`IdleConns`, `MaxConns`, `TotalConns`, `NewConnsCount`, `MaxLifetimeDestroyCount`,
`MaxIdleDestroyCount`, `EmptyAcquireWaitTime`) are all ctx-less local snapshot reads.

### `pgxpool.Conn` (conn.go)

```go
func (c *Conn) Release()                                                              // conn.go:19 (NO ctx, no variant — returns to pool)
func (c *Conn) Hijack() *pgx.Conn                                                     // conn.go:71 (NO ctx — local detach)
func (c *Conn) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) // conn.go:85
func (c *Conn) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)  // conn.go:89
func (c *Conn) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row         // conn.go:93
func (c *Conn) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults          // conn.go:97
func (c *Conn) CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) // conn.go:101
func (c *Conn) Begin(ctx context.Context) (pgx.Tx, error)                             // conn.go:106
func (c *Conn) BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)  // conn.go:111
func (c *Conn) Ping(ctx context.Context) error                                        // conn.go:115
func (c *Conn) Conn() *pgx.Conn                                                       // conn.go:119 (accessor, no ctx)
```

`pgxpool.Conn.Exec` does take ctx.

### `pgxpool.Tx` (tx.go) and `pgxpool.BatchResults` (batch_results.go)

`pgxpool.Tx` methods are listed under `pgx.Tx` above. `poolBatchResults` wraps
`pgx.BatchResults`:

```go
func (br *poolBatchResults) Exec() (pgconn.CommandTag, error)  // pgxpool/batch_results.go:14
func (br *poolBatchResults) Query() (pgx.Rows, error)          // pgxpool/batch_results.go:18
func (br *poolBatchResults) QueryRow() pgx.Row                 // pgxpool/batch_results.go:22
func (br *poolBatchResults) Close() error                      // pgxpool/batch_results.go:26
func (br *poolBatchResults) Tx() pgx.Tx                        // pgxpool/batch_results.go:35
```

## Package `pgconn`

### `pgconn.PgError` (errors.go)

```go
type PgError struct {                    // pgconn/errors.go:31
	Severity            string          // errors.go:32
	Message             string          // errors.go:35
	Detail              string          // errors.go:36
	Hint                string          // errors.go:37
	Position            int32           // errors.go:38
	InternalPosition    int32           // errors.go:39
	InternalQuery       string          // errors.go:40
	Where               string          // errors.go:41
	SchemaName          string          // errors.go:42
	TableName           string          // errors.go:43
	ColumnName          string          // errors.go:44
	DataTypeName        string          // errors.go:45
	ConstraintName      string          // errors.go:46
	File                string          // errors.go:47
	Line                int32           // errors.go:48
	Routine             string          // errors.go:49
}
func (pe *PgError) Error() string        // errors.go:52
func (pe *PgError) SQLState() string     // errors.go:57
func SafeToRetry(err error) bool         // errors.go:13 — a free function, NOT a *PgError method
```

### `pgconn.PgConn` (pgconn.go) — context usage summary

All network operations take ctx: `ReceiveMessage` (:665), `Close(ctx)` (:819),
`Prepare` (:1046), `Deallocate` (:1112), `CancelRequest` (:1186),
`WaitForNotification` (:1266), `Exec` (:1300), `ExecParams` (:1358),
`ExecPrepared` (:1384), `CopyTo` (:1487), `CopyFrom` (:1546), `ExecBatch` (:2155),
`Ping` (:2257), `SyncConn` (:2308), `StartPipeline` (:2605). Ctx-less (all local):
`Conn()` (:777), `ProtocolVersion` (:784), `PID` (:789), `TxStatus` (:802),
`SecretKey` (:807), `Frontend` (:812), `CleanupDone()` (:900), `IsClosed()` (:907),
`IsBusy()` (:912), `ParameterStatus(key)` (:942), `EscapeString` (:2220),
`CheckConn` (:2240), `CustomData` (:2326), `Hijack()` (:2353).

## Non-context methods (OQ1)

Verdict per public ctx-less method: does a ctx variant exist? Is it I/O or local?

| Method | ctx variant? | Nature | `pgx-context-api` target? |
|---|---|---|---|
| `pgxpool.Conn.Release()` (conn.go:19) | No | pool lifecycle | No — no variant, by design |
| `pgxpool.Conn.Hijack()` (conn.go:71) | No | local detach | No |
| `pgxpool.Conn.Conn()` (conn.go:119) | No | accessor | No |
| `pgxpool.Pool.Close()` (pool.go:483) | No | pool lifecycle | No — no variant |
| `pgxpool.Pool.Reset()` (pool.go:760) | No | pool lifecycle | No — no variant |
| `pgxpool.Pool.Stat()` / `Stat.*` (pool.go:768, stat.go) | No | local snapshot | No |
| `pgx.Tx.Conn()` (pgxpool/tx.go:81) | No | accessor | No |
| `pgx.Tx.LargeObjects()` (pgxpool/tx.go:54) | No | returns handle | No — the handle's ops are ctx-bound |
| `pgx.Conn.IsClosed()` (conn.go:440) | No | local check | No |
| `pgx.Conn.PgConn/TypeMap/Config()` (conn.go:468-474) | No | accessors | No |
| `pgx.Batch.Queue/Len/BeginTx` (batch.go:91/101/74) | No | local struct building | No |
| `pgx.BatchResults.Exec/Query/QueryRow/Close/Tx` (batch.go:108-137) | No | consume earlier `SendBatch(ctx)` results | No — no variant; ctx captured at SendBatch |
| `pgx.Rows.Close/Err/CommandTag/FieldDescriptions/Scan/Values/RawValues/Conn/TypeMap` (rows.go:30-78) | No | local/buffered reads; `Close` performs cleanup | No — no variant |
| `pgx.Rows.Next()` (rows.go:52) | None in this checkout | advances results (may read from wire) | No variant exists — see divergence warning |
| `pgx.LargeObject.Read/Write/Seek/Tell/Truncate/Close` (large_objects.go:77-158) | No | real DB round-trips; ctx bound at `LargeObjects.Open/Create` | No — no variant; by-design captured context |
| `pgconn.PgConn` accessors + `Hijack` (pgconn.go) | No | local | No |
| `pgx.NamedArgs/StrictNamedArgs.RewriteQuery` (named_args.go:26,35) | takes ctx | local rewriting | N/A |

## Conclusion (OQ1)

**`pgx-context-api` has no real targets.** In this checkout there is no public method
that both performs database/network I/O and lacks a context parameter while a
context-taking variant exists. Every query/execution/copy/prepare/transaction surface
is uniformly ctx-first. The ctx-less methods are pure accessors, local struct
operations, or lifecycle/result-handle methods that pgx deliberately ships without a
ctx variant (`Release`, `Hijack`, `Pool.Close`, `Pool.Reset`, `BatchResults.*`,
`Rows.Close`, `LargeObject.*` — the latter two consume results with the context
captured at `SendBatch`/`Open`). A `pgx-context-api` rule as specified has nothing to
fire on; the rule is removed from the catalog per the lint-rules spec ("if there are
none, the rule is removed from the catalog").

Decision: **remove `pgx-context-api` from the rule catalog** (recorded in
design.md, OQ1 resolved).
