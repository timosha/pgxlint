# pgxlint

A static analyzer (linter) for [jackc/pgx](https://github.com/jackc/pgx)
v5, the PostgreSQL driver for Go.

pgxlint checks pgx-specific usage patterns that generic Go linters do
not see: transaction management, pool configuration, error handling,
batch operations, and the pgx API surface.

## Rules

The full catalog with severities and documentation links lives in
[docs/rules.md](docs/rules.md) (generated from the rule registry).

Highlights:

- `pgx-missing-rollback` — a transaction without a deferred Rollback
  leaks the connection on panic.
- `pgx-tx-pool-bypass` — pool queries inside an open transaction on the
  same pool: a self-deadlock risk (pgx #2499).
- `pgx-batch-close` / `pgx-acquire-release` — unclosed `BatchResults`
  and unreleased `pool.Acquire` connections (the sqlclosecheck gap,
  golangci-lint #4618).
- `pgx-stdlib-import` — `sql.Open("pgx", ...)` without the blank stdlib
  import fails at runtime with "unknown driver".
- `pgx-placeholder-count` — the number of `$n` placeholders differs
  from the number of query arguments.

## Installation

### Standalone driver

```
go install github.com/timosha/pgxlint/cmd/pgxlint@latest
pgxlint ./...
```

### golangci-lint v2 module plugin

Build a custom golangci-lint binary:

```
golangci-lint custom   # with .custom-gcl.yml from this repository
```

Then enable the linter in your `.golangci.yml`:

```yaml
version: "2"
linters:
  default: none
  enable:
    - pgxlint
  settings:
    custom:
      pgxlint:
        type: module
        description: pgxlint - a linter for jackc/pgx v5
        settings:
          skip-tests: true            # skip _test.go files (default)
          conn-allowlist: ["cmd/..."] # *pgx.Conn allowlist
          external-call-packages: []  # pgx-external-call-in-tx markers
```

The plugin must be built with the same Go toolchain and
`golang.org/x/tools` version as the target golangci-lint binary — see
the compatibility matrix in [.custom-gcl.yml](.custom-gcl.yml).

## Configuration

Every rule can be enabled or disabled individually:

- standalone driver: `-pgx-missing-rollback=false`,
  `-pgx-rowto-missing=true`, `-skip-tests=false`
- golangci-lint settings: `enabled` / `disabled` rule ID lists

Speculative rules (`pgx-rowto-missing`, `pgx-tracer-missing`,
`pgx-pool-stat-metrics`) are off by default; a rule joins the default
set only after its false-positive rate is measured on a corpus of real
open-source pgx v5 projects
([docs/corpus-calibration.md](docs/corpus-calibration.md)).

## Development

```
go build ./...
go test ./...
```

Rule tests use `analysistest` with `// want` directives; every spec
scenario maps to a test case. The pgx v5 API stubs for the fixtures live
in `internal/rules/testdata`.

## Status

Phases P1 (pure AST) and P2 (SSA) are implemented. Phase P3 (SQL-AST
parsing) and P4 (schema from migrations) are planned as follow-up
changes.
