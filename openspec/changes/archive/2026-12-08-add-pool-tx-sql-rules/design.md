# Design: add-pool-tx-sql-rules

## Context

The catalog covers transaction rollback (`pgx-missing-rollback`), pool
acquire/release presence (`pgx-acquire-release`), batch-results closing
(`pgx-batch-close`), and transaction misuse (`pgx-tx-use-after-close`,
`pgx-tx-pool-bypass`), but nothing guards the *ordering* of `Release` against
the transaction opened from the same pooled connection, nothing guards pool
close hygiene, nothing flags dynamically built SQL at the pgx call sites, and
`pgx-exec-in-loop` skips `pgx.Tx` receivers. All facts below are verified
against the local pgx checkout (`/Users/davagin/dev/pgx`):

- `pgxpool.Conn.Release()` destroys the pooled resource when
  `conn.PgConn().TxStatus() != 'I'` (pgxpool/conn.go:32-33) — an open
  transaction at release time silently kills the connection and the
  transaction is rolled back by the server.
- All `pgx.Tx` methods return `ErrTxClosed` after `Commit`/`Rollback`
  (tx.go:193) — the contract already used by `pgx-tx-use-after-close`.
- `BatchResults.Close` must be called before the underlying connection is
  usable again (batch.go:125-127) — already covered by `pgx-batch-close`.

Existing infrastructure to reuse: `ssainfra` (SSA pass), `rulesutil`
(`CollectMethodAssignments`, `UnclosedResources`, `IsPgxPool`, `IsPgxConn`,
`IsPgxPoolConn`, `IsPgxTxInterface`, `ReceiverDependsOnLoop`,
`StripSQL`), the acquire-site linking used by `pgx-acquire-release`/
`pgx-batch-close`, and the automatic per-rule boolean flag registration
(`internal/analysis/analyzers.go:51`; valueless flags need no
`valueFlagNames` entry). Design decision D9 (no pgx imports) applies to every
new rule.

## Goals / Non-Goals

**Goals:**
- Six rules + one rule extension, each with analysistest fixtures covering
  every spec scenario.
- Default-on only where detection is type- or origin-exact.
- Reuse existing shared helpers; no new shared infrastructure unless a rule
  genuinely needs it.

**Non-Goals:**
- Cross-package dataflow (per-package analysis limitation is documented, as
  in `pgx-acquire-release`).
- SQL parsing (P3): `pgx-sql-concat` is a lexical/AST heuristic, not an SQL
  parser.
- Interprocedural ownership tracking beyond the same-package helper search
  already used by `pgx-batch-close`.
- Deduplication with gosec G201/G202: pgxlint stays standalone; users who run
  gosec may disable `pgx-sql-concat`.

## Decisions

- **D1 — default set.** `pgx-release-with-open-tx` and `pgx-pool-conn-close`
  ship default-on: their detection is origin-exact (SSA link from
  `pool.Acquire()` to the released/closed value in the same function), which
  is the precedent set by `pgx-batch-close`/`pgx-rows-close-missing`. The
  other four ship off-by-default and enter the `Off-by-default policy`
  requirement. A corpus FP measurement task is mandatory before the release
  that promotes anything. Alternative considered: everything off-by-default
  until measured — rejected as over-cautious for type-exact checks.
- **D2 — `pgx-release-with-open-tx` semantics.** Scope: per function. Link
  each `conn` value whose origin is `pool.Acquire` (or type `*pgxpool.Conn`)
  to transactions begun from it (`Begin`/`BeginTx` on that value). Report a
  `Release` call site (direct or deferred) if on that path no
  `Commit`/`Rollback` of the linked tx executes before the release. Defer
  ordering is LIFO: `Release` deferred *after* `Rollback` was deferred means
  `Release` runs first → report; `Release` deferred before it → no report
  (the canonical safe pattern). `Hijack()` on the connection before the
  release point suppresses. A transaction begun from a different value is not
  linked. `pgx-missing-rollback` may fire on the same code; the rules guard
  different defects (rollback presence vs. release ordering) and are not
  deduplicated — documented in both rules' docs entries.
- **D3 — `pgx-pool-conn-close` semantics.** Report `Close()` on the result of
  `.Conn()` when the receiver's origin is a pooled connection. `Hijack()`
  before the close suppresses; a receiver whose origin is `pgx.Connect`/
  `pgx.ConnectConfig` is never flagged. Severity Low: the pool replaces the
  destroyed connection, so the impact is churn, not a leak.
- **D4 — `pgx-sql-concat` scope.** Flag only SQL argument positions of
  `Exec`/`Query`/`QueryRow` (the SQL is the second argument, after ctx) and
  `Batch.Queue` (the first argument — the SQL of a `SendBatch` lives in its
  `Queue` calls), via the existing method-set/type helpers, whose expression
  is `fmt.Sprintf` or a chain of `+` with at least
  one non-constant operand, and whose base string contains an SQL keyword
  (`SELECT`, `INSERT`, `UPDATE`, `DELETE`, `WITH`) — the keyword check kills
  the log-message false positives. `pgx.Identifier{}.Sanitize()` call results
  are treated as trusted operands (the API exists exactly for safe dynamic
  identifiers), and so is a variable assigned from a `Sanitize()` result in
  the same function (flow-insensitively) — the measured teleport pgbk
  pattern (`tableName = pgx.Identifier{tableName}.Sanitize()`). `strings.Builder`, `strings.Join`, and query builders
  (Squirrel) are out of scope for v1. Alternative considered: flag every
  non-constant SQL — rejected, FP rate would be high without the parser.
- **D5 — `pgx-pool-close-missing` mirrors `pgx-pool-stat-metrics`.**
  Package-level: pool creation sites vs. any `Close()` call on the pool value
  in the package. Same known limitation (cross-package close).
- **D6 — `pgx-sendbatch-in-loop` boundary.** `pgx-exec-in-loop` exempts loops
  whose body uses Batch/`SendBatch`; this rule flags exactly that shape at
  Info. The boundary is one-directional by design and documented in both
  rules.
- **D7 — `pgx-waitfornotification-hold`.** Receiver-origin check only (pooled
  connection). Standalone `*pgx.Conn` and `Hijack()`-transferred connections
  are exempt. Deliberately narrow: generic "long operation on pooled conn"
  detection is not reliably lintable.
- **D8 — `pgx-exec-in-loop` extension.** Add `IsPgxTxInterface` to the
  receiver-type guard (the method set already includes `QueryRow`; the spec
  now documents it). The loop-invariant-receiver behavior
  (`rulesutil.ReceiverDependsOnLoop`) is included in the spec text so this
  delta stays consistent with the active `suppress-exec-in-loop-varying-receiver`
  change; whichever archives second re-merge cleanly because both describe
  the same behavior. Archiving order note for the maintainer: prefer applying
  `suppress-exec-in-loop-varying-receiver` first.
- **D9 — configuration.** No `RouteArgs`/`valueFlagNames` changes: the six
  new switches are valueless per-rule boolean flags auto-registered from the
  registry.
- **D10 — registry/docs.** Blank imports in `internal/rules/rules.go` keep
  family adjacency (`releasewithopentx`+`poolconnclose` next to
  `acquirerelease`; `sqlconcat` next to `placeholder-count`-family SQL rules;
  `sendbatchinloop` next to `execinloop`); `docs/rules.md` is regenerated,
  README rule list and `docs/corpus-calibration.md` updated.

## Risks / Trade-offs

- [Unsafe-defer-order detection false positives] → The LIFO rule is exact for
  straight-line defer pairs; fixtures pin the behavior, and the rule is
  disable via configuration.
- [`pgx-sql-concat` misses built via `strings.Builder`] → Accepted for v1;
  documented as a limitation in the rule's false-positive notes.
- [Two default-on rules without corpus measurement yet] → Task 9 requires
  running the FP scripts before release; the off-switch (`-pgx-<id>=false`)
  and the off-by-default fallback are the escape hatches.
- [Per-package analysis misses cross-function tx flow] → Same documented
  limitation as `pgx-acquire-release`/`pgx-batch-close`; no new mechanism.

## Migration Plan

Purely additive linter rules; no public API changes. Release notes list the
six new IDs; users opting out use `-pgx-<id>=false` (standalone) or the
golangci-lint settings. Rollback = disable the rules.

## Open Questions

(none — archiving order for `suppress-exec-in-loop-varying-receiver` is a
maintainer sequencing note, not a spec-affecting unknown)
