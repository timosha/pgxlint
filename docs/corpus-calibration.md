# Corpus false-positive calibration (2026-12)

Measured with `scripts/measure-fp.sh` over the corpus assembled by
`scripts/fetch-corpus.sh` — 13 projects as of the 2026-12 expansion
(see the expanded corpus run below) — using the standalone driver with
the default configuration.

## Before / after calibration (original three-project run)

| Metric | Before | After |
|---|---|---|
| Total diagnostics | 724 | 63 |
| Diagnostics in `_test.go` files | 644 (89%) | 0 |
| Diagnostics on real project code (river, goose, non-test) | 80 | 3 |

## Mitigations implemented (from the measurement)

1. **Skip `_test.go` files by default** (`skip-tests` config, default
   true): test-heavy patterns — table-driven setup loops and
   `require.NoError(t, err)` checks — dominated the profile (89% of all
   diagnostics).
2. **`require.NoError(t, err)` counts as a check** in
   `pgx-begin-err-unchecked` and `pgx-queryrow-scan-err`: the
   assert-helper check pattern is the test-suite idiom, verified against
   the river and pgx test suites.
3. **Calls with a `QueryRewriter` argument are skipped** in
   `pgx-placeholder-count`: pgx rewrites the SQL at execution time
   (`pgx.NamedArgs`, `StructArgs`), so the placeholder count is not
   statically verifiable at P1.
4. **Ownership escape via composite literal** suppresses
   `pgx-batch-close` / `pgx-acquire-release`: a value stored into a
   wrapper struct (`&poolBatchResults{br: br}`) transfers the release
   duty (found on `pgxpool.Pool.SendBatch` itself).

## Per-rule decisions

| Rule | Corpus findings | Decision |
|---|---|---|
| pgx-missing-rollback | 0 after calibration | Default set (High) |
| pgx-rollback-no-defer | 0 after calibration | Merged into pgx-missing-rollback in recalibrate-rule-catalog (2026-12); the rule ID no longer exists |
| pgx-begin-err-unchecked | 0 after calibration | Default set (High) |
| pgx-begin-func-hint | 0 after calibration | Default set (Info) |
| pgx-queryrow-scan-err | 0 after calibration | Default set (High) |
| pgx-sql-errnorows | 0 | Default set (High) |
| pgx-error-is-check | 1 — the driver's own internal type assertion (`pgconn.go`) | Default set (Medium); the pgx repo is the linter's own subject |
| pgx-placeholder-count | 0 after calibration | Default set (High) |
| pgx-v4-import | 0 | Default set (Medium) |
| pgx-exec-in-loop | 2 — pgx demo/example programs | Default set (Medium); examples are deliberately minimal |
| pgx-pool-config | 1 — the url-shortener example; 12 more in the 13-project run (false-positive class #3 below, indirect pool configuration) | Off-by-default (Low) since recalibrate-rule-catalog (2026-12) |
| pgx-conn-in-service | 56 — 53 in the pgx driver repo itself (its own `Conn` type), 3 in river's shared-conn test helper | Default set (Medium); by-definition true positives, the allowlist (`conn-allowlist`) is the mitigation; the driver repo is inherently out of scope |
| pgx-stdlib-import | 3 — the stdlib package's own tests (it IS the registration point) | Default set (High); driver-repo-specific |
| pgx-batch-close | 0 after calibration | Default set (High) |
| pgx-acquire-release | 0 | Default set (High) |
| pgx-tx-pool-bypass | 0 after calibration | Default set (High) |
| pgx-tx-use-after-close | 0 after calibration | Default set (High) |
| pgx-external-call-in-tx | 0 | Default set (Medium) since recalibrate-rule-catalog (2026-12) |
| pgx-pgerror-code | 0 | Off-by-default (Info) since recalibrate-rule-catalog (2026-12) |
| pgx-rowto-missing | off-by-default | Stays off-by-default until measured with the rule enabled |
| pgx-tracer-missing | off-by-default | Stays off-by-default until measured with the rule enabled |
| pgx-pool-stat-metrics | off-by-default | Stays off-by-default until measured with the rule enabled |
| pgx-rows-err-missing | 5 — genuine unchecked `rows.Err()` loops (spicedb 3, openfga 1, teleport 1) | Default set (High); genuine silent-truncation risks |
| pgx-rows-close-missing | 2 after the ownership-transfer semantics — 1 genuine leak (the pgx todo example), 1 helper-close false positive (teleport) | Default set (High) |
| pgx-namedargs-mix | 0 | Default set (Medium) |
| pgx-tx-pool-bypass | 0 after calibration, including the Begin/BeginTx/BeginFunc extension | Default set (High) |
| pgx-release-with-open-tx | 1 — the error-guard release in pgx's own `pgxpool.Pool.BeginTx` (a failed Begin leaves no open transaction) | Default set (High); the begin-error-guard suppression is measured-FP-driven, 0 findings after the fix |
| pgx-pool-conn-close | 0 | Default set (Low) |
| pgx-sql-concat | 0 after the trusted-variable refinement (2026-12-08 run; the 2 teleport findings were the dynamic-identifier class — `tableName` reassigned from `pgx.Identifier{tableName}.Sanitize()` in the same function is now trusted) | Off-by-default (Medium); stays off |
| pgx-pool-close-missing | 6 with the rule enabled (2026-12-08 run) — 2 example programs, 4 the cross-package FP class | Off-by-default (Low); stays off |
| pgx-sendbatch-in-loop | 1 with the rule enabled (2026-12-08 run) — deliberate per-iterator-step chunking (teleport) | Off-by-default (Info); stays off |
| pgx-waitfornotification-hold | 0 with the rule enabled (2026-12-08 run) | Off-by-default (Medium); stays off |

## add-pool-tx-sql-rules run (2026-12)

The two default-on rules of `add-pool-tx-sql-rules` were measured with
`scripts/measure-fp.sh` over the same 13-project corpus.
`pgx-pool-conn-close` reported 0 findings. `pgx-release-with-open-tx`
reported 1 finding — the error-guard release in pgx's own
`pgxpool.Pool.BeginTx`: a failed `BeginTx` leaves no open transaction,
so the immediate `c.Release()` is correct. The begin-error-guard
suppression (a release call inside the `if err != nil` block that
immediately follows the `Begin`/`BeginTx` assignment) was implemented
from this measurement, with a regression fixture; the re-run reports 0
findings for both rules. The four off-by-default heuristic rules
(`pgx-sql-concat`, `pgx-pool-close-missing`, `pgx-sendbatch-in-loop`,
`pgx-waitfornotification-hold`) stay off the default set until measured
with the rule enabled, per the catalog policy.

The `pgx-exec-in-loop` total rose from 10 to 32 in this run: the rule
learned `pgx.Tx` receivers (add-pool-tx-sql-rules) and several corpus
packages that previously failed to type-check now resolve (per-project
analyzer skips dropped accordingly), so more call sites became visible.

A second pass with the four off-by-default heuristic rules enabled
explicitly measured their noise (2026-12-08, see
`corpus/report-offbydefault.txt` and the summary in
`corpus/REPORT-2026-12-08.md`): pgx-pool-close-missing 6,
pgx-sql-concat 0 (2 before the trusted-variable refinement),
pgx-sendbatch-in-loop 1, pgx-waitfornotification-hold 0 — all four
stay off the default set.

## Expanded corpus run (2026-12, 13 projects)

The corpus was expanded from 3 to 13 projects (see
`scripts/fetch-corpus.sh`): the original river, goose and jackc/pgx,
plus goharbor/harbor, temporalio/temporal, ory/hydra,
gravitational/teleport, crowdsecurity/crowdsec, zitadel/zitadel,
heroiclabs/nakama, cloudnative-pg/cloudnative-pg, authzed/spicedb and
openfga/openfga. Every project has a direct `jackc/pgx/v5` dependency,
spanning pgx-native services (zitadel, spicedb, openfga, nakama),
stdlib-driver applications (temporal, hydra, crowdsec), an operator
(cloudnative-pg), a database-access proxy (teleport) and a registry
(harbor, whose Go module lives in `src/`).

`scripts/measure-fp.sh` now also resolves Go modules kept in a
subdirectory (harbor), and when `./...` does not fully resolve because
of build-time generated packages (harbor, zitadel), it falls back to
the packages whose transitive imports all load; per-analyzer skip noise
is tallied into a single note instead of being repeated per diagnostic.

### Findings by project (default configuration)

| Project | Findings | Notes |
|---|---|---|
| cloudnative-pg | 0 | |
| crowdsec | 0 | |
| goose | 0 | |
| harbor | 0 | partial: 542 loadable packages (generated REST stubs absent from the clone); the pgx code lives in `lib/orm` and `common/dao`, fully covered |
| hydra | 0 | |
| nakama | 8 | 7 `pgx-conn-in-service` in the `migrate/` package, 1 `pgx-stdlib-import` in a test |
| openfga | 1 | 1 `pgx-rows-err-missing`; the 2 `pgx-rows-close-missing` ownership-returning wrappers are suppressed by the ownership-transfer semantics |
| pgx | 61 | the driver repository itself (self-check baseline); 8 ownership-returning wrappers and 1 in-package collector call are no longer reported |
| river | 3 | the SharedTx `Query` wrapper finding is suppressed by the ownership-transfer semantics |
| spicedb | 30 | mostly `pgx-conn-in-service` (19), incl. `migrations/` packages and a custom crdb pool wrapper |
| teleport | 25 | `pgx-conn-in-service` (13) in the Postgres proxy internals |
| temporal | 5 | driver adapter: 4 `pgx-error-is-check`, 1 `pgx-conn-in-service` |
| zitadel | 11 | partial: 225 loadable packages; pool config (5); the 3 rows-close wrappers are suppressed by the ownership-transfer semantics |

Total: 144 diagnostics after the ownership-transfer semantics for
`pgx-rows-close-missing` (the initial expanded run reported 158), 83 of them
outside the pgx driver repository.

### False-positive classes found on the expanded corpus

1. **Migration packages** (`pgx-conn-in-service`, `pgx-exec-in-loop`;
   ~21 findings: nakama `migrate/`, spicedb `*/migrations/*`, zitadel
   `migration/`): the rule's own rationale says `pgx.Conn` is intended
   for CLI tools and migrations, but the default `conn-allowlist`
   (`cmd/...`, `*/cmd/...`) does not cover migration directories.
   Follow-up: extend the default allowlist with migration packages
   (spec + rule change).
2. **Rows ownership transfer** (`pgx-rows-close-missing`; 14 findings in the
   initial expanded run: zitadel `conn.go`/`pool.go`/`tx.go` wrappers,
   openfga, teleport, river's SharedTx, and the pgx driver's own
   `Query`/`QueryRow` wrappers): functions that return `pgx.Rows` to the
   caller transfer the close duty — the same escape already implemented for
   batches via composite literals. Resolved in extend-lint-rule-catalog:
   `pgx-rows-close-missing` now treats a return, a composite-literal or
   field store, and a channel send as ownership transfer (design D8). Of
   the original 16 findings only 2 remain: 1 genuine leak (the pgx todo
   example) and 1 documented false positive (teleport `mcp.go`: rows closed
   in a same-package helper, invisible at P1; mitigation
   `defer rows.Close()`).
3. **Indirect pool configuration** (`pgx-pool-config`; 12 findings):
   spicedb configures pools through `ConfigurePgx(opts)`, teleport and
   zitadel build pool configs from application settings, so `MaxConns`
   is assigned outside the inspected literal — mostly false positives.
   The `MaxConnLifetimeJitter` findings (zitadel) are genuine advisories.
4. **pgx-native error assertions** (`pgx-error-is-check`; temporal, 4):
   `err.(*pgconn.PgError)` works under the pgx-native protocol, which
   returns the error unwrapped; the `errors.As` guidance matters for the
   `database/sql` path. FP-leaning for pgx-native drivers.
5. **Cross-package driver registration** (`pgx-stdlib-import` in test
   files; nakama, zitadel): the blank-import probe is package-scoped
   and the `sql.Open` scan does not honor `skip-tests`, so a test
   relying on registration from `main` is reported. Follow-up: honor
   `skip-tests` in the `sql.Open` scan for symmetry.

### Genuine findings worth attention

- `pgx-rows-err-missing` (5: spicedb 3, openfga 1, teleport 1) —
  `rows.Next()` loops that never check `rows.Err()`; a real
  silent-truncation risk in all three projects.
- `pgx-pgerror-code` (zitadel): SQLSTATE 40P01 handled without a retry.
- `pgx-exec-in-loop` outside migrations (spicedb `postgres.go`,
  teleport `pgevents.go`, `users.go`) — row-by-row inserts that may
  benefit from `pgx.Batch`.
- `pgx-placeholder-count` (teleport, 3) — dynamic SQL construction;
  needs manual review.

## Conclusion

On the expanded 13-project corpus the on-by-default rules keep an
acceptable false-positive profile: zero findings on five projects
(cloudnative-pg, crowdsec, goose, harbor, hydra), and the bulk of the
remaining findings falls into four identified false-positive classes
(migration packages, indirect pool configuration, pgx-native error
assertions, cross-package driver registration) with concrete follow-ups.
The fifth class, rows ownership transfer, was resolved by the
ownership-transfer semantics of `pgx-rows-close-missing`: 14 findings
disappeared, leaving one genuine leak and one documented helper-close
false positive. The genuine findings concentrate in
`pgx-rows-err-missing` (5 unchecked `rows.Err()` loops), which justifies
its High severity. In this run no rule moved to off-by-default; the
off-by-default rules kept their status per the lint-rules spec.

Follow-up recalibration (change `recalibrate-rule-catalog`, 2026-12):
`pgx-pool-config` and `pgx-pgerror-code` moved off the default set —
based on false-positive class #3 (indirect pool configuration) and the
advisory nature of the SQLSTATE-code hints — and `pgx-rollback-no-defer`
was merged into `pgx-missing-rollback`; the `pgx-external-call-in-tx`
severity rose from Info to Medium.
