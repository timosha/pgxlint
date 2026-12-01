# Tasks

## 1. Module scaffolding

- [x] 1.1 Initialize the `pgxlint` Go module (go.mod, `internal/analysis/...` packages), add `golang.org/x/tools/go/analysis`; verify `go build ./...`
- [x] 1.2 Build the analyzer skeleton: rule registry (ID, severity, phase, off-by-default), standalone go/analysis driver; verify `pgxlint ./testdata/...` produces an empty report without errors
- [x] 1.3 Set up golangci-lint v2 module plugin packaging (`.custom-gcl.yml`) with a documented compatibility matrix of Go / x/tools versions against golangci-lint (see "Plugin build compatibility" in analyzer-core); verify `golangci-lint custom` builds a binary with the pgxlint rules
- [x] 1.4 Extract the exact list of non-context methods from the pgx v5 sources (resolves OQ1 from design.md), capture the output in `docs/pgx-v5-signatures.md`, and decide the fate of `pgx-context-api` (activate / freeze / remove — record in design.md); if activation is chosen, enabling it in the default set ships as a follow-up decision after false-positive measurement, not in this change; verify every P1 rule has a known target signature
- [x] 1.5 Implement the configuration schema (rule enable/disable, package allowlist for `pgx-conn-in-service`, marker packages for `pgx-external-call-in-tx`, the off-by-default set) in standalone flags and golangci settings; verify config parsing in both modes
- [x] 1.6 Assemble a corpus of open-source pgx v5 projects (search by the `jackc/pgx/v5` import, resolves OQ6) and a false-positive rate measurement script; verify the corpus report is produced (the corpus is required before any rule joins the default set)

## 2. Phase P1 rules (pure AST)

- [x] 2.1 Implement `pgx-missing-rollback` (P1 heuristic: defer-Rollback in the block after Begin, suppression for BeginFunc and tx factories) with a test for the "No defer Rollback" scenario and negative fixtures in a `.go` file with no `// want` directives for "Rollback in a branch without defer is not flagged" and "Tx factory is not flagged"; verify `go test ./internal/rules/missingrollback/...`
- [x] 2.2 Implement `pgx-rollback-no-defer` (branch without defer) with tests for "Rollback in a branch without defer" and "BeginFunc is not flagged"; verify `go test`
- [x] 2.3 Implement `pgx-queryrow-scan-err` (P1 heuristic: err overwritten before the first check) with a test for "err overwritten before the check"; the wrapper suppression is implemented in P2 (task 3.9); verify `go test`
- [x] 2.4 Implement `pgx-error-is-check` (`==` instead of `errors.Is`, type assertion instead of `errors.As`) and `pgx-sql-errnorows` with tests for "== instead of errors.Is", "PgError via type assertion", and "Comparison with sql.ErrNoRows", plus negative fixtures in a `.go` file with no `// want` directives for correct `errors.Is`/`errors.As` usage and a `pgx.ErrNoRows` comparison; verify `go test`
- [x] 2.5 Implement `pgx-v4-import` (within one package) and `pgx-exec-in-loop` (with the retry exemption) with tests for "v4 and v5 mixed in a package", "Exec in a loop", and "Retry loop is not flagged", plus a negative fixture in a `.go` file with no `// want` directives for a package importing only `pgx/v5`; verify `go test`
- [x] 2.6 Implement `pgx-pool-config` (no `MaxConns`, no `MaxConnLifetimeJitter`) with tests for "Pool without explicit MaxConns" and "Pool without MaxConnLifetimeJitter", plus a negative fixture in a `.go` file with no `// want` directives for a fully configured pool; verify `go test`
- [x] 2.7 Implement `pgx-conn-in-service` (inverted allowlist criterion) with tests for "pgx.Conn outside the allowlist" and "pgx.Conn in the allowlist"; verify `go test`
- [x] 2.8 Implement `pgx-begin-func-hint` with a test for "Manual transaction without branching" and a negative fixture in a `.go` file with no `// want` directives for a branching manual transaction; verify `go test`
- [x] 2.9 Implement `pgx-stdlib-import` with a test for "sql.Open without stdlib" and a negative fixture in a `.go` file with no `// want` directives where the blank stdlib import is present; verify `go test`
- [x] 2.10 Implement `pgx-begin-err-unchecked` (P1 heuristic) with a test for "tx used without checking err" and a negative fixture in a `.go` file with no `// want` directives where err is checked before the first `tx` method call; verify `go test`
- [x] 2.11 Implement `pgx-placeholder-count` (literal regex protected against `$$`, dollar-quoting, and SQL comments) with tests for "Placeholder mismatch", "Non-analyzable SQL", and "Named placeholders at P1"; verify `go test`
- [x] 2.12 Implement the off-by-default rules `pgx-rowto-missing`, `pgx-tracer-missing`, `pgx-pool-stat-metrics` with tests for "A speculative rule is disabled", "Explicit enablement", "Manual loop instead of CollectRows", "Tracer not set", and "Pool without exported metrics"; verify `go test`
- [x] 2.13 Verify runtime phase activation: P2+ rules report no diagnostics under the base configuration; build isolation applies only to a cgo parser if one is chosen (decision D7) (test for the "A later-phase rule does not fire" scenario); verify `go test ./internal/core/...`

## 3. SSA infrastructure and phase P2 rules

- [x] 3.1 Wire `golang.org/x/tools/go/ssa` into the driver (pass-based program construction) and verify on a test package that the P1 rules work unchanged
- [x] 3.2 Implement `pgx-missing-rollback` (P2 refinement: Rollback reachability on all paths, tx rename tracking) with tests; verify `go test` and that the P1 heuristic no longer produces false positives on wrappers
- [x] 3.3 Implement `pgx-tx-pool-bypass` (tx open interval via dominators, same-object via the SSA value for locals and field+receiver tracking for fields, getQuerier suppression, message referencing #2499) with tests for "pool.Query inside a transaction"; verify `go test`
- [x] 3.4 Implement `pgx-batch-close` (interval analysis of BatchResults by type, defer, early return, intra-package "closed by callee") with tests for "SendBatch without Close", "Early return before Close", "Close via defer", and "Ownership transfer to a helper"; verify the current sqlclosecheck type list before implementing; verify `go test`
- [x] 3.5 Implement `pgx-acquire-release` (the batch-close interval infrastructure) with tests for "Acquire without Release" and "Release via defer"; verify `go test`
- [x] 3.6 Implement `pgx-tx-use-after-close` (tx interval: tx methods after Commit/Rollback) with a test for "tx method after Commit" and a negative fixture in a `.go` file with no `// want` directives where `tx` methods are called only before `Commit`/`Rollback`; verify `go test`
- [x] 3.7 Implement `pgx-external-call-in-tx` (marker packages net/http and Redis, a config-provided gRPC list; Info severity without dual severity) with a test for "External call inside a transaction" and a negative fixture in a `.go` file with no `// want` directives for a call outside the tx interval; verify `go test`
- [x] 3.8 Implement `pgx-pgerror-code` (no retry for 40P01/40001, or a retry loop without the `errors.As` match to `*pgconn.PgError` and the code check before the next attempt; `pgconn.SafeToRetry` is not a criterion — it applies to network-level errors only; a retry in the same function/package suppresses) with a test for "Deadlock without retry" and a negative fixture in a `.go` file with no `// want` directives for the compliant `errors.As` + code-check retry; verify `go test`
- [x] 3.9 Implement the P2 wrapper suppression for `pgx-queryrow-scan-err` (err returned from a wrapper suppresses the flag; the mechanism is shared with other rules per design.md D6), moved out of the P1 task 2.3, with a test for "err returned from a wrapper"; verify `go test`
- [x] 3.10 Refine `pgx-queryrow-scan-err` (exact err-use dataflow) and `pgx-begin-err-unchecked` (exact tx-use after the err check) with SSA type information (the P2 refinements from D4) with tests; verify `go test`
- [x] 3.11 Run the corpus against the P1/P2 rules, calibrate false-positive mitigation (allowlists, wrapper handling), and enable in the default set only the rules with an acceptable false-positive rate per the "Corpus measurement" scenario; verify a decision is recorded for every rule

Calibration results in docs/corpus-calibration.md: 724 → 63 diagnostics
after four measured mitigations (skip `_test.go` by default,
`require.NoError` as a check, QueryRewriter-argument skip,
composite-literal ownership escape); zero findings on real project code
(river, goose); per-rule decisions recorded — all on-by-default rules
keep their default-set status, off-by-default rules stay off.

## 4. Moved to separate changes

Phase P3 (SQL resolution, parser choice OQ2, `pgx-exec-returns-rows`, exact `pgx-placeholder-count`, `pgx-select-scan-count`, `pgx-batch-atomicity`, `pgx-copyfrom-limits`) and phase P4 (schema from migrations, `pgx-numeric-cast-index`, `SELECT *`) — the rule catalog stays in the `lint-rules` spec; the implementation goes to follow-up changes (blocked by OQ2/OQ5; P4 overlaps with the sqlsift domain). The `pgx-queryexecmode` rule lives in the separate `pgbouncer-compat` spec, implementation deferred (OQ7). Each follow-up change includes positive and negative tests (a negative case in a `.go` fixture with no `// want` directive) for every scenario of the rules it implements.

## 5. Integration and documentation

- [x] 5.1 Set up CI (GitHub Actions: build, `go test ./...`, self-lint, `golangci-lint custom` build); verify a green run
- [x] 5.2 Add rule documentation: a URL per rule in the metadata (see "Rule metadata") and docs generation/maintenance; verify every rule URL responds
- [x] 5.3 Fix the plugin module versioning (semver tags, compatibility matrix in the documentation); verify a custom build from a tag
- [x] 5.4 Final integration check: `golangci-lint custom` + corpus run, standalone driver, rule enable/disable via config; verify compliance with every scenario of the rules implemented in this change (P1 + P2) in the `lint-rules` and `analyzer-core` specs; verification of P3/P4 scenarios belongs to the follow-up changes (see section 4)

## 6. Standalone driver fixes (user feedback)

- [x] 6.1 Fix the standalone driver flag handling: the driver parsed `flag.CommandLine` before `multichecker.Main`, so the standard go/analysis flags (`-json`, `-c`, `-flags`) were unregistered and JSON output was unavailable; pgxlint configuration flags SHALL be routed to a private flag set and the rest passed to the go/analysis driver (see "Standalone driver CLI")

## Workflow follow-up

- [x] README.md and RESEARCH.md were removed (language-policy compliance): their Russian text violated the English-only policy, and their content is superseded by proposal.md, design.md, and the specs.
- Archive the change after review per the project process.
- Verify the archived result.
