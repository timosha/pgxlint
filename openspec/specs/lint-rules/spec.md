# lint-rules Specification

## Purpose

The pgxlint rule catalog for the static analyzer of jackc/pgx v5: behavior of each
rule, severity, rollout phase, the off-by-default policy, and boundaries with
existing linters (sqlclosecheck, rowserrcheck, txbypass, errcheck).

## Requirements

### Requirement: pgx-missing-rollback rule
The analyzer SHALL report (High) when, after
`tx, err := <pool>.Begin(ctx)`, the transaction is never rolled back on any
path: no `defer tx.Rollback(ctx)` and no reachable `Rollback` call, or
`Rollback` called only inside a branch without `defer` — the connection
leaks on panic. Factory-returned transactions and
`pgx.BeginFunc`/`pgx.BeginTxFunc` are not flagged.

Phase: P1 (heuristic) → P2 (exact reachability).
Mitigation: disable via configuration.

#### Scenario: No defer Rollback
- **WHEN** a function contains `tx, err := pool.Begin(ctx)` with no `defer tx.Rollback(ctx)` afterwards and the tx is not returned from the function
- **THEN** the analyzer reports a `pgx-missing-rollback` diagnostic

#### Scenario: Rollback only in a branch without defer
- **WHEN** `tx.Rollback(ctx)` is called only inside an error branch without `defer` and on no other path
- **THEN** the analyzer reports a `pgx-missing-rollback` diagnostic (the connection leaks on panic)

#### Scenario: Tx factory is not flagged
- **WHEN** the transaction value is returned from the function or the transaction is opened via `pgx.BeginFunc`/`pgx.BeginTxFunc`
- **THEN** no `pgx-missing-rollback` diagnostic is reported

### Requirement: pgx-begin-err-unchecked rule
The analyzer SHALL report (High) when a `pgx.Tx` value is used before the err
returned by `Begin` is checked — a method call on an unchecked transaction leads
to a nil panic.

Phase: P1 (heuristic) → P2 (refinement with type information).
False positives: no known false positives.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Begin

#### Scenario: tx used without checking err
- **WHEN** after `tx, err := pool.Begin(ctx)` a method of `tx` is called before the first check of err
- **THEN** the analyzer reports a `pgx-begin-err-unchecked` diagnostic

#### Scenario: Err checked before use is not flagged
- **WHEN** err is checked (`if err != nil`) before the first call of a `tx` method
- **THEN** no `pgx-begin-err-unchecked` diagnostic is reported

### Requirement: pgx-tx-use-after-close rule
The analyzer SHALL report (High) when a `pgx.Tx` method is called after
`Commit`/`Rollback` of the same transaction — every method of a closed
transaction returns `pgx.ErrTxClosed`.

Phase: P2.
False positives: no known false positives.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Tx

#### Scenario: tx method after Commit
- **WHEN** between `Commit`/`Rollback` and the end of the function a method of the same tx value is called
- **THEN** the analyzer reports a `pgx-tx-use-after-close` diagnostic

#### Scenario: Methods before close are not flagged
- **WHEN** `tx` methods are called only before the `Commit`/`Rollback` of the same transaction
- **THEN** no `pgx-tx-use-after-close` diagnostic is reported

### Requirement: pgx-tx-pool-bypass rule
The analyzer SHALL report (High) when, inside the interval of an open
transaction (from `Begin` to `Commit`/`Rollback`/end of function),
`Query`/`QueryRow`/`Exec`/`SendBatch`/`CopyFrom` is called on the same pool
object, or a new transaction is started on the same pool — a self-deadlock
risk, pgx #2499. It SHALL NOT flag pool calls before `Begin`, a bypass
through a helper (txbypass domain), or `tx.Begin` on the open transaction
(savepoint pseudo-nesting).

Phase: P2.

#### Scenario: pool.Query inside a transaction
- **WHEN** between `Begin` and `Commit`/`Rollback` of the same function `Query`/`QueryRow`/`Exec` is called on the original pool value
- **THEN** the analyzer reports a `pgx-tx-pool-bypass` diagnostic mentioning pgx #2499

#### Scenario: pool.Begin inside a transaction
- **WHEN** `pool.Begin(ctx)` or `pool.BeginTx(ctx, opts)` is called on the same pool value between `Begin` and `Commit`/`Rollback`
- **THEN** the analyzer reports a `pgx-tx-pool-bypass` diagnostic

#### Scenario: pgx.BeginFunc on the same pool inside a transaction
- **WHEN** `pgx.BeginFunc(ctx, pool, fn)` is called with the same pool value inside the interval of an open transaction
- **THEN** the analyzer reports a `pgx-tx-pool-bypass` diagnostic

#### Scenario: tx.Begin (savepoint) is not flagged
- **WHEN** `tx.Begin(ctx)` is called on the open transaction itself (a pseudo-nested transaction with a savepoint)
- **THEN** no `pgx-tx-pool-bypass` diagnostic is reported

### Requirement: pgx-external-call-in-tx rule
The analyzer SHALL report (Medium) when, inside the interval of an open
transaction, a method of an HTTP client (`net/http`), a Redis client, or a
gRPC client is called (the package list is configurable) — the connection is
held for the entire duration of the external call.

Phase: P2.
Mitigation: the `external-call-packages` marker list; disable via configuration.

#### Scenario: External call inside a transaction
- **WHEN** a method of a `net/http` client, a Redis client, or a gRPC client is called inside the interval of an open transaction
- **THEN** the analyzer reports a `pgx-external-call-in-tx` diagnostic

#### Scenario: Call outside the tx interval is not flagged
- **WHEN** the external client call happens before `Begin` or after `Commit`/`Rollback`
- **THEN** no `pgx-external-call-in-tx` diagnostic is reported

### Requirement: pgx-waitfornotification-hold rule
The analyzer SHALL report (Medium, off-by-default) when
`WaitForNotification` is called on a connection obtained from
`pgxpool.Pool.Acquire()` (or of type `*pgxpool.Conn`): a LISTEN/notify
subscription holds the pooled connection for an unbounded time and starves
the pool. `pgx.Connect` and `Hijack()` origins are exempt.

Phase: P2.
False positives: short-lived waits.
Mitigation: off-by-default; enable explicitly via configuration.

#### Scenario: WaitForNotification on a pooled connection
- **WHEN** `c := pool.Acquire(ctx)` and the code calls `c.WaitForNotification(ctx)` and the rule is enabled
- **THEN** the analyzer reports a `pgx-waitfornotification-hold` diagnostic

#### Scenario: Dedicated connection is not flagged
- **WHEN** the receiver is a `*pgx.Conn` obtained from `pgx.Connect`
- **THEN** no `pgx-waitfornotification-hold` diagnostic is reported

#### Scenario: Hijacked connection is not flagged
- **WHEN** `c.Hijack()` precedes the `WaitForNotification` call
- **THEN** no `pgx-waitfornotification-hold` diagnostic is reported

### Requirement: pgx-begin-func-hint rule
The analyzer SHALL report (Info) when a transaction is managed manually (`Begin` +
`Commit`/`Rollback`) without branching — a candidate for `pgx.BeginFunc`. A linear
`Begin; Commit` without deferred `Rollback` intentionally fires both this rule
(Info) and `pgx-missing-rollback` (High, by design).

Phase: P1.
False positives: deliberate manual transactions.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#BeginFunc

#### Scenario: Manual transaction without branching
- **WHEN** a function contains a linear `Begin` and `Commit` pair with no intermediate branching and no error handling other than return
- **THEN** the analyzer reports a `pgx-begin-func-hint` diagnostic

#### Scenario: Branching manual transaction is not flagged
- **WHEN** the manual transaction contains branching (e.g. `Rollback` in an error branch)
- **THEN** no `pgx-begin-func-hint` diagnostic is reported

### Requirement: pgx-batch-close rule
The analyzer SHALL report (High) when a value of type `pgx.BatchResults` obtained
from `SendBatch` is not closed with `Close()` on any path before the end of its
lifetime. The type is determined via the type-checker, not by variable name.

Phase: P2.

#### Scenario: SendBatch without Close
- **WHEN** a function assigns `br := pool.SendBatch(ctx, batch)` and calls `br.Close()` on no path
- **THEN** the analyzer reports a `pgx-batch-close` diagnostic

#### Scenario: Early return before Close
- **WHEN** there is a path with `return err` between `SendBatch` and `Close`
- **THEN** the analyzer reports a `pgx-batch-close` diagnostic

#### Scenario: Close via defer
- **WHEN** `defer br.Close()` is declared after `SendBatch`
- **THEN** no `pgx-batch-close` diagnostic is reported

#### Scenario: Ownership transfer to a helper
- **WHEN** `BatchResults` is passed to a function of the same package that calls `Close` (per-package analysis)
- **THEN** no diagnostic is reported

### Requirement: pgx-batch-atomicity rule
The analyzer SHALL report (Info, off-by-default) when ≥2 `Queue` calls are made on
one `pgx.Batch` without explicit `BEGIN`/`COMMIT`: the batch executes as an
implicit transaction (pgx #879) and provides no independent commits; requires
parsing the SQL inside `Queue`.

Phase: P3.

#### Scenario: Batch without BEGIN/COMMIT
- **WHEN** one `pgx.Batch` has ≥2 `Queue` calls with SQL without `BEGIN`/`COMMIT` and the rule is enabled
- **THEN** the analyzer reports a `pgx-batch-atomicity` diagnostic

### Requirement: pgx-copyfrom-limits rule
The analyzer SHALL report (Info, off-by-default) when `CopyFrom` into a table is
combined with an upsert intent — handling of `INSERT ... ON CONFLICT` on the same
table in the same package (`CopyFrom` does not support `ON CONFLICT`, pgx #2444).

Phase: P3.

#### Scenario: CopyFrom with upsert intent
- **WHEN** `CopyFrom` into a table is accompanied in the same package by handling of `INSERT ... ON CONFLICT` on the same table and the rule is enabled
- **THEN** the analyzer reports a `pgx-copyfrom-limits` diagnostic

#### Scenario: CopyFrom without upsert intent is not flagged
- **WHEN** `CopyFrom` into a table has no `INSERT ... ON CONFLICT` handling on the same table in the package
- **THEN** no `pgx-copyfrom-limits` diagnostic is reported

### Requirement: pgx-acquire-release rule
The analyzer SHALL report (High) when a connection from `pool.Acquire()` is not
released with `Release()` on any path before the end of its lifetime — a pool
connection leak.

Phase: P2.
False positives: a cross-package release is not visible to per-package analysis.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Acquire

#### Scenario: Acquire without Release
- **WHEN** a function assigns `conn := pool.Acquire(ctx)` and calls `conn.Release()` on no path
- **THEN** the analyzer reports a `pgx-acquire-release` diagnostic

#### Scenario: Release via defer
- **WHEN** `defer conn.Release()` is declared after `Acquire`
- **THEN** no diagnostic is reported

### Requirement: pgx-release-with-open-tx rule
The analyzer SHALL report (High) when `Release()` is called on a pooled
connection (`pgxpool.Pool.Acquire()` or `*pgxpool.Conn`) while a transaction
begun from that connection is not committed or rolled back on that path: the
pool destroys a connection with an open transaction instead of reusing it.
`Hijack()` suppresses the report.

Phase: P2.
False positives: none known.
Mitigation: disable via configuration.

#### Scenario: Release before Commit
- **WHEN** `conn := pool.Acquire(ctx)`, `tx, _ := conn.Begin(ctx)`, and `conn.Release()` is called with no `Commit`/`Rollback` reachable on the path
- **THEN** the analyzer reports a `pgx-release-with-open-tx` diagnostic

#### Scenario: Commit before Release
- **WHEN** `tx.Commit(ctx)` (or `Rollback`) is called before `conn.Release()` on every path
- **THEN** no `pgx-release-with-open-tx` diagnostic is reported

#### Scenario: Unsafe defer declaration order
- **WHEN** `defer tx.Rollback(ctx)` is declared before `defer conn.Release()` and no explicit `Commit`/`Rollback` runs before the function ends — on unwind `Release` runs first
- **THEN** the analyzer reports a `pgx-release-with-open-tx` diagnostic

#### Scenario: Safe defer declaration order
- **WHEN** `defer conn.Release()` is declared before `defer tx.Rollback(ctx)` — on unwind `Rollback` runs first
- **THEN** no `pgx-release-with-open-tx` diagnostic is reported

#### Scenario: Hijack transfers ownership
- **WHEN** `conn.Hijack()` is called before `Release`
- **THEN** no `pgx-release-with-open-tx` diagnostic is reported

#### Scenario: Transaction from another source is not flagged
- **WHEN** the transaction was begun from a different connection or pool value than the released one
- **THEN** no `pgx-release-with-open-tx` diagnostic is reported

### Requirement: pgx-pool-conn-close rule
The analyzer SHALL report (Low) when `Close()` is called on the underlying
`*pgx.Conn` of a pooled connection: the connection is destroyed instead of
being returned to the pool. `Release()` is the correct way to return it, and
after `Hijack()` the caller owns the connection and may close it.

Phase: P2.
False positives: none known.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Conn.Release

#### Scenario: Close on a pooled connection
- **WHEN** `c := pool.Acquire(ctx)` and the code calls `c.Conn().Close()`
- **THEN** the analyzer reports a `pgx-pool-conn-close` diagnostic

#### Scenario: Release is not flagged
- **WHEN** the pooled connection is returned with `c.Release()`
- **THEN** no `pgx-pool-conn-close` diagnostic is reported

#### Scenario: Hijacked connection may be closed
- **WHEN** `pc := c.Hijack()` and later `pc.Close()` is called
- **THEN** no `pgx-pool-conn-close` diagnostic is reported

#### Scenario: Standalone connection is not flagged
- **WHEN** `*pgx.Conn` obtained from `pgx.Connect`/`pgx.ConnectConfig` is closed
- **THEN** no `pgx-pool-conn-close` diagnostic is reported

### Requirement: pgx-queryrow-scan-err rule
The analyzer SHALL report (High) when the err from `QueryRow(...).Scan(...)` is
overwritten (`err = ...`) before its first check — the query error is lost. It
SHALL NOT flag wrappers where err is returned from the function.

Phase: P1 (heuristic) → P2 (wrapper suppression).

#### Scenario: err overwritten before the check
- **WHEN** after `err := row.Scan(&a, &b)` the err value is overwritten before its first check in if/return/errors.Is
- **THEN** the analyzer reports a `pgx-queryrow-scan-err` diagnostic

#### Scenario: err returned from a wrapper
- **WHEN** `Scan` is inside a function that returns error and err is propagated to return
- **THEN** no diagnostic is reported

### Requirement: pgx-rows-err-missing rule
The analyzer SHALL report (High) when a `pgx.Rows` value (from `Conn`/`Pool`/
`Tx` `Query` or `BatchResults.Query()`) is iterated with a manual `Next()`
loop and `Err()` is never called on it afterwards in the same function.
`return rows.Err()` and the pgx collector helpers count as a check.

Phase: P1.
False positives: Err() checked in a helper that receives the rows value.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Err

#### Scenario: Manual loop without rows.Err
- **WHEN** `rows` from `pool.Query(ctx, sql)` is iterated with `for rows.Next() { ... }` and `rows.Err()` is not called after the loop
- **THEN** the analyzer reports a `pgx-rows-err-missing` diagnostic at the loop

#### Scenario: rows.Err is called
- **WHEN** `rows.Err()` is called after the loop (directly, in an `if`, or as `return rows.Err()`)
- **THEN** no `pgx-rows-err-missing` diagnostic is reported

#### Scenario: Collector helpers are not flagged
- **WHEN** the rows are passed to `pgx.CollectRows`, `pgx.CollectOneRow`, `pgx.CollectExactlyOneRow`, `pgx.ForEachRow`, or `pgx.AppendRows`
- **THEN** no `pgx-rows-err-missing` diagnostic is reported

#### Scenario: Rows from BatchResults
- **WHEN** rows returned by `BatchResults.Query()` are iterated with a manual `Next()` loop and `Err()` is not called
- **THEN** the analyzer reports a `pgx-rows-err-missing` diagnostic

### Requirement: pgx-rows-close-missing rule
The analyzer SHALL report (High) when a `pgx.Rows` value is never closed by
its owner, neither via `Close()` nor `defer Close()`. The owner is the
function that obtained the rows or received them as a `pgx.Rows` parameter;
a collector helper counts as closed, and a value whose close duty leaves the
function is not reported.

Phase: P1.
False positives: an exhausting loop.
Mitigation: defer rows.Close(), or disable.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Close

#### Scenario: Rows never closed
- **WHEN** `rows, err := pool.Query(ctx, sql)` succeeds, the loop exits early with `return`, and `rows.Close()` is never called in the function
- **THEN** the analyzer reports a `pgx-rows-close-missing` diagnostic at the `Query` call

#### Scenario: Deferred Close
- **WHEN** `defer rows.Close()` follows the `Query` call
- **THEN** no `pgx-rows-close-missing` diagnostic is reported

#### Scenario: Rows returned to the caller
- **WHEN** a wrapper function returns the `pgx.Rows` value to its caller (directly, inside a composite literal, or via a wrapping call)
- **THEN** no `pgx-rows-close-missing` diagnostic is reported

#### Scenario: Collector helpers are not flagged
- **WHEN** the rows are passed to `pgx.CollectRows`, `pgx.CollectOneRow`, `pgx.CollectExactlyOneRow`, `pgx.ForEachRow`, or `pgx.AppendRows`
- **THEN** no `pgx-rows-close-missing` diagnostic is reported

#### Scenario: Rows from BatchResults
- **WHEN** rows returned by `BatchResults.Query()` are never closed
- **THEN** the analyzer reports a `pgx-rows-close-missing` diagnostic (sqlclosecheck does not cover `BatchResults`, golangci-lint #4618)

#### Scenario: Rows passed to a helper call is not flagged
- **WHEN** the rows are passed as an argument to a non-collector helper call that closes them (`drain(rows)`, where the helper defers `rows.Close()`)
- **THEN** no `pgx-rows-close-missing` diagnostic is reported at the call site

#### Scenario: Rows parameter never closed is flagged
- **WHEN** a function receives a `pgx.Rows` parameter, reads it (`rows.Next`/`rows.Scan`), and never closes it — no `Close`, no collector, no re-escape
- **THEN** the analyzer reports a `pgx-rows-close-missing` diagnostic at the function

### Requirement: pgx-sql-errnorows rule
The analyzer SHALL report (High) when a native pgx call
(`QueryRow`/`CollectRows`/`CollectExactlyOneRow`) is compared against
`sql.ErrNoRows` — the database/sql sentinel never matches a pgx error. This
comparison is the rule's domain; `pgx-error-is-check` SHALL NOT double-report
the same check.

Phase: P1.
False positives: no known false positives.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows

#### Scenario: Comparison with sql.ErrNoRows
- **WHEN** the result of `QueryRow(...).Scan(...)` is checked against `sql.ErrNoRows`
- **THEN** the analyzer reports a `pgx-sql-errnorows` diagnostic

#### Scenario: Comparison with pgx.ErrNoRows is not flagged
- **WHEN** the error of a pgx call is compared with `errors.Is(err, pgx.ErrNoRows)`
- **THEN** no `pgx-sql-errnorows` diagnostic is reported

### Requirement: pgx-exec-returns-rows rule
The analyzer SHALL report (High) when `Exec` receives SQL of type SELECT or
`INSERT/UPDATE/DELETE ... RETURNING` — the rows are silently discarded (pgx #1663).
For non-analyzable SQL no diagnostic SHALL be reported.

Phase: P3.
False positives: side-effect `SELECT`s (`setval(...)`, advisory locks).
Mitigation: non-analyzable SQL is skipped; disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Exec

#### Scenario: Exec for SELECT
- **WHEN** the SQL string resolves to a SELECT and is passed to `Exec`
- **THEN** the analyzer reports a `pgx-exec-returns-rows` diagnostic

#### Scenario: Exec for RETURNING
- **WHEN** SQL of the form `INSERT ... RETURNING id` is passed to `Exec`
- **THEN** the analyzer reports a `pgx-exec-returns-rows` diagnostic

#### Scenario: Non-analyzable SQL is not flagged
- **WHEN** the SQL passed to `Exec` does not resolve to a constant (dynamic concatenation, Squirrel)
- **THEN** no `pgx-exec-returns-rows` diagnostic is reported

### Requirement: pgx-placeholder-count rule
The analyzer SHALL report (High) when the number of placeholders differs from the
number of arguments of the `Query`/`QueryRow`/`Exec` call. At P1 the rule counts
`$n` literals only and silently skips SQL containing `@name` placeholders (no
report, no false positive); at P3 it uses exact parameter-reference counting
including `@name` (`pgx.NamedArgs`). Non-analyzable SQL (dynamic concatenation,
Squirrel) SHALL be silently skipped.

Phase: P1 → P3.

#### Scenario: Placeholder mismatch
- **WHEN** the SQL contains `$1, $2, $3` and `Query` receives 2 arguments
- **THEN** the analyzer reports a `pgx-placeholder-count` diagnostic

#### Scenario: Non-analyzable SQL
- **WHEN** the SQL string does not resolve to a constant (dynamic concatenation, Squirrel)
- **THEN** no diagnostic is reported (silent skip)

#### Scenario: Named placeholders at P1
- **WHEN** the SQL uses `@name` placeholders (`pgx.NamedArgs`) and the P1 phase is active
- **THEN** no diagnostic is reported (the SQL is silently skipped at P1)

### Requirement: pgx-namedargs-mix rule
The analyzer SHALL report (Medium) when the SQL argument of a pgx query
method call (`Conn`/`Pool`/`Tx`), resolvable as a string constant, contains
both positional `$n` and named `@name` placeholders outside string literals,
quoted identifiers, dollar-quoted sections, and comments. Non-constant SQL
is skipped.

Phase: P1.
False positives: none known; non-constant SQL is skipped.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#NamedArgs

#### Scenario: Positional and named placeholders in one query
- **WHEN** `pool.Query(ctx, "select * from t where a = $1 and b = @b", pgx.NamedArgs{"b": 2}, 1)` is called
- **THEN** the analyzer reports a `pgx-namedargs-mix` diagnostic

#### Scenario: Only positional placeholders
- **WHEN** the SQL contains only `$n` placeholders
- **THEN** no `pgx-namedargs-mix` diagnostic is reported

#### Scenario: Only named placeholders
- **WHEN** the SQL contains only `@name` placeholders used with `pgx.NamedArgs`
- **THEN** no `pgx-namedargs-mix` diagnostic is reported

#### Scenario: At-sign inside a string literal
- **WHEN** the SQL contains `'user@example.com'` and a `$1` placeholder
- **THEN** no `pgx-namedargs-mix` diagnostic is reported

#### Scenario: Non-constant SQL
- **WHEN** the SQL argument is not a compile-time string constant
- **THEN** no `pgx-namedargs-mix` diagnostic is reported

### Requirement: pgx-sql-concat rule
The analyzer SHALL report (Medium, off-by-default) when the SQL argument of
a pgx query method call is built with `fmt.Sprintf` or `+` involving a
non-constant operand — a SQL-injection risk. Only base strings containing an
SQL keyword are flagged; constant expressions and `pgx.Identifier.Sanitize()`
results, directly or via a same-function variable, are trusted and skipped.

Phase: P1.
False positives: trusted sanitized fragments.
Mitigation: off-by-default; enable explicitly via configuration.

#### Scenario: Sprintf-built SQL
- **WHEN** `pool.Query(ctx, fmt.Sprintf("SELECT * FROM users WHERE name = '%s'", name))` is called and the rule is enabled
- **THEN** the analyzer reports a `pgx-sql-concat` diagnostic

#### Scenario: Constant SQL is not flagged
- **WHEN** the SQL argument is a compile-time constant string
- **THEN** no `pgx-sql-concat` diagnostic is reported

#### Scenario: Format string without SQL keywords
- **WHEN** the base format string of the dynamic SQL contains no SQL keyword
- **THEN** no `pgx-sql-concat` diagnostic is reported

#### Scenario: Sanitized identifier is trusted
- **WHEN** the dynamic part of the SQL is a `pgx.Identifier{...}.Sanitize()` result
- **THEN** no `pgx-sql-concat` diagnostic is reported

#### Scenario: Sanitized variable is trusted
- **WHEN** the dynamic part is a variable assigned from a `pgx.Identifier{...}.Sanitize()` result in the same function (`table = pgx.Identifier{table}.Sanitize()`)
- **THEN** no `pgx-sql-concat` diagnostic is reported

### Requirement: pgx-select-scan-count rule
The analyzer SHALL report (High) when the number of SELECT columns differs from
the number of `Scan()` arguments. For `SELECT *` the rule is active only at phase
P4 (with the schema from migrations).

Phase: P3 → P4 (`SELECT *`).
False positives: no known false positives.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Scan

#### Scenario: More columns than Scan arguments
- **WHEN** the SQL contains `SELECT a, b, c` and `Scan` receives 2 arguments
- **THEN** the analyzer reports a `pgx-select-scan-count` diagnostic

#### Scenario: Counts match
- **WHEN** the SQL contains `SELECT a, b` and `Scan` receives 2 arguments
- **THEN** no diagnostic is reported

### Requirement: pgx-rowto-missing rule
The analyzer SHALL report (Info, off-by-default) when the result of `rows.Next()`
is processed by a manual `rows.Scan` instead of `pgx.CollectRows` with a `RowTo*`
collector.

Phase: P1.

#### Scenario: Manual loop instead of CollectRows
- **WHEN** the code contains `for rows.Next() { rows.Scan(...) }` and the rule is enabled
- **THEN** the analyzer reports a `pgx-rowto-missing` diagnostic

### Requirement: pgx-pool-config rule
The analyzer SHALL report (Low, off-by-default) when the pool configuration
is created without an explicit `MaxConns` or without
`MaxConnLifetimeJitter` (the default `MaxConns = max(4, runtime.NumCPU())`
does not fit services; jitter prevents a thundering herd).

Phase: P1.
False positives: indirect pool configuration (corpus-measured).
Mitigation: off-by-default; enable explicitly via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Config.MaxConns

#### Scenario: Pool without explicit MaxConns
- **WHEN** the pool configuration is created without setting `MaxConns` and the rule is enabled
- **THEN** the analyzer reports a `pgx-pool-config` diagnostic

#### Scenario: Pool without MaxConnLifetimeJitter
- **WHEN** the pool configuration sets `MaxConns` but not `MaxConnLifetimeJitter` and the rule is enabled
- **THEN** the analyzer reports a `pgx-pool-config` diagnostic

#### Scenario: Fully configured pool is not flagged
- **WHEN** the pool configuration sets both `MaxConns` and `MaxConnLifetimeJitter`
- **THEN** no `pgx-pool-config` diagnostic is reported

### Requirement: pgx-conn-in-service rule
The analyzer SHALL report (Medium) when a `*pgx.Conn` type is declared (struct
field, function parameter, return value) in a package outside the allowlist; the
default allowlist is `cmd/...` and migration packages, configurable. `pgx.Conn`
is intended for CLI tools and migrations.

Phase: P1.

#### Scenario: pgx.Conn outside the allowlist
- **WHEN** a struct field of type `*pgx.Conn` is declared in a package outside the allowlist
- **THEN** the analyzer reports a `pgx-conn-in-service` diagnostic

#### Scenario: pgx.Conn in the allowlist
- **WHEN** `*pgx.Conn` is declared in a package from the allowlist (cmd/, migrations/)
- **THEN** no diagnostic is reported

### Requirement: pgx-tracer-missing rule
The analyzer SHALL report (Info, off-by-default) when a connection or pool is
created in a package and `ConnConfig.Tracer` is not set anywhere in the package.
The false-positive case "configuration lives in another package" is a known
limitation of this off-by-default rule.

Phase: P1.

#### Scenario: Tracer not set
- **WHEN** a pool is created without `ConnConfig.Tracer` being set anywhere in the package and the rule is enabled
- **THEN** the analyzer reports a `pgx-tracer-missing` diagnostic

### Requirement: pgx-pool-stat-metrics rule
The analyzer SHALL report (Info, off-by-default) when a `pgxpool.Pool` is created
in a package but no expression of the package accesses `Stat()`.

Phase: P1.

#### Scenario: Pool without exported metrics
- **WHEN** a `pgxpool.Pool` is created in a package, no expression of the package accesses `.Stat()`, and the rule is enabled
- **THEN** the analyzer reports a `pgx-pool-stat-metrics` diagnostic

### Requirement: pgx-pool-close-missing rule
The analyzer SHALL report (Low, off-by-default) when a `pgxpool.Pool` is
created in a package and no expression of the package calls `Close()` on it:
tests and workers leak connections. Closing in another package is a known
limitation of the per-package analysis.

Phase: P1.
False positives: none beyond the cross-package limitation.
Mitigation: off-by-default; enable explicitly via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Close

#### Scenario: Pool never closed
- **WHEN** a `pgxpool.Pool` is created in a package, no expression of the package calls `Close()` on it, and the rule is enabled
- **THEN** the analyzer reports a `pgx-pool-close-missing` diagnostic

#### Scenario: Pool closed is not flagged
- **WHEN** `pool.Close()` (directly or via `defer`) exists in the package
- **THEN** no `pgx-pool-close-missing` diagnostic is reported

### Requirement: pgx-error-is-check rule
The analyzer SHALL report (Medium) when pgx sentinels are compared with `==`
instead of `errors.Is` or `*pgconn.PgError` is extracted by a type assertion
instead of `errors.As`. An `err == sql.ErrNoRows` comparison is the
`pgx-sql-errnorows` domain; the rules SHALL NOT double-report the same check.

Phase: P1.
False positives: no known false positives.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows

#### Scenario: == instead of errors.Is
- **WHEN** the code contains `err == pgx.ErrNoRows`
- **THEN** the analyzer reports a `pgx-error-is-check` diagnostic

#### Scenario: PgError via type assertion
- **WHEN** `*pgconn.PgError` is extracted by a type assertion instead of `errors.As`
- **THEN** the analyzer reports a `pgx-error-is-check` diagnostic

#### Scenario: errors.Is and errors.As are not flagged
- **WHEN** pgx sentinels are compared via `errors.Is` and `*pgconn.PgError` is extracted via `errors.As`
- **THEN** no `pgx-error-is-check` diagnostic is reported

### Requirement: pgx-pgerror-code rule
The analyzer SHALL report (Info, off-by-default) when handling of `40P01`
(deadlock) or `40001` (serialization) lacks a retry, or when the retry loop
omits the `errors.As` match to `*pgconn.PgError` and the code check before
the next attempt. A compliant `errors.As` + code-check retry SHALL NOT be
flagged; `pgconn.SafeToRetry` covers network-level errors only and is
unrelated to `*pgconn.PgError`.

Phase: P2.
Mitigation: enable explicitly via configuration.

#### Scenario: Deadlock without retry
- **WHEN** the code handles SQLSTATE 40P01 without retry logic and the rule is enabled
- **THEN** the analyzer reports a `pgx-pgerror-code` diagnostic

#### Scenario: Compliant PgError retry is not flagged
- **WHEN** the retry loop matches the error via `errors.As` to `*pgconn.PgError` and checks the code before the next attempt
- **THEN** no `pgx-pgerror-code` diagnostic is reported

#### Scenario: Same-package retry suppresses
- **WHEN** a transaction retry exists in the same package
- **THEN** no `pgx-pgerror-code` diagnostic is reported (a cross-package retry is a known limitation)

### Requirement: pgx-stdlib-import rule
The analyzer SHALL report (High) when a package calls `sql.Open("pgx"/"pgx/v5",
dsn)` without a blank import of `github.com/jackc/pgx/v5/stdlib` — a runtime
"unknown driver" error. The message suggests checking the stdlib import (the driver
may be registered in another package).

Phase: P1.
Mitigation: add the blank import or register `stdlib` centrally; otherwise
disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib

#### Scenario: sql.Open without stdlib
- **WHEN** a package calls `sql.Open("pgx", dsn)` and contains no blank import of `github.com/jackc/pgx/v5/stdlib`
- **THEN** the analyzer reports a `pgx-stdlib-import` diagnostic

#### Scenario: Blank stdlib import is not flagged
- **WHEN** the package contains a blank import of `github.com/jackc/pgx/v5/stdlib`
- **THEN** no `pgx-stdlib-import` diagnostic is reported

#### Scenario: sql.Open only in a test file is not flagged
- **WHEN** `sql.Open("pgx", dsn)` appears only in a `_test.go` file and the skip-tests configuration is on
- **THEN** no `pgx-stdlib-import` diagnostic is reported

### Requirement: pgx-v4-import rule
The analyzer SHALL report (Medium) when a single package imports both
`github.com/jackc/pgx/v4` and `github.com/jackc/pgx/v5` (per-package analysis;
mixing across packages of a module is not detected).

Phase: P1.
Mitigation: the cross-packages limitation is accepted (per-package analysis);
catch module-wide mixing in CI, or disable the rule via configuration
(golangci-lint settings or the standalone `-pgx-v4-import=false` flag).
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5

#### Scenario: v4 and v5 mixed in a package
- **WHEN** a package imports both `pgx/v4` and `pgx/v5`
- **THEN** the analyzer reports a `pgx-v4-import` diagnostic

#### Scenario: Single major version is not flagged
- **WHEN** a package imports only `pgx/v5` (or only `pgx/v4`)
- **THEN** no `pgx-v4-import` diagnostic is reported

### Requirement: pgx-exec-in-loop rule
The analyzer SHALL report (Medium) when `Exec`/`Query`/`QueryRow` is called
inside a `for` loop on a receiver that is invariant across loop iterations
and refers to a concrete pgx type — a `pgxpool.Pool`, `*pgx.Conn`,
`*pgxpool.Conn`, or `pgx.Tx` — without `Batch`/`CopyFrom` in the same block.
Calls whose receiver depends on the loop iteration (manual cross-shard
fan-out over several pools) SHALL NOT be reported. Retry loops with backoff
are exempt.

Phase: P1.

#### Scenario: Exec in a loop
- **WHEN** `Exec` is called inside `for ... range items` on a loop-invariant receiver (`pool.Exec`) without `Batch`/`CopyFrom` in the same block
- **THEN** the analyzer reports a `pgx-exec-in-loop` diagnostic

#### Scenario: QueryRow on a transaction in a loop
- **WHEN** `tx.QueryRow(ctx, sql, v).Scan(&x)` is called inside a loop
- **THEN** the analyzer reports a `pgx-exec-in-loop` diagnostic

#### Scenario: Retry loop is not flagged
- **WHEN** `Exec` is inside a retry loop containing `time.Sleep` or a backoff call between attempts
- **THEN** no diagnostic is reported

#### Scenario: Loop-varying receiver is not flagged
- **WHEN** the receiver of the call depends on the loop variables — directly (`shard.Query` ranging over `shards`, `r.shards[k].Query` ranging over `m`), through an assignment inside the loop body (`shard := r.shards[i]; shard.Query`), or through a container assigned inside the loop (`pools[k] = ...`)
- **THEN** no diagnostic is reported

#### Scenario: Loop-invariant alias is still reported
- **WHEN** a local assigned inside the loop body from an expression independent of the loop variables is used as the receiver (`shard := r.shards[shardID]` where `shardID` is declared before the loop)
- **THEN** the analyzer reports a `pgx-exec-in-loop` diagnostic

### Requirement: pgx-sendbatch-in-loop rule
The analyzer SHALL report (Info, off-by-default) when `SendBatch` is called
inside a `for` loop body: each iteration performs its own round trip and the
batch amortization is lost; all queries SHOULD be queued into one
`pgx.Batch` before a single `SendBatch`.

Phase: P1.
False positives: batches of unbounded size or deliberate chunking.
Mitigation: off-by-default; enable explicitly via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.SendBatch

#### Scenario: SendBatch in a loop
- **WHEN** a `for` loop body contains a `SendBatch` call on a pool, connection, or transaction and the rule is enabled
- **THEN** the analyzer reports a `pgx-sendbatch-in-loop` diagnostic

#### Scenario: One batch outside the loop is not flagged
- **WHEN** queries are queued inside the loop and `SendBatch` is called once after it
- **THEN** no `pgx-sendbatch-in-loop` diagnostic is reported

### Requirement: pgx-conn-concurrency rule
The analyzer SHALL report (Info, off-by-default) when a `*pgx.Conn`,
`*pgxpool.Conn`, or `pgx.Tx` value escapes into a goroutine the parent may
still use — via a `go` statement, `errgroup.Group.Go`, or a channel send —
and SHALL NOT report sequential handoffs or uses after recognized
synchronization.

Phase: P2.
False positives: deferred-only captures; unrecognized synchronization.
Mitigation: disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#Conn

#### Scenario: Conn captured by a goroutine
- **WHEN** the rule is enabled and a function that uses `conn` (a `*pgx.Conn`) starts `go func() { conn.Exec(ctx, ...) }()` and uses `conn` again after the `go` statement
- **THEN** the analyzer reports a `pgx-conn-concurrency` diagnostic at the `go` statement

#### Scenario: Method call started as a goroutine
- **WHEN** the rule is enabled and `go conn.Ping(ctx)` is called while the parent keeps using `conn`
- **THEN** the analyzer reports a `pgx-conn-concurrency` diagnostic

#### Scenario: Sequential handoff is not flagged
- **WHEN** the rule is enabled and the parent hands `conn` to a goroutine (`go worker(conn)` or a channel send) and does not use `conn` after the `go` statement
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

#### Scenario: Two goroutines sharing one value are flagged
- **WHEN** the rule is enabled and two `go` statements receive the same `conn` value and the parent does not use `conn` afterwards
- **THEN** the analyzer reports a `pgx-conn-concurrency` diagnostic at the first `go` statement

#### Scenario: A slot declared inside the loop is not flagged
- **WHEN** the rule is enabled and a connection variable is declared inside the loop body and handed to a goroutine (`for ... { c := acquire(); go func() { c.Exec(ctx) }() }`)
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

#### Scenario: Deferred closure is not flagged
- **WHEN** `conn` is captured only by a `defer func() { ... }()` closure
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

#### Scenario: Errgroup Go escape is reported
- **WHEN** the rule is enabled and `g.Go(func() { conn.Exec(ctx, ...) })` is called on an `errgroup.Group` while the parent uses `conn` after the call
- **THEN** the analyzer reports a `pgx-conn-concurrency` diagnostic at the `g.Go` call

#### Scenario: Channel send escape is reported
- **WHEN** the rule is enabled and the parent sends `conn` on a channel while a use of `conn` is reachable after the send in the parent
- **THEN** the analyzer reports a `pgx-conn-concurrency` diagnostic at the send

#### Scenario: WaitGroup-synchronized usage is not flagged
- **WHEN** the rule is enabled and the parent-side use follows `wg.Wait()` where the spawned goroutine body calls `wg.Done()` on the same `WaitGroup`
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

#### Scenario: Done-channel-synchronized usage is not flagged
- **WHEN** the rule is enabled and the parent-side use follows an unconditional receive of a channel that the goroutine closes (or sends on) after its last use of the value
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

#### Scenario: The rule is disabled by default
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

#### Scenario: Explicit enablement
- **WHEN** the user enables `pgx-conn-concurrency` in the configuration and the P2 phase is active
- **THEN** the rule starts reporting diagnostics

### Requirement: pgx-context-api rule (removed)
The `pgx-context-api` rule is REMOVED from the catalog: verification against the pgx v5
sources (`docs/pgx-v5-signatures.md`, OQ1) found no public method performing I/O without
a context parameter while a context variant exists. pgxlint SHALL NOT implement it.

#### Scenario: No non-context targets exist
- **WHEN** the pgx v5 API is checked for I/O methods without a context argument
- **THEN** no such method with an existing context variant is found and no `pgx-context-api` diagnostic can be reported

### Requirement: pgx-numeric-cast-index rule
At phase P4 the analyzer SHALL report `pgx-numeric-cast-index` (Medium): an
explicit column cast in WHERE/JOIN that defeats an existing index on the column;
suppressed when migrations create an expression index on that cast. Without an
available schema the rule is silently skipped.

Phase: P4.

#### Scenario: Column cast defeats the index
- **WHEN** the schema from migrations knows an index on a column and the SQL contains `col::text` in WHERE
- **THEN** the analyzer reports a `pgx-numeric-cast-index` diagnostic

#### Scenario: Schema unavailable
- **WHEN** migrations are missing or fail to parse
- **THEN** no `pgx-numeric-cast-index` diagnostic is reported; other rules are unaffected

### Requirement: Rule metadata
Every rule SHALL have a stable ID of the form `pgx-<name>`, exactly one severity
(High/Medium/Low/Info; variants with different criticality are separate rules), a
phase (P1-P4), a source reference, and a documentation URL. Rules of a phase whose
infrastructure is not active SHALL NOT report diagnostics. The enabled set is
configurable; a rule joins the default set only after an FP-rate measurement on
the corpus.

#### Scenario: A later-phase rule does not fire
- **WHEN** the P3/P4 phase activation flags are off (no SQL parser and schema)
- **THEN** the `pgx-exec-returns-rows` rule (P3) reports no diagnostic

#### Scenario: Disabling a rule
- **WHEN** the `pgx-begin-func-hint` rule is disabled in the configuration
- **THEN** no diagnostic of that rule is reported anywhere

### Requirement: Rule examples documentation
Every rule in the registry SHALL carry a complete example record consisting of
four non-empty parts: a vulnerable code snippet, the diagnostic text the rule
reports on that snippet, a fixed code snippet, and false-positive notes. The
generated rule documentation SHALL render, for every rule, one example section
containing all four parts, and SHALL fail validation or the docs test when the
examples are missing or the rendered file is out of date with the registry.

#### Scenario: A rule without an example fails validation
- **WHEN** the rule catalog is validated and a rule has an empty or incomplete example record
- **THEN** the validation fails naming that rule

#### Scenario: Example sections are rendered
- **WHEN** the rule documentation is generated from the registry
- **THEN** every rule has an example section with the vulnerable snippet, the diagnostic text, the fixed snippet, and the false-positive notes

#### Scenario: Docs stay in sync with the registry
- **WHEN** the rule catalog changes and the generated documentation file is not regenerated
- **THEN** the documentation test fails and names the regeneration command

### Requirement: Off-by-default policy
Rules with high false-positive risk or speculative heuristics
(`pgx-rowto-missing`, `pgx-pool-stat-metrics`, `pgx-tracer-missing`,
`pgx-batch-atomicity`, `pgx-copyfrom-limits`, `pgx-conn-concurrency`),
corpus-revoked rules (`pgx-pool-config`, `pgx-pgerror-code`), and the
heuristic rules `pgx-sql-concat`, `pgx-pool-close-missing`,
`pgx-sendbatch-in-loop`, `pgx-waitfornotification-hold` SHALL be disabled by
default and enabled explicitly via the configuration.

#### Scenario: A speculative rule is disabled
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-batch-atomicity` diagnostic is reported

#### Scenario: A corpus-revoked rule is disabled
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-pool-config` and no `pgx-pgerror-code` diagnostic is reported

#### Scenario: A heuristic rule of this change is disabled
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-sql-concat`, `pgx-pool-close-missing`,
  `pgx-sendbatch-in-loop`, or `pgx-waitfornotification-hold` diagnostic is
  reported

#### Scenario: Explicit enablement
- **WHEN** the user enables `pgx-rowto-missing` in the configuration
- **THEN** the rule starts reporting diagnostics

#### Scenario: The concurrency rule is disabled
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

### Requirement: Boundaries of responsibility
The analyzer SHALL NOT duplicate existing linters: it SHALL NOT report
`QueryRow(...).Scan(...)` used as a statement without assignment (errcheck
domain) or a transaction bypass through an external handle (txbypass domain).
Unchecked `rows.Err()` and unclosed `pgx.Rows` are pgxlint's domain:
rowserrcheck handles only `database/sql` rows and sqlclosecheck does not
cover `BatchResults.Query()` rows (golangci-lint #4618).

#### Scenario: Statement-Scan is not duplicated
- **WHEN** `pool.QueryRow(ctx, sql).Scan(&a)` is used as a statement without assignment
- **THEN** pgxlint reports no `pgx-queryrow-scan-err` (errcheck covers this)

#### Scenario: txbypass pattern is not duplicated
- **WHEN** a pool is passed to a helper function that opens a transaction
- **THEN** pgxlint reports no `pgx-tx-pool-bypass` (txbypass covers this)

#### Scenario: Unclosed Rows
- **WHEN** `rows` from `Query` is not closed but there are no other violations
- **THEN** the analyzer reports a `pgx-rows-close-missing` diagnostic (pgxlint covers this; sqlclosecheck does not cover `BatchResults`)

#### Scenario: Unchecked rows.Err is not duplicated
- **WHEN** `rows.Err()` is never called after iterating `rows`
- **THEN** the analyzer reports a `pgx-rows-err-missing` diagnostic (pgxlint covers this; rowserrcheck handles only `database/sql` rows)

#### Scenario: sqlclosecheck duplication is documented
- **WHEN** a project runs pgxlint with `pgx-rows-close-missing` enabled together with sqlclosecheck
- **THEN** the documentation recommends disabling sqlclosecheck for pgx code to avoid duplicate reports
