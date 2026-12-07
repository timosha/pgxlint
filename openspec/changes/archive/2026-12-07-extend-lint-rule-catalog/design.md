# Design

## Context

Four gaps in the catalog (see proposal.md), each grounded in verified pgx v5
sources (local checkout `/Users/davagin/dev/pgx`):

- `Next()` closes the rows when it returns `false` (pgx `rows.go:44-52`, and
  the `Close` call inside `nextDialectPg300OrGreater`/`next` at
  `rows.go:252`), but an early `return`/`break` before exhaustion leaves the
  connection held and can exhaust the pool.
- `BatchResults.Query() (Rows, error)` takes no arguments — the SQL is queued
  via `Batch.Queue` (pgx `batch.go:112`); sqlclosecheck does not model this
  shape, so `BatchResults.Query()` rows go unchecked (golangci-lint #4618).
- `pgx.Tx.Begin` starts a pseudo-nested transaction implemented with a
  savepoint (pgx `tx.go:161-162`, `202-215`), while `pool.Begin` inside an
  open transaction on the same pool self-deadlocks (pgx #2499).
- Package-level `pgx.BeginFunc`/`pgx.BeginTxFunc` (pgx `tx.go:429-458`) open a
  transaction on an arbitrary db argument, including the same pool.
- `NamedArgs` rewrites `@name` to `$n` numbered from 1; `rewriteQuery` builds
  the argument list only from `nameToOrdinal` (pgx `named_args.go:194-201`,
  `343-346`), so positional arguments have no path once `@name` is present —
  the two forms cannot be combined.

Precedent in pgxlint internals:

- Type predicates: `analysis.IsPgxRows` (`internal/analysis/pgxapi.go:93`).
- SQL stripping: `stripSQL` in `internal/rules/placeholdercount` (removes
  dollar-quoted sections, string literals, comments).
- Pool-method lists: `poolMethods` in
  `internal/rules/txpoolbypass/txpoolbypass.go:46-53`.
- Non-constant SQL is skipped by `pgx-placeholder-count` — the same policy
  applies to `pgx-namedargs-mix`.

## Goals

- Guard the two rows-lifecycle bugs (`Err()` never checked, rows never
  closed) for every pgx rows source, including `BatchResults.Query()`.
- Enforce the `NamedArgs` placeholder exclusivity on constant SQL.
- Extend `pgx-tx-pool-bypass` to nested `Begin` on the same pool while
  excluding savepoint pseudo-nesting on the open transaction.
- Keep every rule P1 (pure AST) with type- or literal-exact detection.

## Non-Goals

- `pgx-conn-concurrency` (separate change `add-conn-concurrency-rule`).
- `database/sql` `*sql.Rows` (rowserrcheck/sqlclosecheck domain).
- Rows passed to helper functions (P1 limitation; documented false positive).
- Proving loop exhaustion at P1 (SSA dominance is not available).

## Decisions

### D1. Shared rows tracking in `internal/rules/rulesutil`

Both rows rules anchor on: values whose type satisfies
`analysis.IsPgxRows` (`internal/analysis/pgxapi.go:93`); the `for` statement
whose condition is `<rows>.Next()`; `Err()`/`Close()` calls on the same value
in the enclosing function. `defer rows.Close()` counts as closed; `defer
rows.Err()` does not (the value is discarded). Test files are skipped via
`analysis.SkipTestFile`. Collector recognition is type-based: the callee is
resolved via `go/types` (qualified, generic-instantiated `pgx.X[...]`,
dot-imported, and in-package unqualified calls all resolve; methods and
foreign namesakes are rejected), and the rows argument position is taken from
the callee signature (the `pgx.Rows` parameter) — this adds `pgx.AppendRows`
(rows is its second parameter) alongside `CollectRows`, `CollectOneRow`,
`CollectExactlyOneRow`, `ForEachRow`. Collectors count as checked/closed
because pgx's implementations iterate to exhaustion and surface the error
(`rows.go`: `ForEachRow` 435/449, `AppendRows` 481/492, `CollectOneRow`
587/606/593/607, `CollectExactlyOneRow` 616/624/642, `CollectRows` delegates
to `AppendRows` 578-580).

### D2. Auto-close semantics

Exhaustion (a loop that provably runs until `Next()` returns `false`) closes
the rows, but exhaustion is not provable at P1 (no SSA dominance). Therefore
`Close` is required unconditionally; a provably-exhausting loop is a
documented false positive with the mitigation `defer rows.Close()` (harmless
after exhaustion — `Close` on already-closed rows is a no-op returning nil).
The documented false-positive list also includes rows passed to a
non-collector helper.

### D3. BatchResults coverage

Detection is type-based: any value of type `pgx.Rows` — regardless of whether
it came from `Conn`/`Pool`/`Tx` `Query` or `BatchResults.Query()` — is
tracked. This closes the sqlclosecheck gap (golangci-lint #4618) without
special cases for the `BatchResults` shape.

### D4. SQL scanning for `pgx-namedargs-mix`

Hoist `stripSQL` from `internal/rules/placeholdercount` into
`rulesutil.StripSQL` (it already removes dollar-quoted sections, string
literals, quoted identifiers, and comments — the exact contexts where `$` and
`@` must not count as placeholders). On the stripped SQL, match `\$[0-9]+`
for positional and `@[A-Za-z_][A-Za-z0-9_]*` for named placeholders (the
identifier rule of pgx's `NamedArgs` lexer, `named_args.go:12-23`); report
only when both forms are present. Non-constant SQL is skipped (same policy as
`pgx-placeholder-count`).

### D5. `pgx-tx-pool-bypass` extension

Add `Begin`/`BeginTx` to `poolMethods`
(`internal/rules/txpoolbypass/txpoolbypass.go:46-53`); treat
`pgx.BeginFunc`/`pgx.BeginTxFunc` whose db argument is the same pool value as
Begin calls on the pool. Exclude `Begin` whose receiver is a `pgx.Tx` — that
is a pseudo-nested savepoint transaction (pgx `tx.go:161-162`), not a
self-deadlock. The diagnostic keeps the pgx #2499 reference.

### D6. Boundary supersession

rowserrcheck is not overlapped (it handles only `database/sql` rows and is
effectively unmaintained), so `pgx-rows-err-missing` takes the pgx domain.
sqlclosecheck overlaps on pgx rows closed via `Close`, so the documentation
recommends disabling sqlclosecheck for pgx code when
`pgx-rows-close-missing` is enabled (the `Boundaries of responsibility`
requirement is updated accordingly).

### D7. Default-on exception and FP follow-up

The catalog policy gates default-on behind an FP-rate measurement, but the
maintainer decided to ship the three new rules default-on because their
detection is type- or literal-exact (an `IsPgxRows`-typed value, a
method-call fact, a literal scan of constant SQL). A follow-up task measures
the FP rate on the corpus (`scripts/fetch-corpus.sh`, `scripts/measure-fp.sh`)
and moves any rule with an unacceptable rate to off-by-default (updating the
Off-by-default policy requirement); results are recorded in
`docs/corpus-calibration.md`.

### D8. Rows ownership transfer

Returning the rows to the caller (directly, inside a composite literal, or
via a wrapping call), storing them into a composite value or field, or
sending them over a channel transfers the close duty and is not reported —
consistent with `rulesutil.UnclosedResources` (ownership escape for batches)
and calibration mitigation 4. Passing rows to a non-collector helper stays
reported (Go convention: the caller keeps ownership; `defer rows.Close()` is
the cheap mitigation). Measured on the expanded 13-project corpus
(docs/corpus-calibration.md, FP class "Rows ownership transfer": zitadel
conn/pool/tx wrappers, openfga, teleport, river's SharedTx).

### D8 revision (2026-12-07): rows ownership via call arguments

Revision measured on the 32-repository WB corpus: 8 of 10
pgx-rows-close-missing findings are one idiom — rows passed as an argument
to a project-local helper that internally calls a pgx collector
(certs-verifier ×2, moderation-tags ×5, vaaas-model-manager ×1), an 80%
false-positive rate for the rule; one case was confirmed by the repository
owner (certs-verifier `fsa_rds/lookup.go:16` → `fsa_format.CollectDocuments`
→ `pgx.CollectRows`).

- D8 semantics revised: passing the rows as an argument to ANY call now
  transfers the close duty — a plain statement call `helper(rows)` joins
  returns, composite stores and channels. This also removes the
  inconsistency with `return wrapRows(rows)`, which was already exempt. A
  method call on the rows value itself (`rows.Scan(...)`) remains a use,
  not a transfer.
- Ownership is now accounted on both sides: the rule also tracks
  `pgx.Rows` function parameters — a function that receives rows and
  never closes them (no Close, no collector, no re-escape) is reported
  with a dedicated message. Closure parameters remain out of scope (only
  FuncDecls are analyzed); interprocedural verification of foreign-package
  helper bodies stays out of scope (analyzers run per package).
- The 2 true corpus findings (plain Next/Scan loops, no argument pass)
  stay reported; no project helper in the corpus leaks a rows parameter,
  so no new corpus findings are expected.
