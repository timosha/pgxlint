# Tasks

## 1. Shared infrastructure

- [x] 1.1 Hoist `stripSQL` from `internal/rules/placeholdercount` into
      `internal/rules/rulesutil.StripSQL` and reuse it from
      `placeholdercount`; tests "Positional and named placeholders in one
      query", "Only positional placeholders", "Only named placeholders",
      "At-sign inside a string literal", "Non-constant SQL" depend on the
      stripping; verify `go test ./internal/rules/placeholdercount/...`
- [x] 1.2 Add the shared rows-tracking helper to `internal/rules/rulesutil`
      (IsPgxRows-typed values, the `for` statement whose condition is
      `<rows>.Next()`, `Err()`/`Close()` calls on the same value,
      `defer rows.Close()` counting as closed, collector helpers recognized
      as checked/closed, test files skipped via `analysis.SkipTestFile`);
      verify `go test ./internal/rules/...`

## 2. P1 rules

- [x] 2.1 Implement `internal/rules/rowserrmissing` (severity High, Phase
      P1, default-on) per design.md D1: report when a manually iterated
      `pgx.Rows` value never has `Err()` called on it in the same function;
      tests: "Manual loop without rows.Err", "rows.Err is called",
      "Collector helpers are not flagged", "Rows from BatchResults"
      (negative cases in a `.go` fixture file with no `// want` directives);
      verify `go test ./internal/rules/rowserrmissing/...`
- [x] 2.2 Implement `internal/rules/rowsclosemissing` (severity High, Phase
      P1, default-on) per design.md D1-D3: report when a `pgx.Rows` value is
      never closed in the same function; tests: "Rows never closed",
      "Deferred Close", "Collector helpers are not flagged", "Rows from
      BatchResults" (negative cases in a `.go` fixture file with no
      `// want` directives); verify `go test
      ./internal/rules/rowsclosemissing/...`
- [x] 2.3 Implement `internal/rules/namedargsmix` (severity Medium, Phase
      P1, default-on) per design.md D4: report when constant SQL of a pgx
      query method call mixes `\$[0-9]+` and
      `@[A-Za-z_][A-Za-z0-9_]*` placeholders after `rulesutil.StripSQL`;
      tests: "Positional and named placeholders in one query", "Only
      positional placeholders", "Only named placeholders", "At-sign inside a
      string literal", "Non-constant SQL" (negative cases in a `.go` fixture
      file with no `// want` directives); verify `go test
      ./internal/rules/namedargsmix/...`

## 3. pgx-tx-pool-bypass extension

- [x] 3.1 Extend `internal/rules/txpoolbypass` per design.md D5: add
      `Begin`/`BeginTx` to `poolMethods`, treat `pgx.BeginFunc`/
      `pgx.BeginTxFunc` whose db argument is the same pool value as Begin
      calls, exclude `Begin` whose receiver is a `pgx.Tx` (savepoint
      pseudo-nesting), keep the pgx #2499 reference in the diagnostic;
      tests: "pool.Begin inside a transaction", "pgx.BeginFunc on the same
      pool inside a transaction", "tx.Begin (savepoint) is not flagged"
      (plus the existing "pool.Query inside a transaction" kept green);
      verify `go test ./internal/rules/txpoolbypass/...`

## 4. Integration and documentation

- [x] 4.1 Register the new rules with blank imports in
      `internal/rules/rules.go`; verify the registry lists
      `pgx-rows-err-missing`, `pgx-rows-close-missing`, and
      `pgx-namedargs-mix`
- [x] 4.2 Regenerate `docs/rules.md` (`UPDATE_DOCS=1 go test
      ./internal/registry/ -run TestDocsUpToDate`); verify the test passes
      without `UPDATE_DOCS` afterwards
- [x] 4.3 Add README/docs guidance recommending disabling sqlclosecheck for
      pgx code when `pgx-rows-close-missing` is enabled (the sqlclosecheck
      duplication scenario)
- [x] 4.4 Update the AGENTS.md "Do not duplicate" bullet: rowserrcheck and
      sqlclosecheck are superseded in the pgx domain (keep errcheck and
      txbypass)
- [x] 4.5 Final integration check: `go build ./...`, `go test ./...`,
      `golangci-lint run ./...`, and dogfooding `go run ./cmd/pgxlint ./...`;
      verify a green run

## 5. Follow-up

- [x] 5.1 Measure the false-positive rate of `pgx-rows-err-missing`,
      `pgx-rows-close-missing`, and `pgx-namedargs-mix` on the corpus of
      real open-source projects (`scripts/fetch-corpus.sh`,
      `scripts/measure-fp.sh`); record the results in
      `docs/corpus-calibration.md`
- [x] 5.2 Move any rule with an unacceptable false-positive rate to
      off-by-default, updating the `Off-by-default policy` requirement in
      the spec accordingly

## 6. Addendum (2026-12-07): rows ownership via call arguments

- [x] 6.1 Revise D8 semantics: `rulesutil.RowsEscapes` treats a rows value passed as a call argument as an ownership transfer (receiver positions excluded); verify `go build ./...`
- [x] 6.2 Track `pgx.Rows` function parameters (`rulesutil.RowsParams`) and report unclosed ones with a dedicated message; verify `go test ./internal/rules/rowsclosemissing/...`
- [x] 6.3 Update fixtures: the `sink(rows)` helper-pass positive becomes a negative; add a param positive (never closed) and param negatives (closed, collected, re-escaped); verify `go test`
- [x] 6.4 Update the rule Doc/FalsePositives and regenerate `docs/rules.md`; verify `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`
- [ ] 6.5 Corpus re-run: `pgx-rows-close-missing` 10 → 2 (true findings kept, no new param findings); corpus report updated

## Workflow

- Archive the change after review per the project process.
