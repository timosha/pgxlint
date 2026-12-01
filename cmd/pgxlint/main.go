// Command pgxlint is the standalone go/analysis driver for the pgxlint
// rule catalog: it runs the rules on packages without golangci-lint.
package main

import (
	"flag"
	"os"

	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/registry"
)

func main() {
	cfg := &analysis.Config{}
	// pgxlint configuration flags select the analyzer set, so they must be
	// parsed before multichecker.Main fixes it; route them to a private flag
	// set and let multichecker register and parse the standard go/analysis
	// driver flags (-json, -c, -flags, per-analyzer toggles) itself.
	cfgArgs, driverArgs := analysis.RouteArgs(os.Args[1:])
	fs := flag.NewFlagSet("pgxlint", flag.ExitOnError)
	registry.RegisterFlags(fs, cfg)
	_ = fs.Parse(cfgArgs)
	analysis.MergeParsedFlags(cfg)
	os.Args = append(os.Args[:1:1], driverArgs...)
	analyzers := registry.NewAnalyzers(cfg)
	// With no implemented rules the analyzer set is empty; run a no-op
	// analyzer so the driver still reports cleanly on packages.
	if len(analyzers) == 0 {
		analyzers = []*goa.Analyzer{registry.NoopAnalyzer()}
	}
	multichecker.Main(analyzers...)
}
