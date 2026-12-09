# Spec Delta: lint-rules

## Purpose

Adds the off-by-default rule `pgx-conn-concurrency`: a pgx `Conn`/`Tx` value escaping
into a goroutine while the parent goroutine still uses it. Registers the rule in the
off-by-default policy.

## ADDED Requirements

### Requirement: pgx-conn-concurrency rule
The analyzer SHALL report (Info, off-by-default) when a `*pgx.Conn`,
`*pgxpool.Conn`, or `pgx.Tx` value reaches a goroutine via a `go` statement
while the parent or another spawn may still use the value afterwards, and
SHALL NOT report unconditional handoffs or deferred-only captures.

Phase: P2.
False positives: unrecognized sequential handoffs; errgroup is out of scope.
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

#### Scenario: The rule is disabled by default
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-conn-concurrency` diagnostic is reported

#### Scenario: Explicit enablement
- **WHEN** the user enables `pgx-conn-concurrency` in the configuration and the P2 phase is active
- **THEN** the rule starts reporting diagnostics

## MODIFIED Requirements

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
