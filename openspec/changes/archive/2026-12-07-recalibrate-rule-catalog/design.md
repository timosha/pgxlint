# Design

## Context

- The 13-project calibration (`docs/corpus-calibration.md`) measured:
  `pgx-pool-config` — 12 findings, dominated by FP class #3 "indirect pool
  configuration" (`MaxConns` assigned outside the inspected literal;
  spicedb, teleport, zitadel); `pgx-pgerror-code` — 1 genuine finding
  (zitadel, SQLSTATE 40P01 without a retry); `pgx-external-call-in-tx` —
  0 findings, 0 false positives.
- `pgx-rollback-no-defer` was split from `pgx-missing-rollback` only to honor
  the single-severity policy (archived design of `add-pgx-rule-catalog`,
  "Rules added after the review"). The maintainer now accepts one severity
  for both shapes of the same defect: a transaction that is never rolled back
  on a path (no rollback at all, or rollback only in a non-defer branch —
  the connection leaks on panic).
- Suspected overlaps reviewed and rejected — the domains are disjoint:
  - `pgx-sql-errnorows` vs `pgx-error-is-check`: `errorischeck` resolves
    sentinels through the type-checker and explicitly skips `sql.ErrNoRows`
    (`internal/rules/errorischeck/errorischeck.go`, `isSQLSentinelExpr`);
    `sqlerrnorows` fires only on `==`/`!=` against `sql.ErrNoRows` with a
    pgx-origin error — a defect `errors.Is` does not fix (the wrong sentinel
    never matches).
  - `pgx-queryrow-scan-err` vs `pgx-rows-err-missing`: `QueryRow` returns a
    single `pgx.Row` (no `Rows` value, no `Next()` loop), so the
    `rows-err-missing` precondition can never hold on QueryRow code; the
    `queryrow-scan-err` trigger (err overwritten before its first check) is
    not part of the rows-err logic.

## Goals / Non-Goals

- Goals: the default set matches the measured FP profile; one rule ID per
  defect; the generated docs group related domains.
- Non-Goals: no new rules; no detection changes besides the rollback merge;
  no changes to `Boundaries of responsibility`; no spec-level requirement for
  docs layout (presentation, not behavior).

## Decisions

- D1. `pgx-missing-rollback` absorbs the branch-without-defer detection at
  High severity. The SSA reachability engine already distinguishes the case
  (`internal/rules/rollbacknodefer/rollbacknodefer.go:102` comments "no
  Rollback at all: pgx-missing-rollback domain" — the same walk sees
  branch-only rollbacks); the branch-only case now produces the
  `pgx-missing-rollback` diagnostic. `internal/rules/rollbacknodefer` is
  deleted, including its blank import in `internal/rules/rules.go`.
- D2. Off-by-default is a per-rule `OffByDefault` field
  (`internal/analysis/rule.go`); `pgx-pool-config` and `pgx-pgerror-code` set
  it. The docs table and the `Off-by-default policy` requirement list follow;
  `ValidateRule` and the off-by-default tests enforce the rest automatically.
- D3. Severity is embedded in the diagnostic message prefix
  (`internal/analysis/pgxapi.go`, `[<id>] <Severity>: <msg>`); severity
  changes propagate to output without extra work.
- D4. Docs adjacency is registry registration order (blank imports and the
  registry list in `internal/rules/rules.go`): the pairs
  `pgx-sql-errnorows`+`pgx-error-is-check` and
  `pgx-queryrow-scan-err`+`pgx-rows-err-missing` are registered adjacently;
  `pgx-rows-close-missing` stays in the rows group right after
  `pgx-rows-err-missing`.

## Risks / Trade-offs

- Breaking: configs referencing `pgx-rollback-no-defer` become references to
  an unknown rule ID; the implementation phase verifies the behavior and the
  README documents the migration.
- The branch-without-defer case escalates Info → High: noisier for codebases
  with the anti-pattern; accepted by the maintainer (one defect, one ID).
- `pgx-external-call-in-tx` at Medium reports more prominently on the
  `net/http` default marker set; the mitigation stays the same
  (`external-call-packages` allowlist, per-rule disable).

## Migration Plan

1. Delta spec and code changes land in this change; `docs/rules.md` is
   regenerated with `UPDATE_DOCS=1` in the same series.
2. README documents the removed rule ID and the updated default set.

## Open Questions

- (resolved by the maintainer) Merged rule severity: High.
