// Package plugin exposes the pgxlint rule catalog as a golangci-lint v2
// module plugin via github.com/golangci/plugin-module-register.
package plugin

import (
	"fmt"

	goa "golang.org/x/tools/go/analysis"

	"github.com/golangci/plugin-module-register/register"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/registry"
)

// settings is the golangci-lint settings block of the pgxlint linter
// (linters.settings.custom.pgxlint.settings).
type settings struct {
	// Disabled lists rule IDs to disable.
	Disabled []string `json:"disabled"`
	// Enabled lists rule IDs to enable explicitly (required for
	// off-by-default rules).
	Enabled []string `json:"enabled"`
	// ConnAllowlist lists package path patterns where *pgx.Conn is allowed
	// (pgx-conn-in-service).
	ConnAllowlist []string `json:"conn-allowlist"`
	// ExternalCallPackages lists marker packages for
	// pgx-external-call-in-tx.
	ExternalCallPackages []string `json:"external-call-packages"`
	// SkipTests skips _test.go files; nil means skip, matching the
	// standalone driver default.
	SkipTests *bool `json:"skip-tests"`
}

func init() {
	register.Plugin("pgxlint", newPlugin)
}

func newPlugin(conf any) (register.LinterPlugin, error) {
	s, err := register.DecodeSettings[settings](conf)
	if err != nil {
		return nil, fmt.Errorf("decode pgxlint settings: %w", err)
	}
	return &pgxlintPlugin{cfg: s.toConfig()}, nil
}

func (s *settings) toConfig() *analysis.Config {
	return &analysis.Config{
		Disabled:             s.Disabled,
		Enabled:              s.Enabled,
		ConnAllowlist:        s.ConnAllowlist,
		ExternalCallPackages: s.ExternalCallPackages,
		SkipTests:            s.SkipTests,
	}
}

type pgxlintPlugin struct {
	cfg *analysis.Config
}

func (p *pgxlintPlugin) BuildAnalyzers() ([]*goa.Analyzer, error) {
	return registry.NewAnalyzers(p.cfg), nil
}

func (p *pgxlintPlugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}
