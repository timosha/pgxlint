# Proposal: Add skip-tests to the plugin settings schema

## Why

The README documents `skip-tests` in the golangci-lint plugin settings
example (the configuration block and the AI-agent prompt), but the plugin
settings schema (`plugin/plugin.go`) has no such field. Because the plugin
decodes settings with `DisallowUnknownFields`, copying the README example
fails plugin construction with a decoding error — the documented setting
breaks the documented configuration. User feedback on v0.5.0: "Plugin schema
v0.5.0: unchanged — still no skip-tests field (README example remains
aspirational)".

The same pass removes the documented `pgx-stdlib-import` limitation: its
package-level `sql.Open` scan ignores the skip-tests configuration, so a
`_test.go` file relying on cross-package driver registration is reported.

## What Changes

- The plugin settings schema gains `skip-tests` (JSON key `skip-tests`,
  `*bool`), proxied into `Config.SkipTests`; the default (field omitted)
  matches the standalone driver: skip `_test.go` files.
- `pgx-stdlib-import` honors the skip-tests configuration in its `sql.Open`
  scan — the known limitation documented in docs/rules.md is removed.
- `.custom-gcl.yml` example settings gain `skip-tests`; the compatibility
  matrix row moves to the release tag.

## Capabilities

### Modified Capabilities

- `analyzer-core`: MODIFIED the `golangci-lint integration` requirement —
  the plugin settings mirror the standalone configuration options and
  unknown setting keys are rejected.
- `lint-rules`: MODIFIED the `pgx-stdlib-import rule` requirement — a
  `sql.Open` call found only in a `_test.go` file is not reported while the
  skip-tests configuration is on.

## Impact

- Affected specs: `analyzer-core`, `lint-rules` (deltas in `specs/`).
- Affected code: `plugin/plugin.go` (settings field + mapping),
  `plugin/plugin_test.go`, `internal/rules/stdlibimport` (scan + fixtures),
  `.custom-gcl.yml`, regenerated `docs/rules.md`.
- No change for users who do not set the field: golangci mode already skips
  test files and keeps skipping them.
