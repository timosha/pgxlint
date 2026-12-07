# Tasks

## 1. Spec

- [x] 1.1 Delta spec for `lint-rules` (MODIFIED `pgx-missing-rollback rule`,
      `pgx-external-call-in-tx rule`, `pgx-pgerror-code rule`,
      `pgx-pool-config rule`, `Off-by-default policy`; REMOVED
      `pgx-rollback-no-defer rule`); validate with
      `openspec validate "recalibrate-rule-catalog" --strict`

## 2. Rule merge

- [x] 2.1 Move the branch-without-defer detection from
      `internal/rules/rollbacknodefer` into `internal/rules/missingrollback`
      (single High diagnostic, one message covering both shapes); port the
      positive and negative fixtures with `// want` directives; delete
      `internal/rules/rollbacknodefer` and its blank import in
      `internal/rules/rules.go`; verify `go test ./internal/rules/...`
- [x] 2.2 Verify configuration behavior for a reference to the removed rule
      ID (`-pgx-rollback-no-defer=false` → hard error "flag provided but not
      defined"; golangci settings silently ignore stale IDs —
      `Config.UnknownRuleIDs` is unwired) and document the
      migration in README

## 3. Severity and default-set changes

- [x] 3.1 `internal/rules/externalcallintx`: severity Info → Medium; update
      the rule tests; verify `go test ./internal/rules/externalcallintx/...`
- [x] 3.2 `internal/rules/pgerrorcode`: severity Medium → Info and
      `OffByDefault: true`; rewrite the on-by-default test assertion into an
      off-by-default one; verify `go test ./internal/rules/pgerrorcode/...`
- [x] 3.3 `internal/rules/poolconfig`: `OffByDefault: true`; add an
      off-by-default test; verify `go test ./internal/rules/poolconfig/...`

## 4. Docs

- [x] 4.1 Registry order in `internal/rules/rules.go`: adjacency pairs
      `pgx-sql-errnorows`+`pgx-error-is-check` and
      `pgx-queryrow-scan-err`+`pgx-rows-err-missing` (`pgx-rows-close-missing`
      stays right after `pgx-rows-err-missing`) — implemented as an explicit
      `ruleOrder` in `internal/analysis/docs.go` because the docs order did
      not follow blank-import order (package init order displaced rules)
- [x] 4.2 Regenerate `docs/rules.md`:
      `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`
- [x] 4.3 Update the decision column of `docs/corpus-calibration.md`
      (pool-config → off-by-default, pgerror-code → off-by-default, the
      rollback-no-defer row merged into missing-rollback) and the README rule
      list

## 5. Validation

- [x] 5.1 `openspec validate "recalibrate-rule-catalog" --strict`,
      `openspec validate --specs`, `go build ./...`, `go test ./...`,
      `golangci-lint run ./...`
