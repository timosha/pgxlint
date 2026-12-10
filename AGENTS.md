# pgxlint — Agent Guide

pgxlint is a static analyzer (linter) for [jackc/pgx](https://github.com/jackc/pgx) v5,
the PostgreSQL driver for Go.

## Language policy

All code, comments, docs (README, `docs/`), OpenSpec artifacts, commit messages, and
linter diagnostics MUST be in English. No Russian or any other language anywhere.

## Project state

- Go module `github.com/timosha/pgxlint` (Go 1.27, `golang.org/x/tools` v0.52.0),
  published at https://github.com/timosha/pgxlint (MIT). Releases: `v0.1.0`, `v0.2.0`
  (complete P1 + P2 catalog), `v0.2.1` (standalone driver honors the standard
  go/analysis flags: `-json`, `-c`, `-flags`), `v0.3.0` (rows lifecycle and
  namedargs rules, tx-pool-bypass Begin extension), `v0.5.0` (per-rule examples
  in docs/rules.md, pgx-acquire-release linking fix, recalibration: severities
  and the default set), `v0.5.1` (plugin skip-tests setting), `v0.6.0`
  (pool/tx lifecycle and SQL hygiene rules: `pgx-release-with-open-tx`,
  `pgx-pool-conn-close`, `pgx-sql-concat`, `pgx-pool-close-missing`,
  `pgx-sendbatch-in-loop`, `pgx-waitfornotification-hold`; `pgx-exec-in-loop`
  receiver semantics), `v0.7.0` (`pgx-conn-concurrency`: pgx conn/tx values
  escaping into goroutines via `go` statements, `errgroup.Group.Go`, and
  channel sends; off-by-default). There is no
  `v0.4.0` tag.
- OpenSpec changes `add-pgx-rule-catalog` (2026-12-01), `recalibrate-rule-catalog`
  and `extend-lint-rule-catalog`, `add-rule-examples` (2026-12-07),
  `suppress-exec-in-loop-varying-receiver` and `add-pool-tx-sql-rules`
  (2026-12-08), `plugin-skip-tests-setting` (2026-12-09),
  `add-conn-concurrency-rule` (2026-12-10) are archived
  under `openspec/changes/archive/`; their delta specs are synced into the main specs
  `openspec/specs/{analyzer-core,lint-rules,pgbouncer-compat}/spec.md`,
  which are now the source of truth for behavior.
- OpenSpec change `recalibrate-rule-catalog` (2026-12): `pgx-rollback-no-defer` merged
  into `pgx-missing-rollback`; `pgx-external-call-in-tx` raised to Medium;
  `pgx-pool-config` and `pgx-pgerror-code` moved off the default set.
- Implemented: phases P1 (pure AST) and P2 (SSA) — 31 rules, 10 of them off by default
  (implemented rules only; batch-atomicity and copyfrom-limits are P3/not implemented).
  P3 (SQL-AST) and P4 (schema from migrations) are follow-up changes.
- Layout: `internal/analysis` (rule registry, config, flag registration, `RouteArgs`),
  `internal/registry` (links the rule packages; never imported by `internal/analysis`),
  `internal/rules/<rule>` (self-registering rules + `analysistest` fixtures),
  `internal/rules/rulesutil` and `internal/ssainfra` (shared helpers),
  `cmd/pgxlint` (standalone driver), `plugin` (golangci-lint v2 module plugin).
- `docs/rules.md` is generated from the registry: regenerate with
  `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`; the test fails
  when it is stale.
- CI (`.github/workflows/ci.yml`): build + tests, self-lint with dogfooding, and a
  `golangci-lint custom` plugin-build job.

## OpenSpec workflow

- Planning artifacts define WHAT and HOW only. Never implement a change unless the
  user explicitly asks to apply it (`/opsx-apply`).
- Spec-first: a new rule or behavior change goes into the spec before code. Specs
  describe behavior (WHAT); implementation choices go in `design.md`.
- Spec format: every `### Requirement:` has at least one `#### Scenario:` with
  `- **WHEN**` / `- **THEN**`; one behavior per requirement; descriptions under 500
  characters.
- New work goes into a new OpenSpec change (the archived `add-pgx-rule-catalog` is read-only
  history): `openspec new change <name>`, then `openspec validate "<name>" --strict` after
  editing any artifact and keep it clean (zero warnings).
- After any spec change run `openspec validate --specs` as well.

## Rule catalog rules

- One rule = one stable ID `pgx-<name>` = exactly one severity (High / Medium / Low /
  Info). Different criticality means a separate rule ID.
- Every rule has: scenarios in `specs/lint-rules/spec.md`, positive and negative
  tests, documented false positives and mitigation, a documentation URL.
- Changing a rule means changing its usage examples too: the `Example` block
  (`Bad`/`Good`/`Diag`/`FalsePositives`) in the rule definition and the fixtures
  must reflect the new behavior in the same change. `docs/rules.md` is generated
  from them; the docs-up-to-date test checks freshness, not correctness — stale
  examples mislead users even when tests pass. Re-run the corpus after any rule
  behavior change.
- Phases: P1 (pure AST) → P2 (SSA) → P3 (SQL-AST) → P4 (schema from migrations). A
  rule reports only when its phase is enabled via configuration flags. Later-phase
  infrastructure is never a hard dependency of earlier-phase rules.
- Off-by-default rules (`pgx-rowto-missing`, `pgx-pool-stat-metrics`,
  `pgx-tracer-missing`, `pgx-batch-atomicity`, `pgx-copyfrom-limits`,
  `pgx-pool-config`, `pgx-pgerror-code`, `pgx-sql-concat`,
  `pgx-pool-close-missing`, `pgx-sendbatch-in-loop`,
  `pgx-waitfornotification-hold`, `pgx-conn-concurrency`) never fire under
  the default configuration.
- A rule joins the default set only after its false-positive rate is measured on a
  corpus of real open-source projects.
- Do not duplicate `errcheck` (statement-level `Scan`) and `txbypass` (transaction bypass
  through an external handle); `rowserrcheck` and `sqlclosecheck` are superseded in the
  pgx domain by `pgx-rows-err-missing` and `pgx-rows-close-missing` (rowserrcheck handles
  only `database/sql` rows; sqlclosecheck does not see `BatchResults.Query()` rows,
  golangci-lint #4618).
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
- Never call `flag.Parse()` on `flag.CommandLine` in the standalone driver before
  `multichecker.Main`: the standard go/analysis flags are registered inside it.
  pgxlint configuration flags go through `analysis.RouteArgs` to a private flag set;
  a new configuration flag must be known to `RouteArgs` (value-taking flags are
  listed in `valueFlagNames`; a test enforces it).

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

- `openspec validate "<change-name>" --strict` and `openspec validate --specs` — after any
  spec change.
- `go build ./...`, `go test ./...`, and `golangci-lint run ./...` — after any code change.
- Rule tests use `analysistest` with `// want` directives; every spec scenario maps to
  a test case.
- Driver smoke tests live in `cmd/pgxlint` (build the binary; skipped with `-short`).
