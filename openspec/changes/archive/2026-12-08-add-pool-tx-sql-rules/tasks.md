# Tasks

## 1. pgx-release-with-open-tx (P2)

- [x] 1.1 Implement `internal/rules/releasewithopentx`: SSA link from
      `pool.Acquire()`/`*pgxpool.Conn` origin to `Release()` call sites;
      transactions begun from the linked value (`Begin`/`BeginTx`); report
      when no `Commit`/`Rollback` of the linked tx precedes the release on
      the path; LIFO defer ordering; `Hijack()` suppression. Verify:
      `go test ./internal/rules/releasewithopentx/...`
- [x] 1.2 Fixtures in `testdata/src`: positive (release before commit; early
      return; unsafe defer order) and negative (safe defer order;
      commit-then-release; Hijack; tx from another value) cases with
      `// want` directives, one case per spec scenario. Verify: the package
      test run from 1.1 passes with no untracked diagnostics.

## 2. pgx-pool-conn-close (P2)

- [x] 2.1 Implement `internal/rules/poolconnclose`: report `Close()` on
      `.Conn()` of an Acquire-linked value; suppress after `Hijack()`; never
      flag `pgx.Connect`-origin connections. Verify:
      `go test ./internal/rules/poolconnclose/...`
- [x] 2.2 Fixtures: positive (`c.Conn().Close()` on a pooled conn) and
      negative (`Release()`, Hijacked close, standalone conn close),
      one case per spec scenario.

## 3. pgx-sql-concat (P1)

- [x] 3.1 Implement `internal/rules/sqlconcat`: flag `fmt.Sprintf`/`+` built
      SQL arguments (non-constant operand) of `Exec`/`Query`/`QueryRow`/
      `SendBatch` when the base string contains an SQL keyword;
      `pgx.Identifier{}.Sanitize()` results trusted; constant SQL skipped.
      Verify: `go test ./internal/rules/sqlconcat/...`
- [x] 3.2 Fixtures: positive (Sprintf with keyword; `+` concat) and negative
      (constant SQL; no-keyword format string; Sanitize operand), one case
      per spec scenario.

## 4. pgx-pool-close-missing (P1)

- [x] 4.1 Implement `internal/rules/poolclosemissing` mirroring
      `poolstatmetrics`: package-level pool creation vs. any `Close()` call.
      Verify: `go test ./internal/rules/poolclosemissing/...`
- [x] 4.2 Fixtures: pool never closed (reported only when the rule is
      enabled) and pool closed via `defer` (not flagged).

## 5. pgx-sendbatch-in-loop (P1)

- [x] 5.1 Implement `internal/rules/sendbatchinloop`: `SendBatch` call inside
      a `for` body on pool/conn/tx receivers; single `SendBatch` after the
      loop not flagged. Verify: `go test ./internal/rules/sendbatchinloop/...`
- [x] 5.2 Fixtures: positive (SendBatch in loop; on tx) and negative
      (queue-in-loop, SendBatch after loop).

## 6. pgx-waitfornotification-hold (P2)

- [x] 6.1 Implement `internal/rules/waitfornotificationhold`:
      `WaitForNotification` on an Acquire-linked value or `*pgxpool.Conn`
      receiver; `pgx.Connect` origin and `Hijack()` exempt. Verify:
      `go test ./internal/rules/waitfornotificationhold/...`
- [x] 6.2 Fixtures: positive (pooled conn) and negative (dedicated conn,
      Hijacked conn), one case per spec scenario.

## 7. pgx-exec-in-loop extension

- [x] 7.1 Extend the receiver-type guard in `internal/rules/execinloop` with
      `rulesutil.IsPgxTxInterface`; add fixtures: `tx.QueryRow(...).Scan(...)`
      and `tx.Exec` inside a loop (reported), loop-varying receiver (not
      reported). Verify: `go test ./internal/rules/execinloop/...`

## 8. Registry, flags, docs

- [x] 8.1 Add blank imports to `internal/rules/rules.go` with family
      adjacency (design D10); confirm `-pgx-release-with-open-tx`,
      `-pgx-pool-conn-close`, `-pgx-sql-concat`, `-pgx-pool-close-missing`,
      `-pgx-sendbatch-in-loop`, `-pgx-waitfornotification-hold` flags appear
      in the standalone driver `-h` output. Verify:
      `go build ./...` and the driver help smoke check.
- [x] 8.2 Regenerate `docs/rules.md`:
      `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`;
      update the README rule list and the `docs/corpus-calibration.md`
      decision column. Verify: `go test ./...` passes.

## 9. Corpus false-positive measurement

- [x] 9.1 Run `scripts/fetch-corpus.sh` and `scripts/measure-fp.sh` for
      `pgx-release-with-open-tx` and `pgx-pool-conn-close`; record the rates
      in `docs/corpus-calibration.md`; move a rule to off-by-default (rule
      package + `Off-by-default policy` delta update) if its rate is
      unacceptable. Verify: rates recorded; default set matches the policy
      requirement.

## 10. Validation

- [x] 10.1 `openspec validate "add-pool-tx-sql-rules" --strict`,
      `openspec validate --specs`, `go build ./...`, `go test ./...`,
      `golangci-lint run ./...`; dogfood the new build on the repository
      itself.
