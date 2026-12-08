# Spec Delta: lint-rules

## Purpose

Adds pool/transaction lifecycle and SQL hygiene rules: `pgx-release-with-open-tx`,
`pgx-pool-conn-close`, `pgx-sql-concat`, `pgx-pool-close-missing`,
`pgx-sendbatch-in-loop`, `pgx-waitfornotification-hold`; extends
`pgx-exec-in-loop` with `pgx.Tx` receivers.

## ADDED Requirements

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

## MODIFIED Requirements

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

### Requirement: Off-by-default policy
Rules with high false-positive risk or speculative heuristics
(`pgx-rowto-missing`, `pgx-pool-stat-metrics`, `pgx-tracer-missing`,
`pgx-batch-atomicity`, `pgx-copyfrom-limits`), rules whose default-set
membership was revoked after the corpus measurement (`pgx-pool-config`,
`pgx-pgerror-code`), and the heuristic rules `pgx-sql-concat`,
`pgx-pool-close-missing`, `pgx-sendbatch-in-loop`, and
`pgx-waitfornotification-hold` SHALL be disabled by default and enabled
explicitly via the configuration.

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
