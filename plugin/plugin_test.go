package plugin

import (
	"testing"

	pgxanalysis "github.com/timosha/pgxlint/internal/analysis"
)

func TestSettingsToConfig(t *testing.T) {
	s := &settings{
		Disabled:             []string{"pgx-v4-import"},
		Enabled:              []string{"pgx-missing-rollback"},
		ConnAllowlist:        []string{"cmd/foo"},
		ExternalCallPackages: []string{"net/http"},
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
}

func TestDefaultSettingsEnableOnByDefaultRules(t *testing.T) {
	s := &settings{}
	cfg := s.toConfig()
	if len(cfg.EnabledRules()) == 0 {
		t.Error("empty settings must enable on-by-default rules")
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
