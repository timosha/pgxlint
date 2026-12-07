# Spec Delta: lint-rules

## Purpose

Extends the pgxlint rule catalog with three rules — rows lifecycle
(`pgx-rows-err-missing`, `pgx-rows-close-missing`) and NamedArgs placeholders
(`pgx-namedargs-mix`) — and extends `pgx-tx-pool-bypass` with nested `Begin`;
supersedes rowserrcheck/sqlclosecheck in the pgx domain.

## ADDED Requirements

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
its owner. The owner is the function that obtained the rows or received
them as a `pgx.Rows` parameter. Collector helpers count as closed; when
the close duty leaves the function (return, store, channel, call
argument), the value is not reported.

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

## MODIFIED Requirements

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
