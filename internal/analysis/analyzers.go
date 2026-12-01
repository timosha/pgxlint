package analysis

import (
	"flag"
	"fmt"
	"strconv"

	goa "golang.org/x/tools/go/analysis"
)

// ConfigFlagName is the flag prefix used by the standalone driver to
// enable/disable individual rules: -pgx-missing-rollback=false.
// The flags are registered per-rule by RegisterFlags.

// NewAnalyzers builds the analyzers for the rules enabled by cfg, in a
// deterministic catalog order. Rules whose implementation phase is not
// reached yet (NewAnalyzer == nil) are skipped; they register in their
// implementation tasks.
func NewAnalyzers(cfg *Config) []*goa.Analyzer {
	cfg.normalize()
	SetSkipTestFiles(cfg.SkipTestsEnabled())
	var out []*goa.Analyzer
	for _, r := range allRules {
		if r.NewAnalyzer == nil {
			continue
		}
		if !cfg.IsEnabled(r.ID) {
			continue
		}
		a := r.NewAnalyzer(cfg)
		if a != nil {
			out = append(out, a)
		}
	}
	return out
}

// RegisterFlags registers standalone-driver flags on the given flag set
// (use flag.CommandLine for a driver binary): -<rule-id>=true|false for
// every catalog rule plus shared configuration flags. The effective
// enable/disable lists are merged into cfg after flag parsing via
// MergeParsedFlags.
func RegisterFlags(fs *flag.FlagSet, cfg *Config) {
	if fs == nil {
		return
	}
	for _, r := range allRules {
		rule := r
		def := rule.DefaultEnabled()
		defOn := new(bool)
		fs.BoolVar(defOn, rule.ID, def, fmt.Sprintf("enable rule %s (default %t)", rule.ID, def))
		ruleFlagTargets[rule.ID] = defOn
	}
	fs.BoolFunc("skip-tests", "skip _test.go files (default true)", func(s string) error {
		v, err := strconv.ParseBool(s)
		if err != nil {
			return fmt.Errorf("invalid skip-tests value %q: %w", s, err)
		}
		cfg.SkipTests = &v
		return nil
	})
	fs.Func("conn-allowlist", "comma-separated package path patterns where *pgx.Conn is allowed (pgx-conn-in-service)", func(s string) error {
		cfg.ConnAllowlist = ParseFlagList(s)
		return nil
	})
	fs.Func("external-call-packages", "comma-separated marker packages for pgx-external-call-in-tx", func(s string) error {
		cfg.ExternalCallPackages = ParseFlagList(s)
		return nil
	})
	fs.Func("phases", "comma-separated active phases (1,2,3,4); default: all shipped phases", func(s string) error {
		for _, part := range ParseFlagList(s) {
			var p Phase
			switch part {
			case "1", "P1", "p1":
				p = Phase1
			case "2", "P2", "p2":
				p = Phase2
			case "3", "P3", "p3":
				p = Phase3
			case "4", "P4", "p4":
				p = Phase4
			default:
				return fmt.Errorf("invalid phase %q", part)
			}
			cfg.Phases = append(cfg.Phases, p)
		}
		return nil
	})
}

// ruleFlagTargets holds the parsed per-rule flag targets between
// registration and MergeParsedFlags.
var ruleFlagTargets = map[string]*bool{}

// MergeParsedFlags folds the parsed per-rule flags into cfg.Enabled and
// cfg.Disabled. It must run after the flag set has been parsed. Flags left
// at their default value are skipped, so the default configuration stays
// empty (all on-by-default rules run).
func MergeParsedFlags(cfg *Config) {
	for _, r := range allRules {
		on, ok := ruleFlagTargets[r.ID]
		if !ok {
			continue
		}
		if *on && r.OffByDefault {
			cfg.Enabled = append(cfg.Enabled, r.ID)
		} else if !*on && !r.OffByDefault {
			cfg.Disabled = append(cfg.Disabled, r.ID)
		}
	}
}

// NoopAnalyzer is a no-op analyzer used as a placeholder while the rule
// implementations are pending: it lets the standalone driver run cleanly
// (empty report, exit 0) on any package.
func NoopAnalyzer() *goa.Analyzer {
	return &goa.Analyzer{
		Name: "pgxlint",
		Doc:  "placeholder analyzer while pgxlint rules are pending",
		Run:  func(*goa.Pass) (interface{}, error) { return nil, nil },
	}
}
