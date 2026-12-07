# Design

## Context

The registry (`internal/analysis.Rule`) is the single source of truth for rule
metadata; `docs/rules.md` is generated from it by `RenderRulesMarkdown` and
kept fresh by `TestDocsUpToDate` (whole-file comparison, `UPDATE_DOCS=1`
regeneration). Rule packages self-register via `RegisterRule` at init; the
blank imports in `internal/rules/rules.go` decide which rules exist in the
binary. Planning found `pgx-acquire-release` missing from that import list.

## Goals / Non-Goals

**Goals:**

- A complete, always-fresh examples catalog: bad snippet, diagnostic text,
  fix, false-positive notes for every registered rule.
- Catalog validation guarantees completeness; the docs test guarantees
  freshness. No new tooling beyond the existing generation mechanism.
- Link the orphaned `pgx-acquire-release` rule.

**Non-Goals:**

- No changes to detection logic, diagnostics text, or configuration flags.
- No separate examples file or website; `docs/rules.md` stays the single
  generated document.
- No automatic extraction of snippets from analysistest fixtures.

## Decisions

- **D1: Examples live in the registry, not in fixtures mining.** Each rule
  package declares its example next to the `Rule` literal. Alternatives:
  (a) hand-written markdown — drifts, no enforcement; (b) generate from
  `testdata/src` fixtures — fixtures use pgx API stubs, split across scenario
  directories (`a`/`b`/...), and mix positive/negative cases, so rendered
  output would not be readable documentation. Curated snippets in the registry
  + whole-file freshness test give the same guarantee as rules.md today.
- **D2: One `Example *RuleExample` field grouping four strings** (`Bad`,
  `Diag`, `Good`, `FalsePositives`) instead of four top-level fields: the
  record is conceptually one unit, a nil pointer cleanly expresses "not yet
  filled" during migration, and validation checks the group once.
  `ValidateRule` rejects nil or incomplete records (after migration all 25
  rules must have them).
- **D3: Rendering — index table first, example sections after.** The
  per-phase tables stay as the index; each rule cell links to its section
  anchor (`#pgx-<id>`) in addition to the existing DocURL. Sections are
  grouped under their phase heading, in registration order, matching the
  table order. Snippets are fenced Go code blocks; the diagnostic is quoted
  as inline text under a `Diagnostic:` label; false-positive notes under
  `False positives:` as a bullet list.
- **D4: Diagnostic text in the example is the rule's actual message** (the
  literal the `pass.Report` call produces for the snippet, without the
  `[rule-id] Severity:` prefix the driver adds), so docs match real output.
  Reviewed during population against each rule's report call.
- **D5: The acquire-release import fix ships in this change** (it changes the
  rendered docs and the drivers' behavior, so the catalog and docs would be
  inconsistent otherwise). It is a one-line linking repair already covered by
  the rule's own tests; its spec requirement exists in `lint-rules`.

## Risks / Trade-offs

- [Examples drift from actual diagnostic wording] → D4 ties `Diag` to the
  report call; `TestDocsUpToDate` catches registry/docs drift, and rule-level
  tests pin the message prefix.
- [25 curated snippets are the bulk of the work] → populated per rule package
  in two batches (P1, P2) with fixtures and specs as the source material;
  validation makes incompleteness impossible to merge silently.
- [Snippet code blocks cannot contain triple backticks] → pgx snippets never
  do; the renderer panics on a snippet containing a fence so the failure is
  loud, not silent.

## Migration Plan

1. Add the type and validation; the build stays green (no rule sets `Example`
   yet — validation runs in tests, so populate before running the suite).
2. Extend the renderer; populate examples batch-wise; regenerate docs.
3. `go build ./...`, `go test ./...`, `golangci-lint run ./...` at the end.
   Rollback: revert the commit; no data or external behavior to migrate.

## Open Questions

(none)
