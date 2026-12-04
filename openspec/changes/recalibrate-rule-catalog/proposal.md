# Proposal: Recalibrate the rule catalog

## Why

The 13-project calibration run (`docs/corpus-calibration.md`) and maintainer
review surfaced four misalignments in the rule catalog:

1. `pgx-pool-config` produced 12 findings, most of them the documented
   false-positive class "indirect pool configuration" (spicedb, teleport,
   zitadel build pool configs from application settings, so `MaxConns` is
   assigned outside the inspected literal) — too noisy for the default set.
2. `pgx-pgerror-code` is advisory by nature (a missing retry for 40P01/40001
   is a resilience improvement, not a defect) and fired once on the corpus;
   Info severity and explicit enablement fit it better than Medium default-on.
3. `pgx-external-call-in-tx` guards a real defect (a pool connection is held
   for the duration of an external call) with a configurable allowlist as the
   mitigation; Info understates the cost.
4. `pgx-missing-rollback` (High) and `pgx-rollback-no-defer` (Info) were split
   only to satisfy the single-severity policy; the maintainer concluded they
   guard the same defect (a transaction that may never be rolled back — the
   connection leaks on panic) and belong in one rule.

## What Changes

- `pgx-pool-config` moves off-by-default; the severity stays Low. Justified by
  the measured false-positive class on the calibration corpus.
- `pgx-pgerror-code`: severity Medium → Info and moved off-by-default.
- `pgx-external-call-in-tx`: severity Info → Medium.
- `pgx-rollback-no-defer` is REMOVED; its detection ("`Rollback` called only
  in a branch without `defer`") merges into `pgx-missing-rollback` (High).
- `docs/rules.md` groups related-domain rules adjacently — `pgx-sql-errnorows`
  next to `pgx-error-is-check`, and `pgx-queryrow-scan-err` next to
  `pgx-rows-err-missing`. Behavior of these four rules is unchanged: review of
  the suspected overlaps showed disjoint domains (see design.md); adjacency in
  the generated docs documents the relationship instead.

## Capabilities

### Modified Capabilities

- `lint-rules`: MODIFIED the `pgx-external-call-in-tx rule`,
  `pgx-pgerror-code rule`, `pgx-pool-config rule`, and `Off-by-default
  policy` requirements; ADDED the `pgx-missing-rollback rule (merged)`
  requirement; REMOVED the `pgx-missing-rollback rule` and
  `pgx-rollback-no-defer rule` requirements (the merged rule inverts the old
  "branch without defer is not flagged" scenario, so the old requirement
  block is replaced through REMOVED + ADDED).

## Impact

- Affected specs: `lint-rules` (delta in `specs/lint-rules/spec.md`).
- Affected code: `internal/rules/missingrollback` (absorbs the
  branch-without-defer detection), `internal/rules/rollbacknodefer` deleted;
  severity/off-by-default fields in `internal/rules/externalcallintx`,
  `internal/rules/pgerrorcode`, `internal/rules/poolconfig`; registry order in
  `internal/rules/rules.go`; regenerated `docs/rules.md`; decision column of
  `docs/corpus-calibration.md`; README rule list.
- Breaking change: the rule ID `pgx-rollback-no-defer` no longer exists — a
  configuration referencing it (golangci-lint settings or the
  `-pgx-rollback-no-defer=false` flag) must be updated. Severity changes are
  visible to tooling that filters on the `[pgx-<id>] <Severity>:` message
  prefix.
