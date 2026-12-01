// Command pgxlint is the standalone go/analysis driver for the pgxlint
// rule catalog: it runs the rules on packages without golangci-lint.
package main

import (
	"flag"

	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/registry"
)

func main() {
	cfg := &analysis.Config{}
	registry.RegisterFlags(flag.CommandLine, cfg)
	// Rule enable/disable flags must be parsed before the analyzer set is
	// fixed; multichecker.Main would parse them too late, so parse now.
	flag.Parse()
	analysis.MergeParsedFlags(cfg)
	analyzers := registry.NewAnalyzers(cfg)
	// With no implemented rules the analyzer set is empty; run a no-op
	// analyzer so the driver still reports cleanly on packages.
	if len(analyzers) == 0 {
		analyzers = []*goa.Analyzer{registry.NoopAnalyzer()}
	}
	multichecker.Main(analyzers...)
}
