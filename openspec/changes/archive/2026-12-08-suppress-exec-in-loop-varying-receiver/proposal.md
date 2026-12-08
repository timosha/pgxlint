# Proposal: suppress pgx-exec-in-loop on loop-varying receivers

## Why

The corpus run over 32 internal repositories (2026-12-05) measured the
`pgx-exec-in-loop` false-positive rate: 31 of 36 findings (86%) are
cross-shard fan-out patterns where the receiver changes every iteration
(`for k, v := range sharded { r.shards[k].Query(ctx, ...) }`,
`for _, shard := range r.shards { shard.Exec(...) }`). These are legitimate
manual-sharding idioms: each iteration queries a different `*pgxpool.Pool`,
so `pgx.Batch`/`CopyFrom` cannot merge the calls. One finding was confirmed
by the repository owner as a false positive (wibe/content-core,
`pkg/repository/articles/articles.go:818`). The rule currently ignores
receiver identity entirely, so it penalizes the dominant sharding idiom of
the corpus.

## What Changes

- `pgx-exec-in-loop` reports only when the receiver of the `Exec`/`Query`/
  `QueryRow` call is loop-invariant: the receiver expression does not depend
  on the loop variables (the `range` key/value or the `for` counter), directly
  or through assignments performed inside the loop body.
- A transitive loop-dependence check (pure AST, the rule stays P1) is added
  to `internal/rules/rulesutil` and used by the rule. Loop-invariant local
  aliases (`shard := r.shards[shardID]` with `shardID` declared before the
  loop) are still reported — a naive "assigned in body" heuristic would
  silence three true positives measured on the corpus.
- Expected corpus effect: 36 → 5 `pgx-exec-in-loop` findings (3 true
  positives kept; the 2 remaining findings belong to unrelated
  false-positive classes — poll loops and test-infra truncates — out of
  scope for this change).

## Impact

- Affected specs: `lint-rules` (requirement `pgx-exec-in-loop rule` modified).
- Affected code: `internal/rules/execinloop` (receiver check, single-pass
  loop-stack traversal), `internal/rules/rulesutil` (new helper), rule
  fixtures, `docs/rules.md` (regenerated).
- No configuration flags change; the rule stays in the default set and P1.
