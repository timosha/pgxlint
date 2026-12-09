# analyzer-core Specification

## Purpose

The pgxlint analyzer core: go/analysis + SSA infrastructure, packaging as a
golangci-lint v2 module plugin, SQL string resolution from Go code, the phase model
of detection, and the testing strategy.

## Requirements

### Requirement: golangci-lint integration
pgxlint SHALL ship as a golangci-lint v2 module plugin: built via `.custom-gcl.yml`
+ `golangci-lint custom`, with no cgo in the default build. The rules SHALL also be
available through a standalone go/analysis driver for CI without golangci-lint. The
plugin settings SHALL mirror the standalone configuration options (`disabled`,
`enabled`, `conn-allowlist`, `external-call-packages`, `skip-tests`) with the same
defaults; unknown setting keys SHALL be rejected.

#### Scenario: Custom golangci-lint build
- **WHEN** the user runs `golangci-lint custom` with a `.custom-gcl.yml` referencing pgxlint
- **THEN** the built binary contains the pgxlint rules and runs them on a project

#### Scenario: Run without golangci-lint
- **WHEN** the user runs the standalone pgxlint driver on a package
- **THEN** diagnostics are reported in the go/analysis format

#### Scenario: Plugin skip-tests false
- **WHEN** the plugin settings contain `skip-tests: false`
- **THEN** the rules analyze `_test.go` files

#### Scenario: Plugin skip-tests default
- **WHEN** the plugin settings omit `skip-tests`
- **THEN** `_test.go` files are skipped, matching the standalone default

#### Scenario: Unknown plugin setting
- **WHEN** the plugin settings contain a key outside the schema
- **THEN** the plugin construction fails with a decoding error

### Requirement: Standalone driver CLI
The standalone driver SHALL keep every standard go/analysis driver flag (`-json`,
`-c`, `-flags`, `-fix`, per-analyzer toggles) working alongside the pgxlint
configuration flags (`-<rule-id>`, `-skip-tests`, `-conn-allowlist`,
`-external-call-packages`, `-phases`). Configuration flags SHALL be consumed by the
driver before the analyzer set is built and SHALL never reach the go/analysis
flag set.

#### Scenario: JSON output
- **WHEN** the user runs `pgxlint -json` on a package
- **THEN** diagnostics are emitted as go/analysis JSON on stdout and the process exits with the driver exit code

#### Scenario: Mixed configuration and driver flags
- **WHEN** the user runs `pgxlint -skip-tests=false -c=2 ./...`
- **THEN** the driver applies the configuration flag, honors the context flag, and reports no unknown-flag error

### Requirement: Plugin build compatibility
The pgxlint module SHALL be built with the same Go toolchain and the same
`golang.org/x/tools` version as the target golangci-lint binary; the supported
version matrix SHALL be documented.

#### Scenario: Version mismatch
- **WHEN** the `x/tools` versions in pgxlint and in golangci-lint differ
- **THEN** the pgxlint documentation states the version alignment required for `golangci-lint custom`

### Requirement: Constant SQL string resolution
The analyzer SHALL compute constant SQL strings for the arguments of
`Query`/`QueryRow`/`Exec`, for the SQL inside `Queue` calls on a `pgx.Batch` value
passed to `SendBatch`, and the constant identifier components of the `CopyFrom`
table (`pgx.Identifier` is a `[]string`, not SQL text) — from string literals and
their concatenations, package constants, and same-package wrapper functions whose
body is resolved via introspection (SSA).

#### Scenario: Literal
- **WHEN** `Exec(ctx, "SELECT 1", ...)` — the argument is a string literal
- **THEN** the SQL is resolved and passed to SQL-dependent rules

#### Scenario: Wrapper
- **WHEN** `getUser(ctx, id)` calls `pool.Query` with a literal inside; analysis starts at the `getUser` call
- **THEN** the SQL is extracted from the wrapper function body

#### Scenario: Wrapper in another package
- **WHEN** the SQL string is built inside a function of another package
- **THEN** the call is marked non-analyzable and SQL rules silently skip it

### Requirement: Non-analyzable SQL policy
SQL with dynamic parts (Squirrel, `fmt.Sprintf` with arbitrary arguments) SHALL be
marked non-analyzable: SQL rules silently skip such calls. The
`--report-unresolved` mode SHALL print a counter of non-analyzable calls for
coverage estimation; it is available only in the standalone driver, not via
golangci-lint (design.md, D8).

#### Scenario: Dynamic SQL
- **WHEN** the argument is the result of `squirrel.Select(...)`
- **THEN** the call is marked non-analyzable and SQL rules skip it

### Requirement: pgx API identification
The analyzer SHALL identify the pgx v5 API by types from the type-checker, not by
variable names: it SHALL distinguish `*pgxpool.Pool`, `pgx.Tx`, `*pgx.Conn`,
`pgx.Batch`, `pgx.BatchResults`, `pgx.Rows`, and `CollectRows` results. Type aliases
and import aliases SHALL be resolved correctly. Values wrapping the pgx API in
user-defined interfaces (the `Querier` pattern) SHALL NOT be flagged as bypass.

#### Scenario: Import alias
- **WHEN** a package imports `pgxpool "github.com/jackc/pgx/v5/pgxpool"` under an alias
- **THEN** the types are identified correctly, no name-based false positives

#### Scenario: Querier wrapper
- **WHEN** a repository issues queries through a user-defined `Querier` interface
- **THEN** the analyzer reports no bypass diagnostic on the wrapper

### Requirement: No pgx dependency in the analyzer build
The analyzer's own build SHALL NOT depend on pgx packages (design decision D9):
the pgx API is identified by import paths and the type information of the
analyzed code only.

#### Scenario: Dependency check
- **WHEN** `go list -deps ./...` is run for the analyzer module
- **THEN** no `github.com/jackc/pgx/...` package appears in the output

### Requirement: Phase model of detection
Detection infrastructure SHALL grow by phases: P1 — pure `go/analysis` AST
(types.Info), P2 — SSA (dataflow, dominators, value intervals), P3 — an SQL-AST
parser (choice — design.md), P4 — schema from migrations. Each rule is enabled at
the earliest phase where its false-positive profile is acceptable; phases are
enabled by configuration flags. Later-phase infrastructure SHALL NOT be a hard
dependency for earlier-phase rules.

#### Scenario: P1 without an SQL parser
- **WHEN** the P3/P4 phase activation flags are off
- **THEN** P1 rules (`pgx-missing-rollback`, `pgx-v4-import`, ...) work

#### Scenario: Precision growth
- **WHEN** the P2 (SSA) phase activation flag is enabled
- **THEN** `pgx-missing-rollback` moves from the "defer in the same block" heuristic to exact reachability analysis of Rollback on all paths

### Requirement: False-positive mitigation policy
Each rule SHALL document its expected false positives and the mitigation mechanism
(package/name allowlists, wrapper handling, opt-in). A rule SHALL NOT join the
default set until its false-positive rate is measured on a corpus of real
open-source pgx v5 projects.

#### Scenario: Corpus measurement
- **WHEN** a new rule is a candidate for the default set
- **THEN** its false-positive rate is measured on a corpus of real projects and the rule joins the default set only at an acceptable level

### Requirement: Rule testing
Each rule SHALL have automated tests reproducing every scenario of its spec:
positive (a diagnostic at the expected place, marked by directives in test-file
comments) and negative. The test corpus SHALL live in the pgxlint repository.

#### Scenario: Rule test
- **WHEN** `go test` runs on a rule package
- **THEN** the test verifies diagnostics at the expected places

### Requirement: Schema from migrations
At phase P4 the analyzer SHALL build a DB schema from goose, golang-migrate, or
atlas migrations: tables, columns, types, indexes (including expression indexes).
An incomplete or unparsable schema SHALL degrade silently: schema-level rules are
skipped, the rest keep working.

#### Scenario: Schema from goose migrations
- **WHEN** the project contains goose migrations with `CREATE TABLE` and `CREATE INDEX`
- **THEN** schema-level rules (`pgx-numeric-cast-index`, the `SELECT *` variant of `pgx-select-scan-count`) use this schema

#### Scenario: Unparsable migration
- **WHEN** a migration contains non-standard SQL the parser does not understand
- **THEN** the schema is considered incomplete and schema-level rules silently skip the affected objects
