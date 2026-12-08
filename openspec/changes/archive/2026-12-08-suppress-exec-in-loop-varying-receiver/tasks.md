# Tasks

## 1. Spec

- [x] 1.1 Delta for `lint-rules` written (requirement `pgx-exec-in-loop rule` modified: loop-invariant receiver semantics, scenarios "Loop-varying receiver is not flagged" and "Loop-invariant alias is still reported"); verify `openspec validate suppress-exec-in-loop-varying-receiver --strict` is clean

## 2. Implementation

- [x] 2.1 Add the loop-dependence helper (transitive loop-variable closure over the enclosing-loop stack) to `internal/rules/rulesutil`; verify `go build ./...`
- [x] 2.2 Rewire `execinloop.run` to a single pass with an enclosing-loop stack; skip reporting when the receiver of the `Exec`/`Query`/`QueryRow` call depends on any enclosing loop; verify `go build ./...`
- [x] 2.3 Extend the rule `Doc` and `Example.FalsePositives` with the cross-shard fan-out exemption; verify `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate` regenerates `docs/rules.md`

## 3. Tests

- [x] 3.1 Negative fixtures (no `// want` directives): receiver is a range value (`shard.Query`), a range-key index (`r.shards[k].Query`), a body alias from the counter (`shard := r.shards[i]; shard.Exec`), a cross-container index (`r.shards[cfgIdx[k]].Query`)
- [x] 3.2 Positive fixtures (`// want` directives): invariant `pool.Exec` in a loop (existing), invariant body alias `shard := r.shards[shardID]` (index declared before the loop), `for i := shardID; ...` counter unused in the receiver; verify `go test ./internal/rules/execinloop/...`
- [x] 3.3 Nested-loop fixtures: an inner-loop call whose receiver depends on the outer range key is not reported; an invariant-receiver call in nested loops is reported exactly once

## 4. Verification

- [x] 4.1 `go build ./...`, `go test ./...`, `golangci-lint run ./...` clean
- [x] 4.2 Corpus re-run over the 32-repository set: `pgx-exec-in-loop` findings 36 → 5 (3 true positives kept); corpus report regenerated
- [x] 4.3 `openspec validate --specs` clean after the delta is synced
