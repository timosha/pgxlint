// Package ssainfra wires golang.org/x/tools/go/ssa into the pgxlint
// driver: P2 rules require the buildssa analyzer; P1 rules never depend
// on it (the phase model guarantees earlier-phase rules keep working
// without later-phase infrastructure).
package ssainfra

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"
)

// Analyzer is the shared SSA builder used by P2 rules: it runs after the
// type-checker and exposes the package's SSA program via its result.
var Analyzer = buildssa.Analyzer

// Pkg returns the SSA package built for the pass, or nil when SSA
// construction is unavailable (later-phase infrastructure missing must
// never break earlier-phase rules).
func Pkg(pass *analysis.Pass) *ssa.Package {
	v, ok := pass.ResultOf[buildssa.Analyzer]
	if !ok {
		return nil
	}
	bssa, ok := v.(*buildssa.SSA)
	if !ok {
		return nil
	}
	return bssa.Pkg
}
