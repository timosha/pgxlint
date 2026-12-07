# Proposal: Rule examples catalog in docs/rules.md

## Why

`docs/rules.md` is a metadata table only: a user (or an AI agent wired to
pgxlint) cannot see what an actual violation looks like, what the diagnostic
text is, or how to fix it. The only executable examples today are analysistest
fixtures written against pgx API stubs and split across scenario directories —
not consumable as documentation. Example-driven rule documentation lowers the
adoption barrier and gives the AI-agent integration (README section exists)
a stable, machine-checkable reference of detected patterns.

## What Changes

- Every rule in the registry carries a mandatory example record: vulnerable
  snippet, diagnostic text, fixed snippet, false-positive notes.
- The generated `docs/rules.md` keeps the per-phase index tables and adds one
  example section per rule.
- The catalog validation fails when a rule has no complete example record;
  the existing docs-up-to-date test keeps the rendered file in sync.
- Fix discovered during planning: `pgx-acquire-release` is implemented with
  tests but was never blank-imported in `internal/rules/rules.go`, so it is
  absent from the registry, the drivers, and the docs; the import is added.
- README mentions that the rule catalog includes per-rule examples.

## Capabilities

### New Capabilities

(none — the documentation behavior joins the existing `lint-rules` capability)

### Modified Capabilities

- `lint-rules`: ADDED the `Rule examples documentation` requirement (example
  record completeness, rendered example sections, docs-in-sync enforcement).

## Impact

- `internal/analysis`: new example metadata on `Rule`, catalog validation,
  markdown renderer.
- `internal/registry/docs_test.go`: regeneration covers the example sections
  (mechanism unchanged — whole-file comparison).
- All rule packages under `internal/rules/`: one example record each.
- `internal/rules/rules.go`: add the missing `pgx-acquire-release` import.
- Generated: `docs/rules.md`; manual: README.md rule-catalog paragraph.
- No changes to detection logic, flag surface, or diagnostics text.
