# Design

## Context

- Standalone: `-skip-tests` (BoolFunc, `internal/analysis/analyzers.go`) →
  `Config.SkipTests *bool` (nil = skip, `internal/analysis/config.go`) → the
  process-wide switch `SetSkipTestFiles` (`internal/analysis/skiptests.go`);
  all rules honor it via `analysis.SkipTestFile`.
- Plugin: `settings` (`plugin/plugin.go`) has four fields (`disabled`,
  `enabled`, `conn-allowlist`, `external-call-packages`) and maps to
  `Config` without `SkipTests`; `register.DecodeSettings[settings]` uses
  `DisallowUnknownFields` (asserted by `TestUnknownSettingsRejected`), so the
  README's `skip-tests: true` line fails plugin construction today.
- `pgx-stdlib-import` scans package files for `sql.Open("pgx"/"pgx/v5", ...)`
  without consulting `SkipTestFile` — the only rule not honoring the
  configuration (the known limitation in docs/rules.md; corpus-calibration.md
  already proposes the fix).

## Goals / Non-Goals

- Goals: plugin settings parity with standalone for `skip-tests`; one uniform
  skip-tests semantic across rules and modes.
- Non-Goals: no new rules; no changes to the other plugin settings; no
  driver-level file filtering — the per-rule `SkipTestFile` check stays the
  mechanism in both modes.

## Decisions

- D1. `settings.SkipTests *bool` with JSON key `skip-tests`; `toConfig()`
  copies it into `Config.SkipTests`. `nil` keeps the shared default
  (`SkipTestsEnabled()`: skip), so omitting the field reproduces both the
  standalone default and the previous golangci behavior — no behavior change
  for existing plugin users.
- D2. `pgx-stdlib-import` honors `analysis.SkipTestFile` in the scan that
  looks for `sql.Open` calls: with skip-tests on, a call found only in
  `_test.go` files is not reported. The blank-import suppression stays
  package-wide (imports of any file, including test files, suppress the
  diagnostic) — the defect is about the package missing the registration,
  and the message already suggests central registration.
- D3. `.custom-gcl.yml`: add `skip-tests: true` to the commented settings
  example so the repo's own example matches the README; move the
  compatibility matrix row's pgxlint tag to the release tag.

## Risks / Trade-offs

- A plugin user who copies `skip-tests: true` today gets an error; after the
  change the same config works — no migration needed.
- The stdlib-import fix reduces findings in test files; that is the
  documented intent of skip-tests, not a regression.

## Open Questions

- (none)
