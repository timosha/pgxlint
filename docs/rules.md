# pgxlint rule catalog

Generated from the rule registry (internal/analysis); do not edit by hand.
Regenerate with `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`.

## P1

| Rule | Severity | Default | Description |
|---|---|---|---|
| [pgx-begin-func-hint](#pgx-begin-func-hint) | Info | on | a linear manual transaction is a candidate for pgx.BeginFunc |
| [pgx-begin-err-unchecked](#pgx-begin-err-unchecked) | High | on | a tx value is used before the err returned by Begin is checked |
| [pgx-conn-in-service](#pgx-conn-in-service) | Medium | on | a *pgx.Conn declared in a package outside the allowlist |
| [pgx-error-is-check](#pgx-error-is-check) | Medium | on | pgx sentinels compared with == instead of errors.Is; PgError via type assertion instead of errors.As |
| [pgx-sql-errnorows](#pgx-sql-errnorows) | High | on | a native pgx error is compared against sql.ErrNoRows, which never matches |
| [pgx-exec-in-loop](#pgx-exec-in-loop) | Medium | on | Exec/Query/QueryRow inside a for loop on a loop-invariant pgx receiver without Batch/CopyFrom |
| [pgx-sendbatch-in-loop](#pgx-sendbatch-in-loop) | Info | off | SendBatch called inside a for loop |
| [pgx-pool-config](#pgx-pool-config) | Low | off | pool configuration without an explicit MaxConns or MaxConnLifetimeJitter |
| [pgx-pool-close-missing](#pgx-pool-close-missing) | Low | off | a pgxpool.Pool is created in a package that never calls Close() |
| [pgx-pool-stat-metrics](#pgx-pool-stat-metrics) | Info | off | a pgxpool.Pool is created in a package that never accesses Stat() |
| [pgx-queryrow-scan-err](#pgx-queryrow-scan-err) | High | on | the err from QueryRow(...).Scan is overwritten before its first check |
| [pgx-rows-err-missing](#pgx-rows-err-missing) | High | on | a manually iterated pgx.Rows value never has Err() checked after the loop |
| [pgx-rows-close-missing](#pgx-rows-close-missing) | High | on | a pgx.Rows value obtained from a Query call or received as a parameter is never closed in its function |
| [pgx-rowto-missing](#pgx-rowto-missing) | Info | off | a manual rows.Next/rows.Scan loop instead of pgx.CollectRows with a RowTo* collector |
| [pgx-stdlib-import](#pgx-stdlib-import) | High | on | sql.Open("pgx"/"pgx/v5") without a blank import of pgx/v5/stdlib |
| [pgx-tracer-missing](#pgx-tracer-missing) | Info | off | a connection or pool is created without ConnConfig.Tracer set in the package |
| [pgx-v4-import](#pgx-v4-import) | Medium | on | a single package imports both pgx/v4 and pgx/v5 |
| [pgx-namedargs-mix](#pgx-namedargs-mix) | Medium | on | constant SQL mixes positional $n and named @name placeholders (pgx.NamedArgs) |
| [pgx-placeholder-count](#pgx-placeholder-count) | High | on | the number of $n placeholders differs from the number of call arguments |
| [pgx-sql-concat](#pgx-sql-concat) | Medium | off | SQL argument built with fmt.Sprintf or string concatenation |
| [pgx-missing-rollback](#pgx-missing-rollback) | High | on | no defer tx.Rollback: no Rollback at all, or Rollback only in a branch without defer |

### pgx-begin-func-hint

Info · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#BeginFunc)

a linear manual transaction is a candidate for pgx.BeginFunc

Vulnerable code:

```go
func linear(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx) // ← pgx-begin-func-hint
    if err != nil {
        return err
    }
    return tx.Commit(ctx)
}
```

Diagnostic:

`linear manual transaction; consider pgx.BeginFunc which manages Rollback and error propagation`

Fixed code:

```go
func linear(ctx context.Context, pool *pgxpool.Pool) error {
    return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
        _, err := tx.Exec(ctx, "SELECT 1")
        return err
    })
}
```

False positives:

- not flagged when the manual transaction contains branching (e.g. Rollback in an error branch, a loop, or a deferred Rollback): only a linear Begin/Commit pair is a candidate
- not flagged when the transaction is opened via pgx.BeginFunc/pgx.BeginTxFunc

### pgx-begin-err-unchecked

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Begin)

a tx value is used before the err returned by Begin is checked

Vulnerable code:

```go
func work(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx) // ← pgx-begin-err-unchecked
    _, _ = tx.Exec(ctx, "SELECT 1")
    return tx.Commit(ctx)
}
```

Diagnostic:

`tx is used before the err returned by Begin is checked; check err first to avoid a nil panic`

Fixed code:

```go
func work(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    _, _ = tx.Exec(ctx, "SELECT 1")
    return tx.Commit(ctx)
}
```

False positives:

- not flagged when err is checked before the first tx method call: an if err != nil comparison, errors.Is/errors.As on err, a return propagating err, or a require/assert.NoError-style assert all count as a check
- no false positives measured on the calibration corpus (0 findings); mitigation: disable the rule via configuration

### pgx-conn-in-service

Medium · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn)

a *pgx.Conn declared in a package outside the allowlist

Vulnerable code:

```go
type Service struct {
    conn *pgx.Conn // ← pgx-conn-in-service
}
```

Diagnostic:

`field conn of type *pgx.Conn in a service package; pgx.Conn is intended for CLI tools and migrations (allowlist: cmd/..., */cmd/...)`

Fixed code:

```go
type Service struct {
    pool *pgxpool.Pool
}
```

False positives:

- not flagged when the package matches the conn-allowlist (default: cmd/..., */cmd/...); the allowlist is configurable
- migration packages are a measured false-positive class on the calibration corpus: the default allowlist does not cover them yet; extending it is a documented follow-up

### pgx-error-is-check

Medium · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows)

pgx sentinels compared with == instead of errors.Is; PgError via type assertion instead of errors.As

Vulnerable code:

```go
func status(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "SELECT 1")
    if err == pgx.ErrTxClosed { // ← pgx-error-is-check
        return err
    }
    return nil
}
```

Diagnostic:

`compare pgx errors with errors.Is instead of == (sentinel comparison)`

Fixed code:

```go
func status(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "SELECT 1")
    if errors.Is(err, pgx.ErrTxClosed) {
        return err
    }
    return nil
}
```

False positives:

- not flagged when errors.Is/errors.As is already used: only ==/!= on a pgx sentinel and a *pgconn.PgError type assertion are reported
- not flagged when the compared sentinel belongs to database/sql (e.g. err == sql.ErrNoRows): that check is the pgx-sql-errnorows domain, not this rule
- a *pgconn.PgError type assertion is false-positive-leaning with a pgx-native driver (the error is returned unwrapped there); the errors.As guidance matters for the database/sql path (measured on the calibration corpus)

### pgx-sql-errnorows

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows)

a native pgx error is compared against sql.ErrNoRows, which never matches

Vulnerable code:

```go
func findName(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
    if err == sql.ErrNoRows { // ← pgx-sql-errnorows
        return err
    }
    return err
}
```

Diagnostic:

`comparison with sql.ErrNoRows never matches a pgx error; use pgx.ErrNoRows`

Fixed code:

```go
func findName(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
    if errors.Is(err, pgx.ErrNoRows) {
        return err
    }
    return err
}
```

False positives:

- not flagged when the error is compared with pgx.ErrNoRows (the sentinel that matches native pgx calls)
- not flagged when the compared error has no native pgx origin (e.g. errors.Is(err, sql.ErrNoRows) on an arbitrary error)

### pgx-exec-in-loop

Medium · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Batch)

Exec/Query/QueryRow inside a for loop on a loop-invariant pgx receiver without Batch/CopyFrom

Vulnerable code:

```go
func execInRange(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    for _, id := range ids {
        _, _ = pool.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id) // ← pgx-exec-in-loop
    }
    return nil
}
```

Diagnostic:

`Exec inside a loop; use pgx.Batch or CopyFrom for bulk operations`

Fixed code:

```go
func execInRange(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    batch := &pgx.Batch{}
    for _, id := range ids {
        batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
    }
    return pool.SendBatch(ctx, batch).Close()
}
```

False positives:

- not flagged when the loop body uses pgx.Batch or CopyFrom (Queue/SendBatch) for the bulk operation
- not flagged when the loop is a retry loop: a time.Sleep or a backoff-library call (e.g. Backoff/Retry) between attempts exempts it
- the exemption is per loop body: an enclosing loop's Batch/retry exemption does not extend to a nested loop whose own body has neither
- not flagged when the receiver depends on the loop iteration — manual cross-shard fan-out: a range-value receiver (shard.Query), a range-key index (r.shards[k].Query), a body alias from a loop variable (shard := r.shards[i]), or a container assigned inside the loop (pools[k] = ...); loop-invariant body aliases (shard := r.shards[shardID] with shardID declared before the loop) are still reported
- loop dependence is name-based: a receiver produced by calling a closure that captures the loop variable is not recognized, and a name shadowed inside the loop is treated as the outer binding (known limitations)
- migration packages are a measured false-positive class on the calibration corpus: deliberate row-by-row statements in migrations are reported

### pgx-sendbatch-in-loop

Info · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.SendBatch)

SendBatch called inside a for loop

Vulnerable code:

```go
func upsertAll(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    for _, id := range ids {
        batch := &pgx.Batch{}
        batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
        br := pool.SendBatch(ctx, batch) // ← pgx-sendbatch-in-loop
        if err := br.Close(); err != nil {
            return err
        }
    }
    return nil
}
```

Diagnostic:

`SendBatch inside a loop; queue all queries into one pgx.Batch and send once after the loop`

Fixed code:

```go
func upsertAll(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    batch := &pgx.Batch{}
    for _, id := range ids {
        batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
    }
    return pool.SendBatch(ctx, batch).Close()
}
```

False positives:

- not reported under the default configuration — the rule is off-by-default and must be enabled explicitly
- not flagged when a single SendBatch runs once after the loop (queries are queued inside it)
- not flagged when the receiver depends on the loop iteration (a per-shard batch)
- batches of unbounded size or deliberate chunking are still reported (known false-positive class)

### pgx-pool-config

Low · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Config.MaxConns)

pool configuration without an explicit MaxConns or MaxConnLifetimeJitter

Vulnerable code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    cfg, err := pgxpool.ParseConfig(dsn) // ← pgx-pool-config
    if err != nil {
        return nil, err
    }
    return pgxpool.NewWithConfig(ctx, cfg)
}
```

Diagnostic:

`pool configuration does not set MaxConns explicitly; the default max(4, runtime.NumCPU()) does not fit services`

Fixed code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    cfg, err := pgxpool.ParseConfig(dsn)
    if err != nil {
        return nil, err
    }
    cfg.MaxConns = 10
    cfg.MaxConnLifetimeJitter = 30 * time.Second
    return pgxpool.NewWithConfig(ctx, cfg)
}
```

False positives:

- not flagged when both MaxConns and MaxConnLifetimeJitter are assigned to the config in the same function before the pool is constructed
- not flagged when no pgxpool.ParseConfig result or *pgxpool.Config value flows into a pgxpool.New / NewWithConfig call in the function
- CLI tools and small apps where the pool defaults are acceptable are known false positives; mitigation: the rule is Low severity and can be disabled via configuration

### pgx-pool-close-missing

Low · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Close)

a pgxpool.Pool is created in a package that never calls Close()

Vulnerable code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    return pgxpool.New(ctx, dsn) // ← pgx-pool-close-missing
}
```

Diagnostic:

`pgxpool.Pool created but Close() is never called in the package; close the pool on shutdown`

Fixed code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    pool, err := pgxpool.New(ctx, dsn)
    if err != nil {
        return nil, err
    }
    go func() {
        <-ctx.Done()
        pool.Close()
    }()
    return pool, nil
}
```

False positives:

- not reported under the default configuration — the rule is off-by-default and must be enabled explicitly
- not flagged when any expression of the package calls pool.Close()
- closing the pool in another package is not detected (per-package analysis)

### pgx-pool-stat-metrics

Info · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Stat)

a pgxpool.Pool is created in a package that never accesses Stat()

Vulnerable code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    return pgxpool.New(ctx, dsn) // ← pgx-pool-stat-metrics
}
```

Diagnostic:

`pgxpool.Pool created but Stat() is never accessed in the package; export pool metrics for observability`

Fixed code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    pool, err := pgxpool.New(ctx, dsn)
    if err != nil {
        return nil, err
    }
    go func() { _ = pool.Stat() }()
    return pool, nil
}
```

False positives:

- not reported under the default configuration — the rule is off-by-default and must be enabled explicitly
- not flagged when any expression of the package accesses pool.Stat()

### pgx-queryrow-scan-err

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Row.Scan)

the err from QueryRow(...).Scan is overwritten before its first check

Vulnerable code:

```go
func load(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name) // ← pgx-queryrow-scan-err
    err = pool.Ping(ctx)
    return err
}
```

Diagnostic:

`err from QueryRow(...).Scan is overwritten before its first check; the query error is lost`

Fixed code:

```go
func load(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name)
    if err != nil {
        return err
    }
    return pool.Ping(ctx)
}
```

False positives:

- not flagged when err is checked before any reassignment: an err != nil if, a return of err, errors.Is/errors.As, or a require.NoError/assert.NoError call
- not flagged when the function returns error and every overwrite before the first check wraps the original error (fmt.Errorf("...: %w", err)) — the P2 wrapper suppression
- not flagged for pool.QueryRow(...).Scan(...) used as a statement without an err assignment (errcheck's domain)

### pgx-rows-err-missing

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Err)

a manually iterated pgx.Rows value never has Err() checked after the loop

Vulnerable code:

```go
func users(ctx context.Context, pool *pgxpool.Pool) error {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return err
    }
    defer rows.Close()
    for rows.Next() { // ← pgx-rows-err-missing
        var v int
        if err := rows.Scan(&v); err != nil {
            return err
        }
    }
    return nil
}
```

Diagnostic:

`rows.Next() loop never checks rows.Err(): an early network error silently truncates the result set`

Fixed code:

```go
func users(ctx context.Context, pool *pgxpool.Pool) error {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return err
    }
    defer rows.Close()
    for rows.Next() {
        var v int
        if err := rows.Scan(&v); err != nil {
            return err
        }
    }
    return rows.Err()
}
```

False positives:

- not flagged when rows.Err() is called in the same function after the loop (returning it counts)
- not flagged when rows is consumed by a pgx collector (pgx.CollectRows, pgx.CollectOneRow, pgx.CollectExactlyOneRow, pgx.ForEachRow, pgx.AppendRows)
- a deferred rows.Err() does not count as a check — the deferred result is discarded

### pgx-rows-close-missing

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Close)

a pgx.Rows value obtained from a Query call or received as a parameter is never closed in its function

Vulnerable code:

```go
func users(ctx context.Context, pool *pgxpool.Pool) error {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users") // ← pgx-rows-close-missing
    if err != nil {
        return err
    }
    for rows.Next() {
        var v int
        if err := rows.Scan(&v); err != nil {
            return err
        }
    }
    return rows.Err()
}
```

Diagnostic:

`rows from Query are never closed: an early return leaves the connection held; add defer rows.Close()`

Fixed code:

```go
func users(ctx context.Context, pool *pgxpool.Pool) error {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return err
    }
    defer rows.Close()
    for rows.Next() {
        var v int
        if err := rows.Scan(&v); err != nil {
            return err
        }
    }
    return rows.Err()
}
```

False positives:

- not flagged when rows.Close() is called in the function, via defer or explicitly
- not flagged when rows is consumed by a pgx collector (pgx.CollectRows, pgx.CollectOneRow, pgx.CollectExactlyOneRow, pgx.ForEachRow, pgx.AppendRows)
- not flagged when the close duty is transferred: rows is returned to the caller, stored into a composite value or struct field, sent over a channel, or passed as an argument to a helper call — the callee owns closing it
- a function that receives a pgx.Rows parameter and never closes it (no Close, collector, or re-escape) is reported

### pgx-rowto-missing

Info · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#CollectRows)

a manual rows.Next/rows.Scan loop instead of pgx.CollectRows with a RowTo* collector

Vulnerable code:

```go
func users(ctx context.Context, pool *pgxpool.Pool) ([]User, error) {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    var users []User
    for rows.Next() { // ← pgx-rowto-missing
        var u User
        if err := rows.Scan(&u.ID, &u.Name); err != nil {
            return nil, err
        }
        users = append(users, u)
    }
    return users, rows.Err()
}
```

Diagnostic:

`manual rows.Next/rows.Scan loop; consider pgx.CollectRows with a RowTo* collector`

Fixed code:

```go
func users(ctx context.Context, pool *pgxpool.Pool) ([]User, error) {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    return pgx.CollectRows(rows, pgx.RowToStructByPos[User])
}
```

False positives:

- not reported under the default configuration — the rule is off-by-default and must be enabled explicitly
- not flagged when the loop condition is not a pgx rows.Next() call or the body does not call rows.Scan on the iterated rows (e.g. pgx.CollectRows is used)

### pgx-stdlib-import

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib)

sql.Open("pgx"/"pgx/v5") without a blank import of pgx/v5/stdlib

Vulnerable code:

```go
import (
    "database/sql"
)

func openDB(dsn string) (*sql.DB, error) {
    return sql.Open("pgx", dsn) // ← pgx-stdlib-import
}
```

Diagnostic:

`sql.Open("pgx") requires a blank import of github.com/jackc/pgx/v5/stdlib; the driver may be registered in another package`

Fixed code:

```go
import (
    "database/sql"

    _ "github.com/jackc/pgx/v5/stdlib"
)

func openDB(dsn string) (*sql.DB, error) {
    return sql.Open("pgx", dsn)
}
```

False positives:

- not flagged when the package contains a blank import of github.com/jackc/pgx/v5/stdlib, or when the driver name is not "pgx"/"pgx/v5"
- known limitation: the driver may be registered in another package (e.g. in main); registering stdlib centrally suppresses the report
- test files are skipped under the default skip-tests configuration

### pgx-tracer-missing

Info · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#ConnConfig)

a connection or pool is created without ConnConfig.Tracer set in the package

Vulnerable code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    return pgxpool.New(ctx, dsn) // ← pgx-tracer-missing
}
```

Diagnostic:

`pool/connection created without ConnConfig.Tracer set in the package; observability is missing (known limitation: configuration may live in another package)`

Fixed code:

```go
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    cfg, err := pgxpool.ParseConfig(dsn)
    if err != nil {
        return nil, err
    }
    cfg.ConnConfig.Tracer = &queryTracer{}
    return pgxpool.NewWithConfig(ctx, cfg)
}
```

False positives:

- not reported under the default configuration — the rule is off-by-default and must be enabled explicitly
- not flagged when an assignment to a Tracer field (cfg.Tracer or cfg.ConnConfig.Tracer) exists anywhere in the package
- known limitation: a Tracer configured in another package is invisible to per-package analysis and is still reported

### pgx-v4-import

Medium · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5)

a single package imports both pgx/v4 and pgx/v5

Vulnerable code:

```go
import (
    "context"

    pgxv4 "github.com/jackc/pgx/v4"
    pgxv5 "github.com/jackc/pgx/v5" // ← pgx-v4-import
)

func sentinels() error {
    _ = pgxv4.ErrNoRows
    _ = pgxv5.ErrNoRows
    return nil
}
```

Diagnostic:

`package imports both pgx/v4 and pgx/v5; use a single major version`

Fixed code:

```go
import (
    "context"

    pgxv5 "github.com/jackc/pgx/v5"
)

func sentinels() error {
    _ = pgxv5.ErrNoRows
    return nil
}
```

False positives:

- not flagged when the package imports a single major version (only pgx/v4 or only pgx/v5)
- known limitation: mixing across different packages of a module is not detected (analysis is per-package)

### pgx-namedargs-mix

Medium · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#NamedArgs)

constant SQL mixes positional $n and named @name placeholders (pgx.NamedArgs)

Vulnerable code:

```go
func query(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Query(ctx, "select * from t where a = $1 and b = @b", pgx.NamedArgs{"b": 2}, 1) // ← pgx-namedargs-mix
    return err
}
```

Diagnostic:

`the query mixes positional $n placeholders with named @name placeholders: pgx.NamedArgs rewrites @name to $n and cannot be combined with positional arguments`

Fixed code:

```go
func query(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Query(ctx, "select * from t where a = @a and b = @b", pgx.NamedArgs{"a": 1, "b": 2})
    return err
}
```

False positives:

- not flagged when the SQL contains only positional $n or only named @name placeholders
- not flagged when the @ sign appears inside a string literal, quoted identifier, comment, or dollar-quoted section of the SQL
- not flagged when the SQL is not a compile-time string constant (a variable, fmt.Sprintf) — non-constant SQL is silently skipped

### pgx-placeholder-count

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Query)

the number of $n placeholders differs from the number of call arguments

Vulnerable code:

```go
func byID(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "UPDATE users SET name=$1, email=$2 WHERE id=$3", "Ann", "ann@example.com") // ← pgx-placeholder-count
    return err
}
```

Diagnostic:

`SQL contains 3 placeholders but the call passes 2 arguments`

Fixed code:

```go
func byID(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "UPDATE users SET name=$1, email=$2 WHERE id=$3", "Ann", "ann@example.com", 1)
    return err
}
```

False positives:

- not flagged when the SQL is not a constant string (dynamic concatenation, fmt.Sprintf, Squirrel) — silently skipped
- not flagged when the SQL uses @name placeholders with pgx.NamedArgs or the call passes a QueryRewriter argument — pgx rewrites the SQL at execution time, so the count is not statically verifiable at P1
- not flagged when repeated $n placeholders map to one argument (distinct placeholders are counted: `SELECT $1 + $1` with one argument)

### pgx-sql-concat

Medium · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Query)

SQL argument built with fmt.Sprintf or string concatenation

Vulnerable code:

```go
func userByName(ctx context.Context, pool *pgxpool.Pool, name string) error {
    _, err := pool.Query(ctx, fmt.Sprintf("SELECT * FROM users WHERE name = '%s'", name)) // ← pgx-sql-concat
    return err
}
```

Diagnostic:

`SQL built with fmt.Sprintf or string concatenation; use query parameters ($1, $2) instead of interpolation`

Fixed code:

```go
func userByName(ctx context.Context, pool *pgxpool.Pool, name string) error {
    _, err := pool.Query(ctx, "SELECT * FROM users WHERE name = $1", name)
    return err
}
```

False positives:

- not reported under the default configuration — the rule is off-by-default and must be enabled explicitly
- not flagged when the SQL argument is a compile-time constant
- not flagged when the base string contains no SQL keyword (log messages and similar)
- not flagged when the dynamic fragments are pgx.Identifier.Sanitize() results or variables assigned from them in the same function (the trust is flow-insensitive: a later unsanitized reassignment of the same identifier is not seen)
- SQL built with strings.Builder, strings.Join, or query builders (Squirrel) is not detected (known limitation)

### pgx-missing-rollback

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Tx.Rollback)

no defer tx.Rollback: no Rollback at all, or Rollback only in a branch without defer

Vulnerable code:

```go
func doWork(ctx context.Context, conn *pgx.Conn) error {
    tx, err := conn.Begin(ctx) // ← pgx-missing-rollback
    if err != nil {
        return err
    }
    return tx.Commit(ctx)
}
```

Diagnostic:

`transaction from Begin has no deferred Rollback; a panic or early return leaks the connection`

Fixed code:

```go
func doWork(ctx context.Context, conn *pgx.Conn) error {
    tx, err := conn.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    return tx.Commit(ctx)
}
```

False positives:

- not flagged when the transaction value is returned from the function (a tx factory) or when it is opened via pgx.BeginFunc / pgx.BeginTxFunc
- not flagged when a deferred tx.Rollback(ctx) is present; with the P2 phase active, Rollback reachable on every path also suppresses the report
- not flagged in _test.go files (skipped by the default skip-tests configuration)

## P2

| Rule | Severity | Default | Description |
|---|---|---|---|
| [pgx-pgerror-code](#pgx-pgerror-code) | Info | off | 40P01/40001 handling lacks a retry, or the retry loop omits errors.As and the code check |
| [pgx-acquire-release](#pgx-acquire-release) | High | on | a connection from pool.Acquire is not released on some path |
| [pgx-release-with-open-tx](#pgx-release-with-open-tx) | High | on | Release() called on a pooled connection while a transaction from the same connection is still open |
| [pgx-pool-conn-close](#pgx-pool-conn-close) | Low | on | Close() on the underlying *pgx.Conn of a pooled connection |
| [pgx-batch-close](#pgx-batch-close) | High | on | a pgx.BatchResults value from SendBatch is not closed on some path |
| [pgx-external-call-in-tx](#pgx-external-call-in-tx) | Medium | on | an external client call (net/http, Redis, gRPC) inside an open transaction |
| [pgx-waitfornotification-hold](#pgx-waitfornotification-hold) | Medium | off | WaitForNotification on a pooled connection holds it indefinitely |
| [pgx-tx-pool-bypass](#pgx-tx-pool-bypass) | High | on | pool Query/QueryRow/Exec/SendBatch/CopyFrom/Begin on the same pool inside an open transaction (pgx #2499) |
| [pgx-tx-use-after-close](#pgx-tx-use-after-close) | High | on | a pgx.Tx method is called after Commit/Rollback of the same transaction |
| [pgx-conn-concurrency](#pgx-conn-concurrency) | Info | off | a *pgx.Conn, *pgxpool.Conn or pgx.Tx value escapes into a goroutine (go statement, errgroup Go, channel send) while the parent may still use it |

### pgx-pgerror-code

Info · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#PgError)

40P01/40001 handling lacks a retry, or the retry loop omits errors.As and the code check

Vulnerable code:

```go
func update(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "UPDATE t SET x=1")
    var pgErr *pgconn.PgError
    if errors.As(err, &pgErr) && pgErr.Code == "40P01" { // ← pgx-pgerror-code
        return err
    }
    return err
}
```

Diagnostic:

`SQLSTATE 40P01/40001 handled without a retry; deadlock and serialization failures are recoverable — retry the transaction`

Fixed code:

```go
func update(ctx context.Context, pool *pgxpool.Pool) error {
    for attempt := 0; attempt < 3; attempt++ {
        _, err := pool.Exec(ctx, "UPDATE t SET x=1")
        var pgErr *pgconn.PgError
        if errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001") {
            time.Sleep(time.Second)
            continue
        }
        return err
    }
    return nil
}
```

False positives:

- not flagged when the handler body retries: a loop or a call to a same-package retry helper (retry, retryTx, withRetry, doWithRetry)
- not flagged when a same-package retry exists anywhere in the file: a for-loop with time.Sleep, a Backoff call or a Retry call suppresses the whole package
- not flagged for non-retryable SQLSTATE codes (e.g. 23505) and for handling that does not match `*pgconn.PgError` via `errors.As`

### pgx-acquire-release

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Acquire)

a connection from pool.Acquire is not released on some path

Vulnerable code:

```go
func fetchUser(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx) // ← pgx-acquire-release
    if err != nil {
        return err
    }
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}
```

Diagnostic:

`connection from pool.Acquire is not released on every path; call Release() or use defer conn.Release()`

Fixed code:

```go
func fetchUser(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}
```

False positives:

- not flagged when the connection is released on every path: `defer conn.Release()` declared after `Acquire`, or a straight-line `conn.Release()` before every return
- not flagged when ownership escapes the function: the conn is returned to the caller, passed to a same-package helper that releases it, or stored into a wrapper struct field

### pgx-release-with-open-tx

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Conn.Release)

Release() called on a pooled connection while a transaction from the same connection is still open

Vulnerable code:

```go
func fetchAll(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    tx, err := conn.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    defer conn.Release() // ← pgx-release-with-open-tx
    _, err = tx.Exec(ctx, "UPDATE t SET x=1")
    return err
}
```

Diagnostic:

`Release() while a transaction from the same connection is still open; commit or roll back before releasing`

Fixed code:

```go
func fetchAll(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    tx, err := conn.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    _, err = tx.Exec(ctx, "UPDATE t SET x=1")
    return err
}
```

False positives:

- not flagged when a deferred Rollback/Commit on the transaction is declared after the Release defer (it runs first on unwind, LIFO) or a direct Commit/Rollback runs before the release
- path-insensitive: a textually earlier Commit/Rollback inside a branch that does not execute still suppresses the report, and a guard whose condition contains an `err != nil` subexpression shields the release even when the compound condition is false on some paths
- not flagged when the Release sits in the error guard immediately after Begin/BeginTx — the begin failed and no transaction is open (measured on the corpus, pgx's own Pool.BeginTx)
- not flagged after conn.Hijack() — the caller owns the connection
- not flagged for transactions begun from a different connection or pool value
- cross-function transaction flow is out of scope (per-package analysis)

### pgx-pool-conn-close

Low · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Conn.Release)

Close() on the underlying *pgx.Conn of a pooled connection

Vulnerable code:

```go
func drop(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    conn.Conn().Close(ctx) // ← pgx-pool-conn-close
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}
```

Diagnostic:

`Close() on the underlying conn of a pooled connection destroys it; use conn.Release() instead`

Fixed code:

```go
func drop(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}
```

False positives:

- not flagged when the connection is returned with conn.Release() instead of closing the underlying conn
- not flagged after conn.Hijack() — the caller owns the returned *pgx.Conn and may close it
- not flagged for *pgx.Conn values obtained from pgx.Connect/pgx.ConnectConfig — they are not pooled
- cross-function flows are out of scope (per-package analysis)

### pgx-batch-close

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#BatchResults.Close)

a pgx.BatchResults value from SendBatch is not closed on some path

Vulnerable code:

```go
func fetchAll(ctx context.Context, pool *pgxpool.Pool) error {
    batch := &pgx.Batch{}
    batch.Queue("SELECT 1")
    br := pool.SendBatch(ctx, batch) // ← pgx-batch-close
    err := br.QueryRow().Scan(nil)
    return err
}
```

Diagnostic:

`BatchResults from SendBatch is not closed on every path; call Close() or use defer br.Close()`

Fixed code:

```go
func fetchAll(ctx context.Context, pool *pgxpool.Pool) error {
    batch := &pgx.Batch{}
    batch.Queue("SELECT 1")
    br := pool.SendBatch(ctx, batch)
    defer br.Close()
    err := br.QueryRow().Scan(nil)
    return err
}
```

False positives:

- not flagged when `Close` runs on every path: `defer br.Close()` declared after `SendBatch`, or a `br.Close()` call before every return
- not flagged when ownership escapes: the BatchResults is returned to the caller, passed to a same-package helper that closes it, or stored into a wrapper struct field

### pgx-external-call-in-tx

Medium · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Tx)

an external client call (net/http, Redis, gRPC) inside an open transaction

Vulnerable code:

```go
func fetchInTx(ctx context.Context, pool *pgxpool.Pool, url string) error {
    client := &http.Client{}
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    _, err = client.Get(url) // ← pgx-external-call-in-tx
    if err != nil {
        return err
    }
    return tx.Commit(ctx)
}
```

Diagnostic:

`external client call on client inside an open transaction: the connection is held for the entire duration of the call`

Fixed code:

```go
func fetchInTx(ctx context.Context, pool *pgxpool.Pool, url string) error {
    client := &http.Client{}
    _, err := client.Get(url)
    if err != nil {
        return err
    }
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    return tx.Commit(ctx)
}
```

False positives:

- not flagged when the external call happens before `Begin` or after `Commit`/`Rollback` — outside the open-transaction interval
- not flagged when the function has no open transaction
- not flagged for client types outside the configured package list (net/http, Redis and gRPC clients by default; the list is configurable)

### pgx-waitfornotification-hold

Medium · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.WaitForNotification)

WaitForNotification on a pooled connection holds it indefinitely

Vulnerable code:

```go
func subscribe(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx) // ← pgx-waitfornotification-hold
    if err != nil {
        return err
    }
    defer conn.Release()
    _, err = conn.WaitForNotification(ctx)
    return err
}
```

Diagnostic:

`WaitForNotification holds a pooled connection indefinitely; use a dedicated connection (pgx.Connect or Hijack)`

Fixed code:

```go
func subscribe(ctx context.Context, dsn string) error {
    conn, err := pgx.Connect(ctx, dsn)
    if err != nil {
        return err
    }
    defer conn.Close(ctx)
    _, err = conn.WaitForNotification(ctx)
    return err
}
```

False positives:

- not reported under the default configuration — the rule is off-by-default and must be enabled explicitly
- not flagged for *pgx.Conn values from pgx.Connect/pgx.ConnectConfig — they are not pooled
- not flagged after conn.Hijack() — the caller owns the connection
- short-lived waits on a pooled connection are still reported (known false-positive class)

### pgx-tx-pool-bypass

High · default on · [docs](https://github.com/jackc/pgx/issues/2499)

pool Query/QueryRow/Exec/SendBatch/CopyFrom/Begin on the same pool inside an open transaction (pgx #2499)

Vulnerable code:

```go
func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if _, err := pool.Exec(ctx, "SELECT 1"); err != nil { // ← pgx-tx-pool-bypass
        return err
    }
    return tx.Commit(ctx)
}
```

Diagnostic:

`Exec on the same pool inside an open transaction: self-deadlock risk when the pool is exhausted (pgx #2499)`

Fixed code:

```go
func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
        return err
    }
    return tx.Commit(ctx)
}
```

False positives:

- not flagged when the pool call happens before `Begin` or after `Commit`/`Rollback`
- not flagged when the query runs on the open transaction itself (`tx.Exec`, `tx.Query`); `tx.Begin` inside the interval is a savepoint and is not flagged
- not flagged when the pool is passed to a helper — a bypass through an external handle is the txbypass domain

### pgx-tx-use-after-close

High · default on · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Tx)

a pgx.Tx method is called after Commit/Rollback of the same transaction

Vulnerable code:

```go
func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if err := tx.Commit(ctx); err != nil {
        return err
    }
    _, err = tx.Exec(ctx, "SELECT 2") // ← pgx-tx-use-after-close
    return err
}
```

Diagnostic:

`Exec on a closed transaction: every method returns pgx.ErrTxClosed after Commit/Rollback`

Fixed code:

```go
func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if _, err := tx.Exec(ctx, "SELECT 2"); err != nil {
        return err
    }
    return tx.Commit(ctx)
}
```

False positives:

- not flagged when all tx methods run before the `Commit`/`Rollback` of the same transaction
- not flagged when the tx value is returned to the caller (a transaction factory) — the ownership escapes the function
- not flagged for the `Commit`/`Rollback` calls themselves (the close site does not self-flag)

### pgx-conn-concurrency

Info · default off · [docs](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn)

a *pgx.Conn, *pgxpool.Conn or pgx.Tx value escapes into a goroutine (go statement, errgroup Go, channel send) while the parent may still use it

Vulnerable code:

```go
func refresh(ctx context.Context, conn *pgx.Conn) {
    go func() {
        _ = conn.Ping(ctx) // ← pgx-conn-concurrency
    }()
    _ = conn.Exec(ctx, "SELECT 1") // parent still uses conn
}
```

Diagnostic:

`Conn captured by a goroutine`

Fixed code:

```go
func refresh(ctx context.Context, conn *pgx.Conn) {
    go func() {
        _ = conn.Ping(ctx)
    }()
    // the parent never uses conn after the spawn: a sequential handoff
}
```

False positives:

- not reported when the parent goroutine never uses the value after the spawn (sequential handoff)
- not reported when the connection variable is declared inside the loop body (one connection per goroutine)
- not reported for deferred closures — they run on the parent goroutine and are not anchored
- not reported when the parent-side use follows synchronization the rule recognizes: a `wg.Wait()` tied to a `Done()` in the goroutine body, an errgroup `Wait()` on the same group, or an unconditional receive of a channel the goroutine closes or sends on after its last use of the value
- still reported when synchronization is not recognized: `time.Sleep`/`<-time.After` weak waits, a done channel passed to the goroutine as an argument, or a `select`-arm receive
- measured false-positive rate: 0 reports on the riverqueue/river, pressly/goose and jackc/pgx corpus (2026-12-09, including the errgroup and channel-send extension)

## Off-by-default policy

Rules marked `off` in the tables above (`pgx-rowto-missing`, `pgx-sql-concat`, `pgx-pool-close-missing`, `pgx-sendbatch-in-loop`, `pgx-pool-config`, `pgx-pgerror-code`, `pgx-pool-stat-metrics`, `pgx-tracer-missing`, and the deferred P3 rules `pgx-batch-atomicity`, `pgx-copyfrom-limits`) never fire under the default configuration; enable them explicitly in the settings.

Severity mechanics: one rule = one stable ID = exactly one severity;
diagnostics carry the `[rule-id] Severity:` prefix.
