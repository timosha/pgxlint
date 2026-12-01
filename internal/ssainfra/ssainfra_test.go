package ssainfra

import (
	"testing"

	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

// TestSSAAvailable verifies the SSA infrastructure produces a package
// for a simple fixture.
func TestSSAAvailable(t *testing.T) {
	a := &goa.Analyzer{
		Name:     "ssa_check",
		Doc:      "verify SSA availability",
		Requires: []*goa.Analyzer{Analyzer},
		Run: func(pass *goa.Pass) (interface{}, error) {
			if Pkg(pass) == nil {
				pass.Report(goa.Diagnostic{Pos: 0, Message: "no SSA package"})
			}
			return nil, nil
		},
	}
	analysistest.Run(t, analysistest.TestData(), a, "a")
}
