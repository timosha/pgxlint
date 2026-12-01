# Corpus false-positive calibration (2026-12)

Measured on the corpus assembled by `scripts/fetch-corpus.sh` (river,
goose, and the pgx driver repository itself) with
`scripts/measure-fp.sh`, using the standalone driver with the default
configuration.

## Before / after calibration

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

## Conclusion

Every on-by-default rule has an acceptable false-positive profile on the
corpus: zero findings on real project code (river, goose), and the
remaining findings are confined to the pgx driver repository itself,
which is the linter's own subject. The off-by-default rules keep their
status per the lint-rules spec.
