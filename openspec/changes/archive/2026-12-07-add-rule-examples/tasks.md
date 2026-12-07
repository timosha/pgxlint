# Tasks

## 1. Link the orphaned rule

- [x] 1.1 Add the `pgx-acquire-release` blank import to
      `internal/rules/rules.go`; verify `go test ./internal/registry/` lists
      the rule and `TestDocsUpToDate` now reports a (temporary) drift.

## 2. Example metadata in the registry

- [x] 2.1 Add `RuleExample` (Bad, Diag, Good, FalsePositives) and the
      `Example *RuleExample` field to `internal/analysis/rule.go`; extend
      `ValidateRule` to reject nil or incomplete records; unit-test the
      validation cases (missing record, missing part, complete record).
- [x] 2.2 Extend `RenderRulesMarkdown` in `internal/analysis/docs.go`: rule
      table cells link to `#pgx-<id>` anchors; per-rule example sections
      (bad snippet, Diagnostic, good snippet, False positives) under the
      phase headings; panic on a snippet containing a code fence; extend the
      renderer test.

## 3. Populate examples

- [x] 3.1 P1 rules (19): add the example record to each rule package
      (beginfunchint, beginnerunchecked, conninservice, errorischeck,
      execinloop, missingrollback, namedargsmix, placeholdercount, poolconfig,
      queryrowscanerr, rollbacknodefer, rowsclosemissing, rowserrmissing,
      rowtomissing, sqlerrnorows, stdlibimport, tracermissing, v4import,
      poolstatmetrics); snippets follow the fixtures, Diag matches the
      report call, FalsePositives from the lint-rules spec; verify
      `go test ./internal/rules/...`.
- [x] 3.2 P2 rules (6): the same for acquirerelease, batchclose,
      externalcallintx, pgerrorcode, txpoolbypass, txuseafterclose; verify
      `go test ./internal/rules/...`.

## 4. Regeneration and docs

- [x] 4.1 Regenerate `docs/rules.md` (`UPDATE_DOCS=1 go test
      ./internal/registry/ -run TestDocsUpToDate`); verify the test passes
      without `UPDATE_DOCS` afterwards and the acquire-release section
      appeared.
- [x] 4.2 Update the README rule-catalog paragraph to mention per-rule
      examples.

## 5. Verification

- [x] 5.1 `go build ./...`, `go test ./...`, `golangci-lint run ./...`;
      dogfooding `go run ./cmd/pgxlint ./...`.
- [x] 5.2 `openspec validate "add-rule-examples" --strict` and
      `openspec validate --specs` with zero warnings.

## Workflow follow-up

- Archive the change after review per the project process (the older
  `extend-lint-rule-catalog` change is complete but unarchived — not part of
  this change).
