# Spec Delta: lint-rules

## Purpose

Recalibrates the rule catalog against the measured corpus profile: moves
`pgx-pool-config` and `pgx-pgerror-code` off the default set, adjusts
severities (`pgx-external-call-in-tx` → Medium, `pgx-pgerror-code` → Info),
and merges `pgx-rollback-no-defer` into `pgx-missing-rollback` — one ID for
the single defect "a transaction that may never be rolled back".

## ADDED Requirements

### Requirement: pgx-missing-rollback rule (merged)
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

## MODIFIED Requirements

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

### Requirement: Off-by-default policy
Rules with high false-positive risk or speculative heuristics
(`pgx-rowto-missing`, `pgx-pool-stat-metrics`, `pgx-tracer-missing`,
`pgx-batch-atomicity`, `pgx-copyfrom-limits`) and rules whose default-set
membership was revoked after the corpus measurement (`pgx-pool-config`,
`pgx-pgerror-code`) SHALL be disabled by default and enabled explicitly via
the configuration.

#### Scenario: A speculative rule is disabled
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-batch-atomicity` diagnostic is reported

#### Scenario: A corpus-revoked rule is disabled
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-pool-config` and no `pgx-pgerror-code` diagnostic is reported

#### Scenario: Explicit enablement
- **WHEN** the user enables `pgx-rowto-missing` in the configuration
- **THEN** the rule starts reporting diagnostics

## REMOVED Requirements

### Requirement: pgx-missing-rollback rule

**Reason**: superseded by the ADDED `pgx-missing-rollback rule (merged)`
requirement — the merge inverts the scenario "Rollback in a branch without
defer is not flagged" (the case is now reported at High), and a MODIFIED
block cannot drop or invert existing scenarios by name.

### Requirement: pgx-rollback-no-defer rule

**Reason**: merged into `pgx-missing-rollback` — the two rules guarded one
defect (a transaction that may never be rolled back; the connection leaks on
panic) and were split only by the single-severity policy.
