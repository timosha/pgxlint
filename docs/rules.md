# pgxlint rule catalog

Generated from the rule registry (internal/analysis); do not edit by hand.
Regenerate with `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`.

## P1

| Rule | Severity | Default | Description |
|---|---|---|---|
| [pgx-begin-func-hint](https://pkg.go.dev/github.com/jackc/pgx/v5#BeginFunc) | Info | on | a linear manual transaction is a candidate for pgx.BeginFunc |
| [pgx-begin-err-unchecked](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Begin) | High | on | a tx value is used before the err returned by Begin is checked |
| [pgx-conn-in-service](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn) | Medium | on | a *pgx.Conn declared in a package outside the allowlist |
| [pgx-error-is-check](https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows) | Medium | on | pgx sentinels compared with == instead of errors.Is; PgError via type assertion instead of errors.As |
| [pgx-exec-in-loop](https://pkg.go.dev/github.com/jackc/pgx/v5#Batch) | Medium | on | Exec/Query inside a for loop over a collection without Batch/CopyFrom |
| [pgx-pool-config](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Config.MaxConns) | Low | on | pool configuration without an explicit MaxConns or MaxConnLifetimeJitter |
| [pgx-pool-stat-metrics](https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Stat) | Info | off | a pgxpool.Pool is created in a package that never accesses Stat() |
| [pgx-queryrow-scan-err](https://pkg.go.dev/github.com/jackc/pgx/v5#Row.Scan) | High | on | the err from QueryRow(...).Scan is overwritten before its first check |
| [pgx-rollback-no-defer](https://pkg.go.dev/github.com/jackc/pgx/v5#Tx.Rollback) | Info | on | Rollback called only in a branch without defer; the connection leaks on panic |
| [pgx-rows-close-missing](https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Close) | High | on | a pgx.Rows value is never closed in the function that obtained it |
| [pgx-rows-err-missing](https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Err) | High | on | a manually iterated pgx.Rows value never has Err() checked after the loop |
| [pgx-rowto-missing](https://pkg.go.dev/github.com/jackc/pgx/v5#CollectRows) | Info | off | a manual rows.Next/rows.Scan loop instead of pgx.CollectRows with a RowTo* collector |
| [pgx-sql-errnorows](https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows) | High | on | a native pgx error is compared against sql.ErrNoRows, which never matches |
| [pgx-stdlib-import](https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib) | High | on | sql.Open("pgx"/"pgx/v5") without a blank import of pgx/v5/stdlib |
| [pgx-tracer-missing](https://pkg.go.dev/github.com/jackc/pgx/v5#ConnConfig) | Info | off | a connection or pool is created without ConnConfig.Tracer set in the package |
| [pgx-v4-import](https://pkg.go.dev/github.com/jackc/pgx/v5) | Medium | on | a single package imports both pgx/v4 and pgx/v5 |
| [pgx-namedargs-mix](https://pkg.go.dev/github.com/jackc/pgx/v5#NamedArgs) | Medium | on | constant SQL mixes positional $n and named @name placeholders (pgx.NamedArgs) |
| [pgx-placeholder-count](https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Query) | High | on | the number of $n placeholders differs from the number of call arguments |
| [pgx-missing-rollback](https://pkg.go.dev/github.com/jackc/pgx/v5#Tx.Rollback) | High | on | no defer tx.Rollback and no Rollback reachable after Begin |

## P2

| Rule | Severity | Default | Description |
|---|---|---|---|
| [pgx-pgerror-code](https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#PgError) | Medium | on | 40P01/40001 handling lacks a retry, or the retry loop omits errors.As and the code check |
| [pgx-batch-close](https://pkg.go.dev/github.com/jackc/pgx/v5#BatchResults.Close) | High | on | a pgx.BatchResults value from SendBatch is not closed on some path |
| [pgx-external-call-in-tx](https://pkg.go.dev/github.com/jackc/pgx/v5#Tx) | Info | on | an external client call (net/http, Redis, gRPC) inside an open transaction |
| [pgx-tx-pool-bypass](https://github.com/jackc/pgx/issues/2499) | High | on | pool Query/QueryRow/Exec/SendBatch/CopyFrom/Begin on the same pool inside an open transaction (pgx #2499) |
| [pgx-tx-use-after-close](https://pkg.go.dev/github.com/jackc/pgx/v5#Tx) | High | on | a pgx.Tx method is called after Commit/Rollback of the same transaction |

## Off-by-default policy

Speculative rules (`pgx-rowto-missing`, `pgx-tracer-missing`, `pgx-pool-stat-metrics`, and the deferred P3 rules `pgx-batch-atomicity`, `pgx-copyfrom-limits`) never fire under the default configuration; enable them explicitly in the settings.

Severity mechanics: one rule = one stable ID = exactly one severity;
diagnostics carry the `[rule-id] Severity:` prefix.
