# Tasks

## 1. Spec

- [x] 1.1 Deltas: `analyzer-core` (MODIFIED `golangci-lint integration`),
      `lint-rules` (MODIFIED `pgx-stdlib-import rule`); validate with
      `openspec validate "plugin-skip-tests-setting" --strict`

## 2. Plugin settings

- [x] 2.1 `plugin/plugin.go`: `SkipTests *bool` (JSON `skip-tests`) in the
      settings struct + copy into `Config.SkipTests` in `toConfig`; tests:
      round-trip with `skip-tests`, default parity (omitted →
      `SkipTestsEnabled()` is true), decode through `newPlugin`; verify
      `go test ./plugin/...`
- [x] 2.2 `.custom-gcl.yml`: `skip-tests: true` in the commented settings
      example; move the compatibility matrix row's pgxlint tag to v0.5.1

## 3. stdlib-import fix

- [x] 3.1 `internal/rules/stdlibimport`: honor `analysis.SkipTestFile` in the
      `sql.Open` scan (blank-import suppression stays package-wide); fixture:
      `sql.Open` only in a `_test.go` file → not flagged; update the rule
      metadata FP text (the known-limitation note); verify
      `go test ./internal/rules/stdlibimport/...`

## 4. Docs

- [x] 4.1 Regenerate `docs/rules.md`
      (`UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`);
      confirm the stdlib-import limitation note is gone; check the README
      plugin example now matches the schema (edit only if a comment is off)

## 5. Validation

- [ ] 5.1 `openspec validate --specs`, `go build ./...`, `go test ./...`,
      `golangci-lint run ./...`
