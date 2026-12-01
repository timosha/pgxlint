# Proposal: pgxlint rule catalog

## Why

pgxlint is in the research phase: the prior-art survey showed that no mature
dedicated linter for jackc/pgx exists — the niche is empty. The pgx/v5 best-practices
guide (connection tuning, API usage, transactions, error handling, batch operations)
provides material for 19 of the 28 catalog rules (the other 9 overlap with the
earlier planned target groups). Today this knowledge exists only as research notes
and a guide; it must be captured as a formal rule catalog before implementation
starts.

## What Changes

- A catalog of 28 lint rules is fixed: ID (`pgx-<name>`), what it detects, source
  (guide section / pgx issue), severity (exactly one per rule), false-positive risks,
  detection level, and rollout phase. The `pgx-queryexecmode` rule is split into the
  separate `pgbouncer-compat` capability and deferred.
- Rules are distributed across 4 phases as infrastructure grows: P1 (pure go/analysis
  AST) → P2 (SSA) → P3 (SQL-AST) → P4 (schema from migrations).
- Responsibility boundaries with existing linters (`sqlclosecheck`, `rowserrcheck`,
  `errcheck`, `txbypass`) are defined — pgxlint does not duplicate them.
- Speculative rules with high false-positive risk are marked off-by-default.
- Analyzer core requirements are defined: `golang.org/x/tools/go/analysis` + SSA,
  golangci-lint v2 module plugin packaging, constant SQL string resolution via
  wrapper-function introspection, and the non-analyzable policy.
- Concrete detection strategies are described for the most non-trivial rules
  (in design.md).
- Implementation is split: the first implementation change covers phases P1+P2;
  P3 (SQL-AST) and P4 (schema from migrations) are follow-up changes (blocked by
  OQ2/OQ5; P4 overlaps with the sqlsift domain).

## Capabilities

### New Capabilities

- `lint-rules`: the pgxlint rule catalog — behavior of each rule, severity, phasing,
  off-by-default policy, boundaries with existing linters.
- `analyzer-core`: the analyzer core — go/analysis + SSA infrastructure,
  golangci-lint v2 module plugin, SQL string resolution, non-analyzable policy.
- `pgbouncer-compat`: the `pgx-queryexecmode` rule (incompatibility of
  `QueryExecModeCacheStatement` with PgBouncer `mode=transaction`); implementation is
  deferred — outside the P1-P4 phase catalog.

### Modified Capabilities

(none — the project is in the research phase, no main spec exists yet)

## Impact

- New code: the pgxlint Go module (analyzers + `analysistest` tests), not created
  yet — this is the project's first spec.
- Future dependencies: `golang.org/x/tools/go/analysis`, `go/ssa`, `pg_query_go` or
  `pgplex/pgparser`, the golangci-lint v2 plugin API.
- External contracts: pgx v5 API (`pgxpool.Pool`, `pgx.Tx`, `pgx.Batch`,
  `pgx.BatchResults`, `pgx.CollectRows`, `pgx.NamedArgs`, `QueryExecMode`,
  `pgconn.PgError`), golangci-lint v2 module plugin (`.custom-gcl.yml`).
- Existing documents: README.md and RESEARCH.md were removed: their Russian text
  violated the English-only policy, and their content is superseded by proposal.md,
  design.md, and the specs.
