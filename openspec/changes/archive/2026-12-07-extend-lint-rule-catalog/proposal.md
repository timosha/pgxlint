# Proposal: Extend the lint rule catalog

## Why

Four gaps in the current catalog leave pgx-specific lifecycle and placeholder
bugs unguarded:

1. `rowserrcheck` is effectively unmaintained and handles only `database/sql`
   `*sql.Rows`; an ignored `rows.Err()` that silently truncates a result set
   (the loop stops early on a network error and the code treats partial data
   as complete) is unguarded for pgx rows.
2. `sqlclosecheck` does not see rows returned by `pgx.BatchResults.Query()`
   (golangci-lint #4618), and the project wants the pgx rows lifecycle
   guarded by one linter instead of a patchwork of semi-maintained ones.
3. Mixing positional `$n` and named `@name` placeholders in one query is
   unsupported by pgx (`NamedArgs` rewrites `@name` to `$n` numbered from 1),
   and nothing enforces it today.
4. `pgx-tx-pool-bypass` flags pool data calls (`Query`/`QueryRow`/`Exec`/
   `SendBatch`/`CopyFrom`) inside a transaction but not `pool.Begin`, which
   carries the same self-deadlock risk (pgx #2499: the inner `Begin` waits
   for a connection the outer transaction already holds).

## What Changes

- New default-on P1 rule `pgx-rows-err-missing` (severity High): report when
  a `pgx.Rows` value iterated with a manual `Next()` loop never has `Err()`
  called on it in the same function (collectors count as a check).
- New default-on P1 rule `pgx-rows-close-missing` (severity High): report
  when a `pgx.Rows` value (including `BatchResults.Query()` rows) is never
  closed in the same function (collectors count as closed); returning or
  storing the rows transfers the close duty (ownership escape).
- New default-on P1 rule `pgx-namedargs-mix` (severity Medium): report when
  constant SQL mixes positional `$n` and named `@name` placeholders.
- `pgx-tx-pool-bypass` extended: `Begin`/`BeginTx`/`pgx.BeginFunc`/
  `pgx.BeginTxFunc` on the same pool inside the transaction interval is
  reported; `tx.Begin` on the open transaction (savepoint pseudo-nesting) is
  excluded.
- The `Boundaries of responsibility` requirement is superseded: unchecked
  `rows.Err()` and unclosed `pgx.Rows` are now pgxlint's domain; the
  sqlclosecheck boundary is documented (disable it for pgx code).
- Per Rule metadata, a rule joins the default set only after an FP-rate
  measurement; the maintainer decided to ship the three new rules default-on
  because their detection is type- or literal-exact. A follow-up task
  measures the FP rate with `scripts/fetch-corpus.sh` and
  `scripts/measure-fp.sh` and moves any rule with an unacceptable rate to
  off-by-default.

## Capabilities

### New Capabilities

(none — the rules join the existing `lint-rules` capability)

### Modified Capabilities

- `lint-rules`: ADDED the `pgx-rows-err-missing rule`, `pgx-rows-close-missing
  rule`, and `pgx-namedargs-mix rule` requirements; MODIFIED the
  `pgx-tx-pool-bypass rule` and `Boundaries of responsibility` requirements.

## Impact

- Affected specs: `lint-rules` (delta in `specs/lint-rules/spec.md`).
- Affected code (implementation phase): new `internal/rules/rowserrmissing`,
  `internal/rules/rowsclosemissing`, `internal/rules/namedargsmix` packages;
  `internal/rules/txpoolbypass` extended; shared rows tracking and
  `rulesutil.StripSQL` helpers; blank imports in `internal/rules/rules.go`;
  regenerated `docs/rules.md`.
- AGENTS.md "Do not duplicate" bullet updated (rowserrcheck/sqlclosecheck
  supersession).
- README guidance recommending disabling sqlclosecheck for pgx code to avoid
  duplicate reports.
- No runtime dependency on pgx is introduced (design decision D9 of the rule
  catalog).
