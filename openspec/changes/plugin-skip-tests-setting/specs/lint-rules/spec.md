# Spec Delta: lint-rules

## Purpose

Removes the documented `pgx-stdlib-import` limitation: the `sql.Open` scan
honors the skip-tests configuration like every other rule.

## MODIFIED Requirements

### Requirement: pgx-stdlib-import rule
The analyzer SHALL report (High) when a package calls `sql.Open("pgx"/"pgx/v5",
dsn)` without a blank import of `github.com/jackc/pgx/v5/stdlib` — a runtime
"unknown driver" error. The message suggests checking the stdlib import (the driver
may be registered in another package).

Phase: P1.
Mitigation: add the blank import or register `stdlib` centrally; otherwise
disable via configuration.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib

#### Scenario: sql.Open without stdlib
- **WHEN** a package calls `sql.Open("pgx", dsn)` and contains no blank import of `github.com/jackc/pgx/v5/stdlib`
- **THEN** the analyzer reports a `pgx-stdlib-import` diagnostic

#### Scenario: Blank stdlib import is not flagged
- **WHEN** the package contains a blank import of `github.com/jackc/pgx/v5/stdlib`
- **THEN** no `pgx-stdlib-import` diagnostic is reported

#### Scenario: sql.Open only in a test file is not flagged
- **WHEN** `sql.Open("pgx", dsn)` appears only in a `_test.go` file and the skip-tests configuration is on
- **THEN** no `pgx-stdlib-import` diagnostic is reported
