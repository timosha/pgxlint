package plugin

import (
	"testing"

	pgxanalysis "github.com/timosha/pgxlint/internal/analysis"
)

func TestSettingsToConfig(t *testing.T) {
	off := false
	s := &settings{
		Disabled:             []string{"pgx-v4-import"},
		Enabled:              []string{"pgx-missing-rollback"},
		ConnAllowlist:        []string{"cmd/foo"},
		ExternalCallPackages: []string{"net/http"},
		SkipTests:            &off,
	}
	cfg := s.toConfig()
	// pgx-missing-rollback is on-by-default; enabling is a no-op but valid.
	if !cfg.IsEnabled("pgx-missing-rollback") {
		t.Error("on-by-default rule must be enabled")
	}
	if cfg.IsEnabled("pgx-v4-import") {
		t.Error("unknown rule IDs must not resolve as enabled")
	}
	foundAllow := false
	for _, p := range cfg.ConnAllowlist {
		if p == "cmd/foo" {
			foundAllow = true
		}
	}
	if !foundAllow {
		t.Errorf("conn allowlist = %v", cfg.ConnAllowlist)
	}
	foundExt := false
	for _, p := range cfg.ExternalCallPackages {
		if p == "net/http" {
			foundExt = true
		}
	}
	if !foundExt {
		t.Errorf("external call packages = %v", cfg.ExternalCallPackages)
	}
	if cfg.SkipTests == nil {
		t.Error("skip-tests must round-trip into Config.SkipTests, got nil")
	} else if *cfg.SkipTests {
		t.Error("SkipTests = true, want false")
	}
	if cfg.SkipTestsEnabled() {
		t.Error("SkipTestsEnabled must be false when skip-tests is false")
	}
}

func TestDefaultSettingsEnableOnByDefaultRules(t *testing.T) {
	s := &settings{}
	cfg := s.toConfig()
	if len(cfg.EnabledRules()) == 0 {
		t.Error("empty settings must enable on-by-default rules")
	}
	// Omitted skip-tests means skip: nil resolves to SkipTestsEnabled()
	// == true, matching the standalone driver default.
	if !cfg.SkipTestsEnabled() {
		t.Error("empty settings must keep the skip-tests default (skip)")
	}
}

func TestDecodeSettingsFromGolangciMap(t *testing.T) {
	// golangci-lint delivers the settings block as a map[string]any decoded
	// from YAML; verify the round-trip through register.DecodeSettings.
	raw := map[string]any{
		"disabled": []any{"pgx-v4-import"},
		"enabled":  []any{"pgx-rowto-missing"},
	}
	p, err := newPlugin(raw)
	if err != nil {
		t.Fatalf("newPlugin: %v", err)
	}
	analyzers, err := p.BuildAnalyzers()
	if err != nil {
		t.Fatalf("BuildAnalyzers: %v", err)
	}
	// No rule has an implementation yet; the analyzer list may be empty but
	// must not error.
	_ = analyzers
	if p.GetLoadMode() == "" {
		t.Error("load mode must be reported")
	}
}

func TestDecodeSkipTestsSetting(t *testing.T) {
	// The documented settings schema includes skip-tests; a settings block
	// that carries it must decode without error (DisallowUnknownFields)
	// and round-trip into Config.SkipTests.
	p, err := newPlugin(map[string]any{"skip-tests": false})
	if err != nil {
		t.Fatalf("newPlugin with skip-tests: false: %v", err)
	}
	pl, ok := p.(*pgxlintPlugin)
	if !ok {
		t.Fatalf("unexpected plugin type %T", p)
	}
	if pl.cfg.SkipTests == nil {
		t.Error("skip-tests: false must round-trip into Config.SkipTests, got nil")
	} else if *pl.cfg.SkipTests {
		t.Error("skip-tests: false must disable skipping")
	}

	p, err = newPlugin(map[string]any{"skip-tests": true})
	if err != nil {
		t.Fatalf("newPlugin with skip-tests: true: %v", err)
	}
	pl = p.(*pgxlintPlugin)
	if !pl.cfg.SkipTestsEnabled() {
		t.Error("skip-tests: true must enable skipping")
	}
}

func TestUnknownSettingsRejected(t *testing.T) {
	raw := map[string]any{"unknown-key": true}
	if _, err := newPlugin(raw); err == nil {
		t.Error("unknown settings keys must be rejected (DisallowUnknownFields)")
	}
}

func TestRuleCatalogValid(t *testing.T) {
	if err := pgxanalysis.ValidateCatalog(); err != nil {
		t.Fatalf("catalog invalid: %v", err)
	}
}
