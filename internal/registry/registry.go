// Package registry wires the rule catalog into runnable analyzer sets.
// It imports the rule packages (triggering their self-registration) and
// exposes the drivers' entry points; internal/analysis stays cycle-free
// by never importing rule packages.
package registry

import (
	"flag"

	goa "golang.org/x/tools/go/analysis"

	_ "github.com/timosha/pgxlint/internal/rules"

	"github.com/timosha/pgxlint/internal/analysis"
)

// NewAnalyzers returns the analyzers enabled by cfg.
func NewAnalyzers(cfg *analysis.Config) []*goa.Analyzer {
	return analysis.NewAnalyzers(cfg)
}

// RegisterFlags registers the standalone driver flags on fs: per-rule
// enable/disable flags plus shared configuration flags. Call
// analysis.MergeParsedFlags(cfg) after parsing.
func RegisterFlags(fs *flag.FlagSet, cfg *analysis.Config) {
	analysis.RegisterFlags(fs, cfg)
}

// NoopAnalyzer returns the placeholder analyzer (empty reports while rule
// implementations are pending).
func NoopAnalyzer() *goa.Analyzer {
	return analysis.NoopAnalyzer()
}
