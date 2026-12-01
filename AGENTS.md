# pgxlint — Agent Guide

pgxlint is a static analyzer (linter) for [jackc/pgx](https://github.com/jackc/pgx) v5,
the PostgreSQL driver for Go.

## Language policy

All code, comments, docs (README, `docs/`), OpenSpec artifacts, commit messages, and
linter diagnostics MUST be in English. No Russian or any other language anywhere.

## Project state

- Research and planning phase: no Go code yet.
- Plan: OpenSpec change `openspec/changes/add-pgx-rule-catalog/` (specs `lint-rules`,
  `analyzer-core`, `pgbouncer-compat`, plus design and tasks).

## OpenSpec workflow

- Planning artifacts define WHAT and HOW only. Never implement a change unless the
  user explicitly asks to apply it (`/opsx-apply`).
- Spec-first: a new rule or behavior change goes into the spec before code. Specs
  describe behavior (WHAT); implementation choices go in `design.md`.
- Spec format: every `### Requirement:` has at least one `#### Scenario:` with
  `- **WHEN**` / `- **THEN**`; one behavior per requirement; descriptions under 500
  characters.
- After editing any artifact run `openspec validate "add-pgx-rule-catalog" --strict`
  and keep it clean (zero warnings).

## Rule catalog rules

- One rule = one stable ID `pgx-<name>` = exactly one severity (High / Medium / Low /
  Info). Different criticality means a separate rule ID.
- Every rule has: scenarios in `specs/lint-rules/spec.md`, positive and negative
  tests, documented false positives and mitigation, a documentation URL.
- Phases: P1 (pure AST) → P2 (SSA) → P3 (SQL-AST) → P4 (schema from migrations). A
  rule reports only when its phase is enabled via configuration flags. Later-phase
  infrastructure is never a hard dependency of earlier-phase rules.
- Off-by-default rules (`pgx-rowto-missing`, `pgx-pool-stat-metrics`,
  `pgx-tracer-missing`, `pgx-batch-atomicity`, `pgx-copyfrom-limits`) never fire under
  the default configuration.
- A rule joins the default set only after its false-positive rate is measured on a
  corpus of real open-source projects.
- Do not duplicate: `sqlclosecheck` (unclosed `pgx.Rows`), `rowserrcheck`
  (`rows.Err()`), `errcheck` (statement-level `Scan`), `txbypass` (transaction bypass
  through an external handle).
- `pgx-queryexecmode` lives in the deferred `pgbouncer-compat` capability; never add
  it to the P1-P4 catalog.

## Hard technical constraints

- pgxlint MUST NOT import pgx packages: identify the pgx API by import paths and type
  information only (design decision D9).
- The default build MUST be cgo-free; a cgo SQL parser (P3) sits behind a build tag.
- The golangci-lint plugin is built with the same Go toolchain and `golang.org/x/tools`
  version as the target golangci-lint binary; keep the compatibility matrix documented.
- Analyzers run per package: rules must not rely on other packages' function bodies or
  module-wide state.

## Verified pgx v5 facts (source: the pgx v5 sources)

- Import paths: `github.com/jackc/pgx/v5{,/pgxpool,/pgconn,/pgtype}`; there is no
  `github.com/jackc/pgxpool/v5`.
- Pool default `MaxConns = max(4, runtime.NumCPU())` (not `GOMAXPROCS`).
- `pgx.NamedArgs`: only `@name` placeholders; a repeated name maps to the same `$n`;
  mixing with positional `$1` is unsupported.
- `stdlib` registers the drivers `"pgx"` and `"pgx/v5"` in `init()`; `sql.Open("pgx", dsn)`
  requires the blank import.
- `pgx.BatchResults` methods: `Exec`, `Query`, `QueryRow`, `Close`, `Tx`.
- All `pgx.Tx` methods return `pgx.ErrTxClosed` after `Commit`/`Rollback`.
- Verify any other pgx API detail against the local checkout, not from memory.

## Verification commands

- `openspec validate "add-pgx-rule-catalog" --strict` — after any spec change.
- `go build ./...` and `go test ./...` — after any code change (once the module exists).
- Rule tests use `analysistest` with `// want` directives; every spec scenario maps to
  a test case.
