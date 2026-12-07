# Proposal: pgx-conn-concurrency rule

## Why

`pgx.Conn` is documented as not safe for concurrent usage (pgx v5 `conn.go:66-67`:
"Conn is a PostgreSQL connection handle. It is not safe for concurrent usage. Use a
connection pool to manage access to multiple database connections from multiple
goroutines."), and `pgx.Tx` is unsafe by construction because every `dbTx` method
delegates to the underlying `*Conn` (`Tx.Conn() *Conn`, `tx.go:187-188`). Sharing a
`Conn` or `Tx` value across goroutines is a data race that no existing linter detects:
`loopclosure` covers only loop variables captured by `go`/`defer` func literals
(x/tools `go/analysis/passes/loopclosure`), and the pgx-specific detection niche is
empty.

The detection is heuristic — a value escaping to a goroutine is not always a bug
(sequential handoff patterns are common) — so the rule ships off-by-default (Info) per
the catalog policy for speculative rules, and only after an explicit research phase.
The maintainer asked for a separate change to investigate feasibility (the parent-use
refinement via `ssa.Value.Referrers()`, a corpus false-positive measurement) before any
implementation.

## What Changes

- New off-by-default P2 rule `pgx-conn-concurrency` (severity Info): report when a
  `*pgx.Conn`, `*pgxpool.Conn`, or `pgx.Tx` value escapes into a goroutine started with
  a `go` statement while the parent goroutine still uses the value.
- The `Off-by-default policy` requirement of the `lint-rules` capability is extended
  with `pgx-conn-concurrency`.
- At implementation time, the AGENTS.md off-by-default list is updated with
  `pgx-conn-concurrency`.

Out of scope: errgroup-style goroutines (`g.Go` is a call, not a `go` statement),
cross-package dataflow, `pgconn.PgConn`, and `pgxpool.Pool` (safe for concurrent use).

## Capabilities

### New Capabilities

(none — the rule joins the existing `lint-rules` capability)

### Modified Capabilities

- `lint-rules`: ADDED the `pgx-conn-concurrency rule` requirement; MODIFIED the
  `Off-by-default policy` requirement (the off-by-default list is extended).

## Impact

- Affected specs: `lint-rules` (delta in `specs/lint-rules/spec.md`).
- Affected code (implementation phase, after the research gate passes): new
  `internal/rules/connconcurrency` package; block-order helpers hoisted from
  `internal/rules/txpoolbypass` into `internal/rules/rulesutil`; blank import in
  `internal/rules/rules.go`; regenerated `docs/rules.md`; AGENTS.md off-by-default
  list.
- No runtime dependency on pgx is introduced (design decision D9 of the rule catalog).
