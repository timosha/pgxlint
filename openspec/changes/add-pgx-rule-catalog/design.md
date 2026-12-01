# Design

## Context

pgxlint is a greenfield project: no code exists yet. The rule catalog is
fixed in the `lint-rules`, `analyzer-core`, and `pgbouncer-compat` specs of this
change. Motivation — see proposal.md. The design draws on techniques from three
references: `txbypass` (go/analysis + SSA, wrapper introspection), `sqlclosecheck`
(Close patterns), and `sqlsift` (schema-aware SQL validation).

## Goals / Non-Goals

**Goals:**

- A working analyzer already at P1 (pure AST) without heavy dependencies.
- A precise false-positive profile: every rule knows its false positives and how to
  mitigate them.
- Extensibility: SSA, the SQL parser, and the schema are optional add-ons that do
  not break earlier-phase rules.
- Measurability: each rule's false-positive rate is measured on a real corpus
  before the rule joins the default set.

**Non-Goals:**

- Schema-aware SQL validation as the flagship feature (the `sqlsift` domain — it
  already covers ~80%; the pgxlint differentiator is the link between Go types and
  the pgx API, not SQL typing).
- Duplicating `sqlclosecheck`, `rowserrcheck`, `errcheck`, `txbypass`.
- First-class analysis of v4 code (v4 is only detected as misuse alongside v5).
- Autofixes in the first version.

## Decisions

### D1. Core — `go/analysis` + SSA, not regex/token analysis

Key rules (`pgx-tx-pool-bypass`, `pgx-batch-close`, wrapper introspection) require
value and lifetime tracking — that is SSA (`golang.org/x/tools/go/ssa`): dataflow,
the dominator tree, SSA values of pool/tx/br. A regex approach (like `gosec`
G201/G202) gives unacceptable false-positive rates for pgx specifics.

Rejected alternative: token-based analysis like `sqlvet` — it sees neither types
nor data flow.

### D2. pgx API identification — by types, not names

All rules identify pgx objects via `types.Info` (the paths
`github.com/jackc/pgx/v5`, `github.com/jackc/pgx/v5/pgxpool`,
`github.com/jackc/pgx/v5/pgconn`, `github.com/jackc/pgx/v5/pgtype`), not by
variable names. This removes false positives on import aliases and user wrappers.
The `Querier` pattern (a user interface with `Query`/`QueryRow`/`Exec`) is the
analysis boundary: no bypass is flagged through it.

### D3. SQL resolution — three levels, silent skip

Levels: (1) a literal or literal concatenation; (2) a package constant;
(3) wrapper-function introspection via SSA (the flagship feature).
Everything else is non-analyzable: SQL rules silently skip it, and a
`--report-unresolved` counter is available for coverage estimation. The "silent
skip" policy was chosen over "flag the unresolved" because Squirrel projects would
otherwise get a wall of noise.

### D4. Phase model P1-P4

| Phase | Infrastructure | Rules | Phase blocker |
|---|---|---|---|
| P1 | types.Info + AST | `pgx-missing-rollback` (heuristic), `pgx-rollback-no-defer`, `pgx-begin-err-unchecked` (heuristic), `pgx-begin-func-hint`, `pgx-conn-in-service`, `pgx-exec-in-loop`, `pgx-v4-import`, `pgx-queryrow-scan-err` (err overwrite), `pgx-sql-errnorows`, `pgx-error-is-check`, `pgx-pool-config`, `pgx-stdlib-import`, `pgx-rowto-missing`*, `pgx-tracer-missing`*, `pgx-pool-stat-metrics`*, `pgx-placeholder-count` (literal regex) | verification of the actual pgx v5 signatures (OQ1) |
| P2 | go/ssa | `pgx-tx-pool-bypass`, `pgx-batch-close`, `pgx-acquire-release`, `pgx-tx-use-after-close`, `pgx-external-call-in-tx`, `pgx-pgerror-code`, refinements of `pgx-missing-rollback`/`pgx-queryrow-scan-err`/`pgx-begin-err-unchecked`, wrapper introspection | SSA infrastructure readiness |
| P3 | SQL-AST (pg_query_go or pgparser) | `pgx-exec-returns-rows`, exact `pgx-placeholder-count` (+ NamedArgs), `pgx-select-scan-count` (without `*`), `pgx-batch-atomicity`*, `pgx-copyfrom-limits`* | parser choice (OQ2), ≥80% resolution coverage on real code |
| P4 | schema from migrations | `pgx-select-scan-count` (`SELECT *`), `pgx-numeric-cast-index` | parsers for three migration formats, expression indexes (OQ5) |

`pgx-queryexecmode` is moved to the separate `pgbouncer-compat` capability
(implementation deferred, OQ7) and is not part of the P1-P4 catalog. The catalog
totals 28 rules (9 overlap with the earlier planned target groups, 19 are new).

\* — off-by-default. A rule lands in the earliest phase where its
false-positive profile is acceptable.

### D5. Boundaries with existing linters

- `sqlclosecheck` knows `pgx.Rows` — pgxlint does not flag unclosed `Rows` but
  takes `pgx.BatchResults` (the sqlclosecheck gap, golangci-lint #4618).
- `rowserrcheck` covers `rows.Err()` — not duplicated; the shared "wrapper returns
  err → ok" mechanism is reused.
- `errcheck` (on by default) covers `QueryRow(...).Scan(...)` used as a statement —
  `pgx-queryrow-scan-err` flags only an err overwritten before its first check.
- `txbypass` covers the external-handle bypass — pgxlint flags only the
  same-object case (`pool.Query` on the same pool value inside a tx, pgx #2499); a
  pool passed to a helper is not flagged.

### D6. Detection strategies for complex rules

**`pgx-tx-pool-bypass` (P2).** SSA: find `tx, err := pool.Begin(ctx)` or
`pgx.BeginFunc` and fix the open interval (from `Begin` to
`Commit`/`Rollback`/end of function). Inside the interval, look for a `Call` on the
same pool object (`Query`/`QueryRow`/`Exec`/`SendBatch`/`CopyFrom`) dominated by
`Begin` and not dominated by `Commit`. Same-object: the SSA value for locals and
parameters; for struct fields (`s.pool`) — field+receiver tracking, because two
loads of the same field produce different SSA values. False-positive mitigation:
pool calls before `Begin` are not flagged; the `getQuerier(ctx, pool)` pattern from
the guide counts as a resolver (interprocedural, annotated); inside a `BeginFunc`
closure only the explicit same object is flagged. The deadlock is guaranteed only
at `MaxConns = N` concurrent transactions — the message references #2499 as a risk.

**`pgx-missing-rollback` (P1 → P2).** P1: after the `AssignStmt`
`tx, err := <expr>.Begin(ctx)` look in the same block for a `DeferStmt` with
`.Rollback` (including `defer func() { _ = tx.Rollback(ctx) }()`); a tx returned
from the function is not flagged. P2: exact reachability of `Rollback` on all
paths; track renames (`tx2 := tx`). `BeginFunc` creates no tx assignment —
automatically not flagged.

**`pgx-exec-returns-rows` (P3).** For `Exec` with resolved SQL: pg_query parses →
statement type. `SelectStmt` or `INSERT/UPDATE/DELETE ... RETURNING` → diagnostic.
Non-literal SQL — silent skip.

**`pgx-batch-close` (P2).** Interval analysis of the `BatchResults` value by type:
`Close()` must dominate the end of the value's lifetime or be in a defer. Passing
the value to a function of the same package that contains `Close` counts as
"closed by callee" (intra-package analysis). An early return between `SendBatch`
and `Close` is a valid flag.

**`pgx-external-call-in-tx` (P2).** The tx interval (as in tx-pool-bypass) plus
marker packages: `net/http` (`Client.Do/Get/Post`), Redis clients, gRPC (a
config-provided package list; `*.pb.go` detection is an option). `time.Sleep`
inside a tx is a marker too. Severity Info; a method-name allowlist.

**`pgx-queryrow-scan-err` (P1 → P2).** P1: err assigned from `Scan` and
overwritten (`err = ...`) before its first check within the function. P2: an err
returned from a wrapper suppresses the flag. The wrapper suppression mechanism is
shared with other rules.

**`pgx-placeholder-count` (P1 regex → P3 SQL-AST).** P1: literals only, counting
`\$[0-9]+` protected against dollar-quoting `$$`, placeholders inside SQL string
literals, and placeholders inside SQL comments (`-- ... $1`) — flag only on an
explicit mismatch. P3: exact parsing (`param_ref`) including the `@name`
placeholders of `pgx.NamedArgs` (map-literal key mapping; verified against the pgx
v5 sources: only `@name`, a repeated name maps to the same `$n`, mixing with `$1`
is unsupported — OQ3 closed). Arguments: the variadic call arguments; a slice of
non-constant length is non-analyzable.

**`pgx-numeric-cast-index` (P4).** Compound: (a) the SQL-AST finds a column cast
(`::text`, `CAST(col AS ...)`) in WHERE/JOIN; (b) the schema knows an index on the
column — flag unless the cast is covered by an expression index from the
migrations. Without a schema — silent skip. (The `uint64`-vs-bigint item was
removed after review: the server binds `uint64` as `int8` and the index is used —
there is no case to detect.)

**Rules added after the review.** `pgx-rollback-no-defer` (P1) — split from
`pgx-missing-rollback` by the single-severity policy (a `Rollback` branch without
`defer`). `pgx-begin-err-unchecked` (P1) — a tx used before the `Begin` err check.
`pgx-sql-errnorows` (P1) — comparing the error of a native pgx call against
`sql.ErrNoRows`: the `pgx.ErrNoRows` and `sql.ErrNoRows` sentinels are distinct
values, so the comparison never matches; detection by type identity of the
comparison with a known err source. `pgx-stdlib-import` (P1) —
`sql.Open("pgx"/"pgx/v5", ...)` without a blank import of
`github.com/jackc/pgx/v5/stdlib` in the package (stdlib registers both names in
`init()`, stdlib/sql.go:108-118). `pgx-acquire-release` (P2) — `pool.Acquire()`
without `Release()`: the same interval infrastructure as `pgx-batch-close`;
sqlclosecheck does not know `*pgxpool.Conn`. `pgx-tx-use-after-close` (P2) — a tx
method call after `Commit`/`Rollback` on the tx interval (pgx returns
`ErrTxClosed`, tx.go:112).

### D7. SQL parser — postpone the choice until P3

`pg_query_go` — cgo (cross-compilation problems for a golangci-lint module plugin:
macOS/arm64, the plugin toolchain). `pgplex/pgparser` — pure Go, a PG17 AST, but
young. Choice criteria: `$$`-quoting support, `@name` (NamedArgs — not standard PG
syntax, the parser must parse them tolerantly), API maturity. The default pgxlint
build must be cgo-free; if pg_query_go is chosen — a separate build branch.

### D8. Configuration and severity

Rules are enabled/disabled individually via golangci-lint settings; speculative
rules are off-by-default (see the `lint-rules` spec). The standalone driver uses
go/analysis flags (`-<rule>=true|false`, `--report-unresolved`).

Severity mechanics: `analysis.Diagnostic` has no severity field — criticality is
rule metadata surfaced in golangci-lint via the linter setting and/or a message
prefix; one rule — exactly one severity. `--report-unresolved` is available only
in the standalone driver; in golangci-lint mode the analyzer flags are
unavailable — the counter is either not surfaced (documented) or added as a
settings option.

### D9. No runtime dependency on pgx

pgxlint does not import pgx packages: the API is identified by import paths and
the type information of the analyzed code. The plugin is not bound to a pgx
version (verified against the v5 sources, see docs/pgx-v5-signatures.md), stays
light, and remains compatible with the golangci-lint build matrix.

## Risks / Trade-offs

- [False positives in `pgx-external-call-in-tx`] → Info severity, an allowlist, configurable marker packages.
- [False positives in `pgx-tx-pool-bypass` on `getQuerier`-style wrappers] → interprocedural suppression with an annotation; the same-object restriction from D5.
- [SQL resolution covers <80% of calls in real code] → measure via `--report-unresolved` on the corpus before implementing the P3 rules; if coverage is low, the P3 phase is revisited.
- [A cgo parser breaks distribution as a golangci module plugin] → the pure-Go pgparser as the default candidate; cgo as an option.
- [Overlap with sqlclosecheck after its updates] → verify the current sqlclosecheck type list before implementing `pgx-batch-close` (golangci-lint #4618 is open).
- [Rule false-positive rates unknown until the corpus] → no rule joins the default set without a measurement (see the `analyzer-core` spec).
- [Non-context methods barely exist in v5] → `pgx-context-api` may turn out empty; verify via `go doc` before implementing (OQ1).

## Migration Plan

Greenfield — no migration needed. Rollout order: P1 rules in the standalone driver
→ golangci-lint plugin packaging → phase enablement as implementation progresses.
Rollback is trivial: disable the rule in the configuration.

## Open Questions

- **OQ1. (closed)** The exact list of non-context pgx v5 methods verified against the
  sources (`docs/pgx-v5-signatures.md`): every public pgx v5 method that performs
  database/network I/O takes a `context.Context`; no ctx-less method has a ctx variant.
  `pgx-context-api` has no real targets and is removed from the catalog.
- **OQ2.** SQL parser choice (D7) — decide at P3 by the `$$`-quoting and `@name`
  placeholder support criteria.
- **OQ3. (closed)** The `pgx.NamedArgs` format verified against the pgx v5 sources:
  only `@name`; a repeated name maps to the same `$n`; mixing with positional `$1`
  is unsupported.
- **OQ4.** Squirrel: SQL generated in code stays non-analyzable in the MVP; a
  possible future extension (running Squirrel IR) is outside this change.
- **OQ5.** Completeness of the migration parsers (goose/golang-migrate/atlas) for
  expression indexes — investigate at P4.
- **OQ6.** A corpus of open-source pgx v5 projects for the false-positive rate
  measurement — assemble it (search by the `jackc/pgx/v5` import) before enabling
  rules in the default set.
- **OQ7.** Implementation of the `pgbouncer-compat` capability (`pgx-queryexecmode`):
  how to statically detect PgBouncer `mode=transaction`; until decided, the rule
  stays off-by-default in its own spec, outside the P1-P4 catalog.
