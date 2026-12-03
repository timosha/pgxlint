package analysis

import (
	"flag"
	"slices"
	"testing"
)

func registerRoutingTestRules(t *testing.T) {
	t.Helper()
	example := func() *RuleExample {
		return &RuleExample{Bad: "b", Diag: "d", Good: "g", FalsePositives: "f"}
	}
	for _, r := range []*Rule{
		{ID: "pgx-rowto-missing", Severity: SeverityInfo, Phase: Phase1, Doc: "t", DocURL: "https://example.com", OffByDefault: true, Example: example()},
		{ID: "pgx-missing-rollback", Severity: SeverityHigh, Phase: Phase2, Doc: "t", DocURL: "https://example.com", Example: example()},
	} {
		if !registered[r.ID] {
			RegisterRule(r)
		}
	}
}

func TestRouteArgs(t *testing.T) {
	registerRoutingTestRules(t)
	cases := []struct {
		name string
		in   []string
		cfg  []string
		drv  []string
	}{
		{"empty", nil, nil, nil},
		{"package only", []string{"./..."}, nil, []string{"./..."}},
		{"standard flag passes through", []string{"-json", "./..."}, nil, []string{"-json", "./..."}},
		{"config and driver flags", []string{"-skip-tests=false", "-c=2", "./..."}, []string{"-skip-tests=false"}, []string{"-c=2", "./..."}},
		{"two-token value", []string{"-phases", "1,2", "./..."}, []string{"-phases", "1,2"}, []string{"./..."}},
		{"inline value with equals", []string{"-conn-allowlist=cmd/...,internal/cmd/...", "./..."}, []string{"-conn-allowlist=cmd/...,internal/cmd/..."}, []string{"./..."}},
		{"bare rule flag", []string{"-pgx-rowto-missing", "./..."}, []string{"-pgx-rowto-missing"}, []string{"./..."}},
		{"bool never consumes next token", []string{"-pgx-rowto-missing", "true", "./..."}, []string{"-pgx-rowto-missing"}, []string{"true", "./..."}},
		{"single dash is positional", []string{"-", "./..."}, nil, []string{"-", "./..."}},
		{"terminator", []string{"--", "-json"}, nil, []string{"--", "-json"}},
		{"flags after positional are package args", []string{"./...", "-json"}, nil, []string{"./...", "-json"}},
		{"unknown flag passes through", []string{"-unknown", "-json", "./..."}, nil, []string{"-unknown", "-json", "./..."}},
		{"hyphen ours vs underscore native", []string{"-pgx-missing-rollback=false", "-pgx_missing_rollback=false", "./..."}, []string{"-pgx-missing-rollback=false"}, []string{"-pgx_missing_rollback=false", "./..."}},
		{"help", []string{"help"}, nil, []string{"help"}},
		{"help analyzer", []string{"help", "pgx_missing_rollback"}, nil, []string{"help", "pgx_missing_rollback"}},
		{"missing value left for FlagSet", []string{"-phases"}, []string{"-phases"}, nil},
		{"double dash ours", []string{"--skip-tests=false", "./..."}, []string{"--skip-tests=false"}, []string{"./..."}},
		{"bare skip-tests", []string{"-skip-tests", "./internal/..."}, []string{"-skip-tests"}, []string{"./internal/..."}},
		{"value then driver flag", []string{"-phases", "1", "-json", "./..."}, []string{"-phases", "1"}, []string{"-json", "./..."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, drv := RouteArgs(tc.in)
			if !slices.Equal(cfg, tc.cfg) {
				t.Errorf("cfg = %q, want %q", cfg, tc.cfg)
			}
			if !slices.Equal(drv, tc.drv) {
				t.Errorf("driver = %q, want %q", drv, tc.drv)
			}
		})
	}
}

// TestRouteArgsKnowsRegisteredFlags guards against adding a configuration
// flag to RegisterFlags without teaching RouteArgs about it.
func TestRouteArgsKnowsRegisteredFlags(t *testing.T) {
	registerRoutingTestRules(t)
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	RegisterFlags(fs, &Config{})
	fs.VisitAll(func(f *flag.Flag) {
		cfg, drv := RouteArgs([]string{"-" + f.Name + "=v", "./pkg"})
		if len(cfg) != 1 || cfg[0] != "-"+f.Name+"=v" || len(drv) != 1 {
			t.Errorf("flag -%s is not routed to the configuration flag set (cfg=%q driver=%q)", f.Name, cfg, drv)
		}
	})
}
