# Design

## Context

The rule targets a documented pgx invariant: `Conn` (and, by delegation, `Tx`) must
not be shared across goroutines. The research below is verified against local
sources; no implementation exists yet — this change starts with a decision gate
(tasks.md §1) before any code is written.

### Research findings (verified against local sources)

pgx v5 (the local pgx v5 checkout):

- `pgx.Conn` doc comment, `conn.go:66-67`: "Conn is a PostgreSQL connection handle.
  It is not safe for concurrent usage. Use a connection pool to manage access to
  multiple database connections from multiple goroutines."
- `pgconn.PgConn` doc comment, `pgconn/pgconn.go:77`: "PgConn is a low-level
  PostgreSQL connection handle. It is not safe for concurrent usage."
- `pgx.Tx` (`tx.go:153-162`): no comment mentions concurrency; the interface is
  unsafe by construction because every `dbTx` method delegates to the underlying
  `*Conn` (`Tx.Conn() *Conn`, `tx.go:187-188`). The rule's justification for `Tx`
  therefore cites `conn.go:66` plus the delegation.
- The pgx README and docs contain no statement about goroutines and `Conn`/`Tx`
  (verified negative).

go/ssa (`golang.org/x/tools@v0.52.0`, `go/ssa/ssa.go`):

- `*ssa.Go` (ssa.go:1247-1263): "creates a new goroutine and calls the specified
  function within it"; carries `Go.Call CallCommon`.
- `*ssa.Send` (ssa.go:1290-1301): channel send (`Chan`, `X`).
- `*ssa.MakeClosure` (ssa.go:795-811): `Fn` plus
  `Bindings []Value // values for each free variable in Fn.FreeVars`.
- `FreeVar` (ssa.go:427-451), `Function.FreeVars` (ssa.go:363),
  `Function.AnonFuncs` (ssa.go:367).
- `Value.Referrers()` (ssa.go:148-161) — the primitive for "who else uses this
  value".
- `*ssa.Defer` is a distinct instruction type, so deferred closures (which run on
  the parent goroutine) are naturally excluded by anchoring on `*ssa.Go`.

Scratch-fixture SSA dump (x/tools v0.52.0, Go 1.27.4, `ssa.NaiveForm`,
2026-12-02; the program and its output lived outside the repository):

- Static call: in `go conn.Ping(ctx)` with a concrete `*Conn` receiver,
  `Go.Call.Common().Value` is the method's `*ssa.Function` and the receiver is
  `Common().Args[0]` (a load of the variable). Invoke: with an interface
  receiver (`Tx`), `Common().IsInvoke()` is true, `Common().Value` is the
  receiver and `Args` does not include it.
- A method value cannot follow `go` directly: `go conn.Ping` does not compile
  ("expression in go must be function call"). The real form
  `f := conn.Close; go f()` builds a `MakeClosure` of a synthetic bound-method
  wrapper (`Close$bound`: no `Syntax()`, no `Parent()`, absent from
  `fn.AnonFuncs`), stores it into a func-typed variable, and the `go` loads that
  variable; the pgx value is not an operand of the `go` instruction.
- Parameters and locals are uniformly represented as `*ssa.Alloc` slots in this
  version (every parameter is spilled: `*t0 = conn`), so the tracking root is
  always an `Alloc`, including for interface-typed `pgx.Tx`; no
  `MakeInterface`/`ChangeInterface` appears between a variable and its uses.
  Parent-side uses of a slot are `*ssa.UnOp` loads, `*ssa.Store` stores, and
  the `*ssa.MakeClosure` that binds the slot.
- A variable declared inside a loop body is an `Alloc` in the loop body block:
  each iteration creates a new instance (`for ... { c := acquire(); go func() {
  c.Exec(ctx) }() }` gives each goroutine its own `c`). A closure capturing a
  slot declared outside the loop has no parent-side load at all; the only
  re-executed referrer is the `MakeClosure`.
- `defer conn.Close(ctx)` is a `*ssa.Defer` in the block where it is written;
  its receiver load precedes the instruction, so a defer written before the
  `go` is not "after" it even though it runs at return.
- API notes for v0.52.0: `Value.Referrers()` returns `*[]Instruction` (may be
  nil); `MakeClosure.Fn` is typed `ssa.Value` (assert to `*ssa.Function`);
  `ssa.Package` exposes `Members`/`Func` and has no `Functions` method, so
  closures are reached through `fn.AnonFuncs`.

Precedent: `go/analysis/passes/loopclosure/loopclosure.go` (x/tools v0.52.0) is the
closest existing analyzer for "value captured by an async body" — AST-only, detects
loop variables captured by `go`/`defer` func literals and errgroup `g.Go` (goInvoke,
loopclosure.go:216-230, via `typesinternal.IsMethodNamed`); it only checks the last
statement of the loop body because "it's hard to prove `go` isn't followed by wait"
(loopclosure.go:84-96, 155-202). No linter exists for pgx Conn/Tx goroutine safety
(empty niche).

pgxlint internals:

- `internal/ssainfra/ssainfra.go`: P2 rules declare `Requires: ssainfra.Analyzer`
  and no-op when `ssainfra.Pkg(pass) == nil`.
- The tx-interval logic is private to
  `internal/rules/txpoolbypass/txpoolbypass.go` (`checkFunc` :71, dominance helpers
  `dominates` :275, `dominatedByAny` :285, `blockOf` :266, `sameValue` :296);
  `rulesutil.BeginTxs` is shared, and `internal/rules/acquirerelease` already
  duplicates the pattern.
- Type predicates: `analysis.IsPgxConn` (`internal/analysis/pgxapi.go:81`,
  `*pgx.Conn`), `IsPgxTx` (:75, the `pgx.Tx` interface), `IsPgxPoolConn` (:84,
  `*pgxpool.Conn`).
- Off-by-default P2 rule shape: `OffByDefault: true` in the `analysis.Rule` (as
  `internal/rules/rowtomissing/rowtomissing.go:20`); enablement behavior is pinned
  by the "A speculative rule is disabled" / "Explicit enablement" tests
  (`TestOffByDefaultPolicy`, `internal/core/core_test.go`;
  `internal/analysis/config.go:111`).

## Goals

- Detect the core bug: a `*pgx.Conn`, `*pgxpool.Conn`, or `pgx.Tx` value used by a
  goroutine while the parent goroutine also uses it, anchored on `go` statements.
- Keep the false-positive rate tolerable via a parent-use refinement (a sequential
  handoff must not be flagged).
- Ship as an off-by-default Info rule only after a measured go/no-go gate.

## Non-Goals

- errgroup-style goroutines: `g.Go(func(){ use(tx) })` is a Call, not an `*ssa.Go`.
- Indirect escape through struct fields, slices, or maps (no taint across Stores).
- Cross-package dataflow (analyzers run per package).
- `pgconn.PgConn` and `pgxpool.Pool` (the pool is safe for concurrent use).
- Any severity upgrade before corpus false-positive measurement.

## Decisions

### D1. Detection anchor: `*ssa.Go` instructions only

Enumerate `fn.AnonFuncs` recursively and every `*ssa.Go` instruction. Never anchor
on `*ssa.Defer` (deferred closures run on the parent goroutine — false-positive row
7 is excluded by construction). Three escape paths, typed with `analysis.IsPgxConn`
/ `IsPgxPoolConn` / `IsPgxTx`:

- (a) `MakeClosure.Bindings[i]` whose `Fn.FreeVars[i]` is used inside the goroutine
  body (the value is a free variable captured by the function literal);
- (b) `Go.Call.Common().Args` (argument of the call, e.g. `go worker(conn)`);
- (c) the receiver of the called method, e.g. `go conn.Ping(ctx)`:
  `Go.Call.Common().Args[0]` for a static call (concrete `*pgx.Conn` or
  `*pgxpool.Conn`) and `Go.Call.Common().Value` when `Common().IsInvoke()` is
  true (interface `pgx.Tx`).

  Method values are not a `go` operand (see D3): `go conn.Ping` does not
  compile, and `f := conn.Ping; go f()` passes the connection through a
  func-typed variable.

### D2. Parent-use refinement

Report only when the tracked slot has a use in the parent function that may
run after the spawn. A use is any referrer of the `Alloc`: a load
(`*ssa.UnOp`), a store (`*ssa.Store`, including re-assignment), or the
`*ssa.MakeClosure` that binds the slot (it is re-executed on every loop
iteration, so each iteration hands the same slot to a new goroutine).

"May run after the spawn" is CFG reachability from the `go` instruction, not
dominance or linear block order:

- a use in the `go` block at an instruction index greater than the `go`; or
- a use in a block reachable from the `go` block's successors, unless that
  block is the block of the `Alloc` itself: reaching it from the `go` means
  going around a loop and re-executing the `Alloc`, so the use refers to the
  next instance of the variable, not to the captured one.

Dominance and block order miss the loop forms: in
`for ... { go use(conn, item) }` the parent's load sits before the `go` in the
same block and only the back edge makes it later. The `Alloc` exclusion keeps
`for ... { c := acquire(); go func() { c.Exec(ctx) }() }` (one connection per
goroutine) silent, while a closure capturing a slot declared outside the loop
is reported through its `MakeClosure`. With two spawns sharing one value the
report lands on the first `go` statement (the second spawn's `MakeClosure` or
load is a later use of the slot).

The tracking root is the `Alloc`: a binding is the slot itself, an argument or
a static-call receiver is a load of it (`UnOp.X`), and an invoke receiver is a
load too.

> Prototype note (2026-12-09): under the SSA form the real `buildssa` analyzer
> produces, a plain local is a lifted register value, not an `Alloc` slot — the
> root model above holds only for `ssa.NaiveForm`. See
> "Prototype result (2026-12-09)" below for the verified adjustment.

### D3. Out of scope in v1

- errgroup `g.Go`: a Call, not a `*ssa.Go`; v2 candidate via the loopclosure
  `goInvoke` precedent.
- Method values (`f := conn.Ping; go f()`): the connection reaches the
  goroutine through a func-typed variable (a `Store`), i.e. indirect escape;
  missed in v1, v2 candidate (one hop: a func-typed slot whose only stores are
  `MakeClosure`s with a pgx-typed binding).
- `ssa.Send` channel handoff — decision: v1 never reports a Send by itself. A Send
  participates only insofar as the same value also reaches a `*ssa.Go` (then the
  normal parent-use check applies). Rationale: a Send whose value the parent stops
  using is a legitimate sequential handoff.
- Indirect escape through struct fields/slices and cross-package spawns (missed,
  documented limitation).

### D4. Severity Info, off-by-default

All five existing off-by-default rules are Info; a speculative heuristic joins that
set (`OffByDefault: true`, `Phase: P2`). Revisit severity only after corpus
false-positive measurement (`scripts/fetch-corpus.sh`, `scripts/measure-fp.sh`).

### D5. Infrastructure

Hoist the tx-interval primitives (`dominates`, `dominatedByAny`, `blockOf`,
`sameValue`) from `internal/rules/txpoolbypass` into `internal/rules/rulesutil` —
`acquirerelease` already duplicates them and this rule needs block-order reasoning.
The rule lives in `internal/rules/connconcurrency`, requires `ssainfra.Analyzer`,
and no-ops when `ssainfra.Pkg(pass) == nil`.

Cross-change dependency: the active change `extend-lint-rule-catalog` also
edits `internal/rules/txpoolbypass/txpoolbypass.go` (Begin detection) and adds
helpers to `internal/rules/rulesutil` (uncommitted work in the tree at the time
of writing). Task 2.1 is applied on top of that version of the file; archive
this change after `extend-lint-rule-catalog`.

### D6. Decision gate

Before implementation, the research tasks in tasks.md (§1) must confirm:

- (a) the parent-use refinement is implementable with `Referrers()` on SSA values
  of interface type `pgx.Tx` (interface values may arrive via `MakeInterface` /
  `ChangeInterface` — `sameValue` unwrapping); Status (2026-12-02): the fixture
  dump confirms the slot representation for interface-typed `pgx.Tx`; what
  remains for task 1.1 is the reachability walk with the `Alloc` exclusion (D2).
- (b) an estimated false-positive rate on the corpus, documented.

Measurement tooling: `scripts/measure-fp.sh` runs the standalone driver with no
flags on the three corpus repositories (`riverqueue/river`, `pressly/goose`,
`jackc/pgx`) and only counts raw reports per rule; false positives are labelled
by hand in `docs/corpus-calibration.md`. An off-by-default rule is therefore
never exercised by the script as it is: task 1.2 first teaches the script to
pass extra driver flags (`-pgx-conn-concurrency=true`), and every report of the
prototype is labelled manually.

If (b) is unacceptable even for an off-by-default rule, the change is abandoned and
the spec delta is dropped.

### D7. Synchronization recognition (v2)

A parent-side use that is only reachable after a synchronization point is a
false positive (`go f(conn); wg.Wait(); conn.Exec(ctx)` is correct), but
synchronization is more than `wg.Wait()`: a done-channel receive is equally
common. v1 documents the false positive (inventory row 12); v2 suppresses it.
The SSA anchors:

- `<-ch` is `*ssa.UnOp{Op: token.ARROW}`, `ch <- v` is `*ssa.Send`,
  `close(ch)` is a `*ssa.Call` on the `close` builtin, `select` is
  `*ssa.Select`; `.Wait()` is a call whose receiver is `*sync.WaitGroup` or
  `*errgroup.Group` (to confirm on the fixture during implementation).

Suppression is two-sided. A receive `<-done` suppresses only when both hold:

- the receive in the parent is unconditional (a plain `UnOp`, not a
  `*ssa.Select` arm) and lies on every CFG path from the `go` to the use;
- in the goroutine body, no use of the tracked slot is reachable after the
  `close(done)` / `done <- ...` that feeds the receive — the same "after"
  criterion of D2 applied inside the closure. A ready-signal goroutine
  (`ready <- struct{}{}` first, uses of `conn` afterwards) does not suppress.

Traps and scope:

- the channel must be tied to the spawned goroutine by slot identity (a shared
  `Alloc` through a `FreeVar`); a channel passed as an argument
  (`go worker(conn, done)`) is not suppressed in v2 (documented);
- a parent-side send (`ch <- struct{}{}`) is a start signal, not a completion
  signal: it never suppresses;
- `time.Sleep` / `<-time.After` are weak waits: they never suppress;
- `wg.Wait()` suppresses only when the goroutine body calls `.Done()` on the
  same `WaitGroup` slot (deferred or not);
- suppression covers parent-side uses only. Two spawns sharing one value stay
  reported: the goroutines share the connection between themselves, and a
  parent-side wait does not fix that.

## False-positive inventory

| # | Pattern | Verdict | Flagged by v1? | Handling |
|---|---------|---------|----------------|----------|
| 1 | Sequential channel handoff (parent sends conn to a worker and never touches it after) | FP under a naive "escapes" heuristic | No | `Referrers()` shows no parent-side use after the spawn (D2) |
| 2 | `go func(){ ...; conn.Release() }()` sole-user goroutine | FP | No | Same parent-use refinement (D2) |
| 3 | errgroup `g.Go(func(){ use(tx) })` | Out of scope (a Call, not an `*ssa.Go`) | No (missed) | Documented; v2 candidate via the loopclosure `goInvoke` precedent |
| 4 | Parent uses the value only before the `go` statement | FP under naive capture matching | No | Dominance/block-order of referrers vs the Go instruction position (D2) |
| 5 | `for ... { go use(conn, item) }` | True positive (core bug) | Yes | Reported: the load is reachable from the `go` through the back edge (D2) |
| 6 | Goroutine calls a Tx method while the parent is mid-transaction | True positive | Yes | Reported |
| 7 | `defer func(){ tx.Rollback(ctx) }()` | Must not flag | No | Excluded: the anchor is `*ssa.Go` only (D1) |
| 8 | `go conn.Close(ctx)` / `go conn.Ping(ctx)` (method call or method value) | True positive | Yes | Receiver arrives via `Go.Call.Common()`, not a closure binding — both paths handled (D1 b/c) |
| 9 | Conn stored in a struct/slice read by the goroutine | Missed (no taint across Stores) | No (missed) | Documented limitation (D3) |
| 10 | Helper that spawns the goroutine | Reported inside the helper (same-package bodies only) | Yes, in-helper | Acceptable; documented (analyzers run per package) |
| 11 | `for ... { c := acquire(); go func() { c.Exec(ctx) }() }` (a slot declared inside the loop, one connection per goroutine) | Legitimate | No | The `Alloc` is in the loop block; reaching it from the `go` re-executes it, so the use belongs to the next instance (D2) |
| 12 | Parent uses the value only after a synchronization point (`go f(conn); wg.Wait(); conn.Exec(ctx)`) | FP: no race | Yes | Documented; v2 suppression per D7 (WaitGroup `Wait`, done-channel receive) |
| 13 | Same `go` site re-executed in a loop with a handshake (`go f(conn); <-done`) | FP: sequential by synchronization | Yes | Documented: synchronization is not recognized in v1 |
| 14 | `defer conn.Close(ctx)` written before the `go` | True positive (close at return races with the goroutine) | No (missed) | Documented: the `*ssa.Defer` precedes the `go`; its load is not a later use |
| 15 | `f := conn.Ping; go f()` (method value) | True positive | No (missed) | Indirect escape through a func-typed variable (D3) |
| 16 | Two `go` statements sharing one value, parent silent afterwards | True positive | Yes, at the first `go` | The second spawn's `MakeClosure`/load is a later use of the slot (D2) |

## Prototype result (2026-12-09)

Task 1.1 (prototype branch `prototype/conn-concurrency`, commit `4632c93`): a
working prototype of the rule lives in `internal/rules/connconcurrency`
(stable ID `pgx-conn-concurrency`, severity Info, Phase P2, `OffByDefault: true`,
`Requires: ssainfra.Analyzer`, no-op when `ssainfra.Pkg(pass) == nil`), anchored
on `*ssa.Go` instructions per D1 with the D2 parent-use refinement. Reachability
helpers are local copies inside the package (hoisting into `rulesutil` stays
task 2.1). The standalone driver accepts `-pgx-conn-concurrency=true` with **no
`routeargs.go` change**: per-rule flags are registered with `flag.BoolVar` and
`RouteArgs` already knows every rule ID.

Verified on a scratch fixture outside the repository
(`.../T/opencode/connconcurrency-probe/`), a module importing
`github.com/jackc/pgx/v5` v5.13.0 for real type identification, analyzed with
the standalone driver built from `cmd/pgxlint`:

| # | Behavior | Verdict |
|---|----------|---------|
| 1 | `go conn.Ping(ctx)` — static receiver in `Common().Args[0]`, parent uses `conn` after | reported, "Method call started as a goroutine" |
| 2 | `go tx.Exec(ctx)` — interface invoke, receiver in `Common().Value`, `pgx.Tx` tracked, loads only | reported, "Method call started as a goroutine" |
| 3 | Loop form `go use(conn, item)` — arg path, slot declared outside the loop | reported, "Conn captured by a goroutine" |
| 4 | Closure capturing a slot declared outside the loop, re-spawned each iteration | reported (via the `MakeClosure` referrer), "Conn captured by a goroutine" |
| 5 | Two `go` statements sharing one value | exactly one report, at the first `go` |
| 6 | Sequential handoff (`go worker(conn)`, no later use) | silent |
| 7 | Slot declared inside the loop body (`for { c := acquire(); go func(){ c.Exec(ctx) }() }`) | silent (D2 `Alloc` exclusion) |
| 8 | Defer-based usage written before the `go` | silent |

Extra false-positive-inventory spot checks: row 12 (`go f(conn); wg.Wait();
conn.Exec(ctx)`) **is reported** — the documented v1 false positive
(synchronization is not recognized until D7/v2); row 15 (`f := conn.Ping;
go f(ctx)`) stays silent — the D3 method-value miss; a `pgx.Tx` passed as a
`go`-call argument with a later parent use is reported (D1 path b).

### Deviation from D2: lifting, not NaiveForm

The D2 model ("the tracking root is always an `Alloc`") was derived from the
`ssa.NaiveForm` fixture dump of 2026-12-02. The real prototype environment
differs: the `buildssa` analyzer builds SSA with `ssa.BuilderMode(0)`, i.e.
**lifting enabled**. Verified on the fixture (2026-12-09):

- a plain local (including an interface `pgx.Tx` from `pool.Begin`) is lifted
  to a register value (`*ssa.Extract` of the call result, a parameter value, a
  phi) — there is no `Alloc` and no `UnOp` load;
- only closure-captured variables and spilled parameters keep an `Alloc` slot
  (a captured variable's address escapes into the `MakeClosure`);
- interface `pgx.Tx` values still need no `MakeInterface`/`ChangeInterface`
  unwrapping in either shape.

The prototype therefore generalizes D2 without changing its semantics:

- `trackedRoot` maps a `go` operand to its root: an `UnOp` load of a tracked
  slot maps to the `Alloc` (so the parent's other loads, stores and the
  `MakeClosure` binding share one root); any other value of tracked type
  (`*pgx.Conn`, `*pgxpool.Conn`, `pgx.Tx`) is its own root;
- `parentUseAfter` keeps the D2 criterion "a referrer that may run after the
  spawn" (use in the `go` block at a later instruction index, or in a block
  reachable from the `go` block's successors), excluding the block that
  **defines the root** (for an `Alloc`: its block; for a lifted value: the
  defining instruction's block) — reaching it means a loop back-edge, so the
  use belongs to the next instance of the variable. For an `Alloc` root only
  the D2 use shapes count (`UnOp` loads, `Store`, the binding `MakeClosure`);
  for a lifted root every referrer is a consumer of the value (call, `go`,
  `defer`, interface conversion, phi).

Loop semantics are preserved: `for { go worker(conn) }` with `conn` declared
outside reports (the `go` re-executes on the back edge with the same value),
while a root defined inside the loop body stays silent. `routeargs.go` needed
no change (see above).

Refinement (2026-12-09, implementation): a referrer reached from the `go`
statement only through the block that defines the root is excluded as well —
the definition re-executes first on every such path, so the use belongs to
the next instance of the variable. This keeps
`for { c := acquire(); if err != nil { continue }; go func() { c.Exec(ctx) }() }`
silent when an intervening branch splits the allocation and the `go` into
different blocks (the loop back edge would otherwise reach the `go` block
itself and resurface the binding `MakeClosure` as a "later use").

## Corpus measurement (2026-12-09)

Task 1.2 (same branch). Setup: `scripts/measure-fp.sh` now passes trailing
arguments through to the standalone driver (`EXTRA_FLAGS`), so an off-by-default
rule can be exercised with `-pgx-conn-concurrency=true`; the default invocation
with no extra flags is byte-for-byte the previous behavior. The three corpus
repositories (`riverqueue/river`, `pressly/goose`, `jackc/pgx`) were
shallow-cloned with the same commands `fetch-corpus.sh` uses into an external
corpus directory (the script itself has no per-repo filter and clones 13
projects; the gate scope is these three). The report was written outside the
repository, so `git status` stays clean.

Results of `measure-fp.sh <corpus> <report> -pgx-conn-concurrency=true`:

| Repo | pgx-conn-concurrency reports | Baseline reports (other rules) |
|------|------------------------------|--------------------------------|
| riverqueue/river | 0 | 3 (conn-in-service) |
| pressly/goose | 0 | 0 |
| jackc/pgx | 0 | 63 (56 conn-in-service, 4 exec-in-loop, 2 rows-close-missing, 1 error-is-check, 1 acquire-release) |

Positive control: the same driver invocation path (the script's
`printf | xargs BIN -pgx-conn-concurrency=true` form) produces 7/7 expected
reports on the scratch fixture, so the zero is a real zero, not a wiring
failure.

Hand-labeling sweep of every `go` statement near pgx usage in the three repos
(each site opened and classified by hand):

| Location | Pattern | Why the rule is silent | Verdict |
|----------|---------|------------------------|---------|
| jackc/pgx `pgxpool/conn.go:57` | `go func(){ afterRelease(conn) }()` | sequential handoff — the parent returns right after the spawn; the value reaches the closure through a field path | correct silence (FP row 1/9 family) |
| jackc/pgx `copy_from.go:164` | `go func(){ ... ct.conn.wbuf ... }()` | indirect escape through a struct field (D3, row 9) — no direct Conn/Tx operand | correct silence (missed, documented) |
| riverqueue/river `internal/jobcompleter/job_completer.go:193` | `go func(){ started(); ...; <-ctx.Done(); wg.Wait() }()` | channels and WaitGroup only, no pgx value | correct silence |
| riverqueue/river `producer.go:429,450-466,706` | `go p.fetchPollLoop(ctx, &wg)` and sibling loops | arguments are ctx / `*sync.WaitGroup`; DB access is indirect via the driver | correct silence |
| riverqueue/river `cmd/river/riverbench/river_bench.go:67,143,187,225` | signal/channel/ticker goroutines | no pgx value operands (DB access via `b.driver.GetExecutor()`) | correct silence |
| pressly/goose `lock/internal/table/locker.go:174` | `go func(){ heartbeat loop }()` | `*sql.DB` (stdlib driver), not pgx | out of scope |
| pressly/goose `lock/locktesting/locktesting.go:177` | `go func(){ wg.Wait(); close(done) }()` | no pgx value | correct silence |

Measured false-positive rate: **0%** (0 reports; nothing to label as FP). The
measurement covers the corpus (all three repos analyzed; no skipped modules).
There were also **0 in-scope true positives** on this corpus.

Preliminary assessment for the D6 gate (the decision itself is task 1.3):
precision is high — the 8 fixture behaviors behave exactly as specified, the
parent-use refinement silenced every sequential-handoff-shaped site, and the
corpus produced no false reports. Yield on this corpus is low: real pgx
Conn/Tx escapes to goroutines in these codebases go predominantly through
paths out of v1 scope (errgroup-style `g.Go` calls, method values, struct
fields — FP rows 3/9/15), so the rule reports nothing there. The rule is
viable as an off-by-default Info rule (zero measured noise); its usefulness
depends on accepting the v1 scope or extending it per D7/v2.

### Full corpus (2026-12-09)

Methodology: after tasks 4.2/4.3 landed (commits `593d3f3`, `0cd3cc4`),
`scripts/fetch-corpus.sh` cloned the complete 13-project corpus (shallow
clones) into a fresh persistent directory; the clones are reused across runs
(the per-repo commit hash below pins what the measurement ran against, which
makes re-runs comparable). `scripts/measure-fp.sh` rebuilt the standalone
driver from the current tree and ran it with `-pgx-conn-concurrency=true`
over every repository (EXTRA_FLAGS path; the default configuration is
untouched). Every `pgx-conn-concurrency` report is labeled by hand.

Pinned corpus commits (2026-12-09):

| Repo | Commit | pgx-conn-concurrency | Baseline (other rules) |
|------|--------|----------------------|------------------------|
| riverqueue/river | `1f19003` | 0 | 3 |
| pressly/goose | `c2c0d0c` | 0 | 0 |
| jackc/pgx | `4fcdf1f` | 0 | 61 |
| goharbor/harbor | `09e7a9e` | 0 | 0 |
| temporalio/temporal | `06c567e` | 0 | 5 |
| ory/hydra | `4174065` | 0 | 0 |
| gravitational/teleport | `1283425b` | 0 | 22 |
| crowdsecurity/crowdsec | `8a7a177` | 0 | 0 |
| zitadel/zitadel | `c782a25` | 0 | 3 |
| heroiclabs/nakama | `0425901` | 0 | 12 |
| cloudnative-pg/cloudnative-pg | `2a4f9e5` | 0 | 0 |
| authzed/spicedb | `2993eb0` | 0 | 41 |
| openfga/openfga | `63c3b72` | 0 | 2 |

No repository was skipped (13/13 analyzed; every clone succeeded on the
first attempt). Baseline sanity columns show the driver working across
pgx-native libraries, services, stdlib-driver applications and the upstream
driver itself (149 baseline diagnostics total).

Labeled findings: none — 0 reports of `pgx-conn-concurrency`, nothing to
label. Positive control against a silent zero: the same binary and
invocation path produce exactly the expected diagnostic on a scratch module
importing real pgx v5.13.0 (`go func(){ conn.Ping(ctx) }()` with a later
parent use -> "[pgx-conn-concurrency] Info: Conn captured by a goroutine"),
and the analysistest fixture suite exercises all reporting and suppression
scenarios.

Measured false-positive rate: **0%** on the full corpus. D4 severity
revisit: **Info stands** — with zero reports there is no labeled evidence
(either FP or TP volume) that would justify moving an off-by-default rule up
the severity scale; a severity change would also need a measured true
positive on real code, not only fixtures.

## Gate decision (2026-12-09)

GO — the user approved implementation on 2026-12-09.

- D6 (a) satisfied: the parent-use refinement is implementable and was verified
  on the prototype (commit `4632c93`) with the documented lifting deviation
  from D2 ("Deviation from D2: lifting, not NaiveForm" above) — all eight
  scratch-fixture behaviors match the design, including the loop forms and
  interface `pgx.Tx` tracking.
- D6 (b) satisfied: the measured false-positive rate on the corpus
  (riverqueue/river, pressly/goose, jackc/pgx) is 0% — 0 reports, nothing to
  label; see "Corpus measurement (2026-12-09)" above for the per-repo results
  and the hand-labeling sweep.
- Low yield noted: the corpus produced no in-scope true positives either —
  real-world escapes go predominantly through paths out of v1 scope
  (errgroup-style calls, method values, struct fields). The scope extensions
  of tasks 4.2/4.3 stay out of this change and are handled as a separate
  follow-up change at archive time.

## v2 scope extension (2026-12-09)

Per the user decision of 2026-12-09, tasks 4.2 and 4.3 are implemented within
this change instead of a follow-up change (the sentence above predates that
decision). Severity stays Info: D4 conditions the revisit on the corpus
measurement, which showed 0 false positives but 0 in-scope true positives —
no evidence for an upgrade — and no artifact names a target severity.
Implemented:

- Errgroup anchoring: `(*errgroup.Group).Go(func(){...})` has no `*ssa.Go`;
  the func-literal argument is treated like the go-statement closure path
  (captured pgx values escape; the parent-use refinement applies at the
  call). Errgroup also joins the recognized synchronization: `g.Wait()` on
  the same group suppresses the parent uses it orders.
- Channel-send anchoring: a `*ssa.Send` of a tracked value is an escape
  point ("Conn sent to another goroutine"); a send the parent does not
  follow with uses stays a legitimate sequential handoff (the D3 rationale).
- D7 suppression: a parent-side use is not reported when it is ordered after
  (a) `wg.Wait()` whose slot receives a `Done()` in the spawned body
  (deferred or not), (b) `g.Wait()` on the errgroup group that spawned the
  body, or (c) an unconditional receive of a channel the body closes or
  sends on after its last use of the value. Slot identity is resolved
  through the MakeClosure bindings (free var -> parent slot); a deferred
  close counts as end-of-body. Unrecognized patterns stay reported:
  `time.Sleep`/`<-time.After` weak waits, a done channel passed as a
  go-call argument, `select`-arm receives.
- Corpus re-measurement (2026-12-09, extended rule): 0 pgx-conn-concurrency
  reports on riverqueue/river (3 baseline diagnostics), pressly/goose (0) and
  jackc/pgx (69 baseline diagnostics, the corpus checkout having moved since
  the v1 run); measure-fp.sh rebuilt the driver from the extended tree, and
  the analysistest fixtures are the positive control. The measured
  false-positive rate stays 0%. The extended rule still misses the
  indirect-escape shapes this corpus actually contains (struct fields,
  method values).
