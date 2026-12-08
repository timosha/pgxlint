# Design: suppress pgx-exec-in-loop on loop-varying receivers

## Context

`pgx-exec-in-loop` (`internal/rules/execinloop/execinloop.go`) flags
`Exec`/`Query`/`QueryRow` calls on concrete pgx receivers (`*pgxpool.Pool`,
`*pgx.Conn`, `*pgxpool.Conn`) inside `for`/`range` bodies without
Batch/CopyFrom and without retry backoff. Corpus measurement (32 repos,
2026-12-05): 36 findings, 31 of them manual-sharding fan-out where the
receiver varies per iteration. The rule has no notion of receiver identity
across iterations.

## Goals / Non-Goals

- Goals: stop reporting when the receiver depends on the loop iteration;
  keep reporting same-pool loops; keep the rule P1 (pure AST, no SSA
  dependency); report each call at most once.
- Non-Goals: poll/wait-loop exemption (the `time.Ticker` case measured on
  the corpus — separate follow-up), test-infrastructure handling, nolint
  directives (README guidance: suppression is configuration-level),
  receiver tracking through helper-function internals.

## Decisions

### D1: Loop-dependence = transitive identifier closure (AST), over the enclosing-loop stack

Traversal becomes a single pass per file maintaining a stack of enclosing
loops. For each loop an identifier set `L` is computed:

- base: non-`_` `range` key/value identifiers, identifiers declared by the
  `for` init statement (`:=`) and updated by the post statement (`i++`);
- closure: for every assignment (`=`, `:=`) lexically inside the loop body —
  including nested blocks, `if`/`for` header statements, and function
  literal bodies — if any RHS operand mentions an identifier from `L` (in
  selector bases, index expressions, or call arguments), the LHS identifiers
  join `L`; repeat to a fixpoint.

The union of `L` over all enclosing loops is used at the call site. A call
is exempt when its receiver expression mentions any identifier of that
union (descend into selector bases, index expressions and their indexes,
call arguments). The single pass also removes the latent double-reporting
of calls in nested loops that the current two-`Inspect` structure implies.

### D2: Invariance is decided per receiver expression, not per loop

Each reported call is checked independently: a loop body with two calls, one
on `r.db` (invariant) and one on `r.shards[k]` (varying), produces exactly
one diagnostic — for the invariant call only.

### D3: Aliases resolve transitively — the decoy case stays a finding

`shard := r.shards[shardID]; shard.Query(...)` inside the loop is still
reported: `shardID` is declared before the loop, so it is not in `L`, and
the assignment does not add `shard` to `L`. This shape exists twice on the
corpus (content-core `articles.go:980`, `:1022`) and is a true positive
(the same shard is re-queried every iteration). A shallow "identifier
assigned in the body" heuristic would silence them — rejected.

### D4: Helper placement and shape

`rulesutil.ReceiverDependsOnLoop(pass, recv ast.Expr, loops []ast.Node) bool`
— `loops` is the enclosing-loop stack (`*ast.ForStmt`/`*ast.RangeStmt`).
The dependence walk itself needs no `types.Info` (pure identifier/assignment
syntax); type resolution stays in the rule (`analysis.SelectorRecvType` +
`IsPgxPool/IsPgxConn/IsPgxPoolConn`) to scope the exemption to pgx exec
receivers.

### D5: Alternatives rejected

- SSA invariance analysis: moves the rule to P2 and loses robustness on
  packages that do not compile (SSA rules are skipped there — measured on
  the corpus, markup-backlog); overkill for the measured shapes.
- Docs-only false-positive note: leaves 86% of the corpus noise in place.
- Per-package config allowlist: too coarse for per-call semantics.

## Risks / Trade-offs

- Over-suppression: a receiver varying through a value not lexically
  derivable from loop variables (dependence hidden inside a helper function
  body, e.g. `r.poolFor(i)` internals) is still reported — accepted and
  documented as a false-positive class in the rule docs.
- Under-suppression is bounded by the transitive closure (D3); the decoy
  fixtures guard the regression.

## Migration Plan

No configuration or API migration: behavior change only. `docs/rules.md`
is regenerated (`UPDATE_DOCS=1 go test ./internal/registry/ -run
TestDocsUpToDate`); the rule's FalsePositives section gains the cross-shard
fan-out case.

## Open Questions

- OQ1 (resolved during corpus analysis): `for i := shardID; ...; i++` with
  receiver `r.shards[shardID]` — the counter `i` is in `L` but the receiver
  does not mention it; `shardID` is invariant, so the call is still reported
  (true positive). Covered by fixtures.
