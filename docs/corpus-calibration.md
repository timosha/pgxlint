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
| pgx-rollback-no-defer | 0 after calibration | Default set (Info) |
| pgx-begin-err-unchecked | 0 after calibration | Default set (High) |
| pgx-begin-func-hint | 0 after calibration | Default set (Info) |
| pgx-queryrow-scan-err | 0 after calibration | Default set (High) |
| pgx-sql-errnorows | 0 | Default set (High) |
| pgx-error-is-check | 1 — the driver's own internal type assertion (`pgconn.go`) | Default set (Medium); the pgx repo is the linter's own subject |
| pgx-placeholder-count | 0 after calibration | Default set (High) |
| pgx-v4-import | 0 | Default set (Medium) |
| pgx-exec-in-loop | 2 — pgx demo/example programs | Default set (Medium); examples are deliberately minimal |
| pgx-pool-config | 1 — the url-shortener example | Default set (Low) |
| pgx-conn-in-service | 56 — 53 in the pgx driver repo itself (its own `Conn` type), 3 in river's shared-conn test helper | Default set (Medium); by-definition true positives, the allowlist (`conn-allowlist`) is the mitigation; the driver repo is inherently out of scope |
| pgx-stdlib-import | 3 — the stdlib package's own tests (it IS the registration point) | Default set (High); driver-repo-specific |
| pgx-batch-close | 0 after calibration | Default set (High) |
| pgx-acquire-release | 0 | Default set (High) |
| pgx-tx-pool-bypass | 0 after calibration | Default set (High) |
| pgx-tx-use-after-close | 0 after calibration | Default set (High) |
| pgx-external-call-in-tx | 0 | Default set (Info) |
| pgx-pgerror-code | 0 | Default set (Medium) |
| pgx-rowto-missing | off-by-default | Stays off-by-default until measured with the rule enabled |
| pgx-tracer-missing | off-by-default | Stays off-by-default until measured with the rule enabled |
| pgx-pool-stat-metrics | off-by-default | Stays off-by-default until measured with the rule enabled |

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
| openfga | 3 | 2 `pgx-rows-close-missing` (ownership-returning wrappers), 1 `pgx-rows-err-missing` |
| pgx | 69 | the driver repository itself (self-check baseline) |
| river | 4 | known test-helper findings from the original run |
| spicedb | 30 | mostly `pgx-conn-in-service` (19), incl. `migrations/` packages and a custom crdb pool wrapper |
| teleport | 25 | `pgx-conn-in-service` (13) in the Postgres proxy internals |
| temporal | 5 | driver adapter: 4 `pgx-error-is-check`, 1 `pgx-conn-in-service` |
| zitadel | 14 | partial: 225 loadable packages; pool config (5), rows-close wrappers (3) |

Total: 158 diagnostics, 89 of them outside the pgx driver repository.

### False-positive classes found on the expanded corpus

1. **Migration packages** (`pgx-conn-in-service`, `pgx-exec-in-loop`;
   ~21 findings: nakama `migrate/`, spicedb `*/migrations/*`, zitadel
   `migration/`): the rule's own rationale says `pgx.Conn` is intended
   for CLI tools and migrations, but the default `conn-allowlist`
   (`cmd/...`, `*/cmd/...`) does not cover migration directories.
   Follow-up: extend the default allowlist with migration packages
   (spec + rule change).
2. **Rows ownership transfer** (`pgx-rows-close-missing`; ~7 findings:
   zitadel `conn.go`/`pool.go`/`tx.go` wrappers, openfga
   `pgxConnConnection.Query`, teleport, river test helper): functions
   that return `pgx.Rows` to the caller transfer the close duty — the
   same escape already implemented for batches via composite literals.
   Follow-up: suppress when the rows value is returned directly.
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
remaining findings falls into five identified false-positive classes
(migration packages, rows ownership transfer, indirect pool
configuration, pgx-native error assertions, cross-package driver
registration) with concrete follow-ups. The genuine findings concentrate
in `pgx-rows-err-missing`, which justifies its High severity. The
off-by-default rules keep their status per the lint-rules spec.
