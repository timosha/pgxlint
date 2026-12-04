# Spec Delta: analyzer-core

## Purpose

Makes the golangci-lint plugin settings schema explicit: it mirrors the
standalone configuration options, `skip-tests` included, and unknown setting
keys are rejected — the README plugin example becomes real instead of
failing plugin construction.

## MODIFIED Requirements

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
