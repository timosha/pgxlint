# pgxlint

A static analyzer (linter) for [jackc/pgx](https://github.com/jackc/pgx)
v5, the PostgreSQL driver for Go.

pgxlint checks pgx-specific usage patterns that generic Go linters do
not see: transaction management, pool configuration, error handling,
batch operations, and the pgx API surface.

## Rules

The full catalog with severities, documentation links, and a code example
per rule (vulnerable snippet, diagnostic, fix, known false positives) lives
in [docs/rules.md](docs/rules.md) (generated from the rule registry).

Highlights:

- `pgx-missing-rollback` — a transaction without a deferred Rollback
  leaks the connection on panic; Rollback called only in a branch
  without defer is reported as well.
- `pgx-tx-pool-bypass` — pool queries and a nested `Begin` on the same
  pool inside an open transaction: a self-deadlock risk (pgx #2499).
- `pgx-batch-close` / `pgx-acquire-release` — unclosed `BatchResults`
  and unreleased `pool.Acquire` connections (the sqlclosecheck gap,
  golangci-lint #4618).
- `pgx-release-with-open-tx` — `Release()` on a pooled connection whose
  transaction is still open: the pool destroys the connection instead
  of returning it.
- `pgx-pool-conn-close` — `Close()` on the underlying `*pgx.Conn` of a
  pooled connection instead of `Release()`.
- `pgx-rows-err-missing` / `pgx-rows-close-missing` — a `pgx.Rows` value
  that is never checked with `Err()` or never closed, including rows
  from `pgx.BatchResults.Query()` (golangci-lint #4618); supersedes
  rowserrcheck and sqlclosecheck for pgx code.
- `pgx-stdlib-import` — `sql.Open("pgx", ...)` without the blank stdlib
  import fails at runtime with "unknown driver".
- `pgx-placeholder-count` — the number of `$n` placeholders differs
  from the number of query arguments.
- `pgx-namedargs-mix` — a constant SQL query mixes positional `$n` and
  named `@name` placeholders (`pgx.NamedArgs` cannot be combined with
  positional arguments).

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

To delegate the integration to an AI coding agent, copy the prompt from
[Connecting pgxlint with an AI agent](#connecting-pgxlint-with-an-ai-agent).

## Configuration

Every rule can be enabled or disabled individually:

- standalone driver: `-pgx-missing-rollback=false`,
  `-pgx-rowto-missing=true`, `-skip-tests=false`
- golangci-lint settings: `enabled` / `disabled` rule ID lists

The standalone driver also supports the standard go/analysis driver
flags: `-json` (JSON output for tooling), `-c=N` (context lines), and
`-flags` (list all flags). They combine freely with pgxlint flags, e.g.
`pgxlint -skip-tests=false -json ./...`.

Rules off by default: the speculative `pgx-rowto-missing`,
`pgx-tracer-missing`, `pgx-pool-stat-metrics`, plus `pgx-pool-config`
and `pgx-pgerror-code`, disabled after corpus calibration, and the
heuristics `pgx-sql-concat`, `pgx-pool-close-missing`,
`pgx-sendbatch-in-loop`, `pgx-waitfornotification-hold`; a rule joins
the default set only after its false-positive rate is measured on a
corpus of real open-source pgx v5 projects
([docs/corpus-calibration.md](docs/corpus-calibration.md)).

Migration note: the rule ID `pgx-rollback-no-defer` no longer exists —
its detection was merged into `pgx-missing-rollback`. Remove it from
your configuration: the standalone driver fails with "flag provided
but not defined" on the stale flag, and golangci-lint `enabled` /
`disabled` lists silently ignore the stale ID.

When `pgx-rows-close-missing` is enabled, disable sqlclosecheck for pgx
code to avoid duplicate reports: pgxlint covers every `pgx.Rows` value,
including rows from `pgx.BatchResults.Query()`, which sqlclosecheck does
not see.

## Connecting pgxlint with an AI agent

Copy the prompt below and give it to your coding agent in the repository
you want to lint. It is self-contained: the agent does not need access to
the pgxlint repository beyond the files it references.

```text
Integrate pgxlint (a static analyzer for jackc/pgx v5,
https://github.com/timosha/pgxlint) into this repository.

1. Check applicability
   - Confirm the project imports github.com/jackc/pgx/v5 (including the
     /pgxpool, /pgconn, and /pgtype subpackages). If it does not, stop and
     report that pgxlint does not apply to this project.

2. Pick the integration mode
   - If the repository already configures golangci-lint v2 (.golangci.yml
     with version: "2"), use the module plugin route:
     a. Copy .custom-gcl.yml from the pgxlint repository to the repo root
        and run `golangci-lint custom` to build a custom binary. The plugin
        must be built with the same Go toolchain and golang.org/x/tools
        version as the target golangci-lint; check the matrix in
        .custom-gcl.yml before building.
     b. Add the linter to .golangci.yml, merging into the existing linters
        section instead of replacing other linters:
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
                    skip-tests: true
                    conn-allowlist: []
                    external-call-packages: []
   - Otherwise use the standalone driver:
     a. go install github.com/timosha/pgxlint/cmd/pgxlint@latest
     b. Run `pgxlint ./...` from the module root.
     c. Add the same command as a lint step to the existing CI workflow or
        Makefile, following the repository's conventions.

3. Configure rules
   - The default rule set is enabled out of the box; do not disable any
     rule before you have seen real findings.
   - Off-by-default rules: pgx-rowto-missing, pgx-tracer-missing,
     pgx-pool-stat-metrics (speculative), plus pgx-pool-config and
     pgx-pgerror-code (disabled after corpus calibration), and the
     heuristics pgx-sql-concat, pgx-pool-close-missing,
     pgx-sendbatch-in-loop, pgx-waitfornotification-hold. Enable them
     one at a time, review what they report, and keep only those that
     are useful for this codebase.
   - Standalone driver flags: -<rule-id>=true|false for any rule (for
     example -pgx-rowto-missing=true) and -skip-tests=false to include
     _test.go files.
   - golangci-lint: enabled / disabled rule ID lists under
     settings.custom.pgxlint.settings.
   - Use conn-allowlist for packages where a raw *pgx.Conn is intentional
     and external-call-packages for packages whose calls inside an open
     transaction are known to be safe.
   - Rule descriptions, severities, and known false positives are listed
     in docs/rules.md in the pgxlint repository.

4. Triage findings
   - Fix real problems first.
   - For a confirmed false positive, disable that single rule or narrow it
     with the allowlist settings, and leave a comment in the configuration
     explaining why. Never disable the whole linter and never add blanket
     nolint directives.
   - If the existing code produces too many findings to fix in one pass,
     report them and ask how to proceed instead of mass-disabling rules.

5. Verify and report
   - Run the linter and show the number of findings before and after your
     changes.
   - Make sure `go build ./...` and the existing tests still pass.
   - Do not commit. Summarize the files you changed and the configuration
     you chose.
```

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
