# Spec Delta: pgbouncer-compat

## Purpose

Compatibility of pgx settings with PgBouncer in `mode=transaction`: the
`pgx-queryexecmode` rule warns about an explicit `QueryExecModeCacheStatement`
setting — the mode that breaks prepared statements behind PgBouncer.
Implementation is deferred: the rule is outside the P1-P4 phase catalog of
`lint-rules` until the question of statically detecting a PgBouncer environment
is settled (design.md, OQ7).

## ADDED Requirements

### Requirement: pgx-queryexecmode rule (deferred)
The analyzer SHALL report (Info) when `pgx.QueryExecModeCacheStatement` is set
explicitly: the mode keeps prepared statements on the connection and is
incompatible with PgBouncer `mode=transaction`. The message SHALL suggest
`QueryExecModeCacheDescribe` or `QueryExecModeExec`. An unset value SHALL NOT be
flagged. Not in the P1-P4 catalog; activated once PgBouncer detection (OQ7) is
decided.
Documentation: https://pkg.go.dev/github.com/jackc/pgx/v5#QueryExecMode

#### Scenario: Default mode is not flagged
- **WHEN** the configuration does not set `QueryExecMode` (the pgx default is `QueryExecModeCacheStatement`, pgx conn.go)
- **THEN** no diagnostic is reported — only an explicitly set mode is flagged

#### Scenario: Explicit CacheStatement
- **WHEN** the connection configuration sets `QueryExecModeCacheStatement` explicitly and the rule is enabled
- **THEN** the analyzer reports a `pgx-queryexecmode` diagnostic

#### Scenario: False-positive risk
- **WHEN** `QueryExecModeCacheStatement` is set explicitly in a direct connection without PgBouncer (a legitimate use)
- **THEN** the diagnostic is a possible false positive; the mitigation is that the rule stays off-by-default until OQ7 (PgBouncer environment detection) is resolved and is enabled explicitly via configuration

#### Scenario: Rule disabled by default
- **WHEN** the user runs pgxlint with the default configuration
- **THEN** no `pgx-queryexecmode` diagnostic is reported
