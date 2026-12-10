# Spec Delta: lint-rules

## Purpose

Adds the off-by-default rule `pgx-conn-concurrency`: a pgx `Conn`/`Tx` value escaping
into a goroutine while the parent goroutine still uses it. Registers the rule in the
off-by-default policy.

## ADDED Requirements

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
