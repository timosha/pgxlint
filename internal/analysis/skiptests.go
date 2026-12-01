package analysis

import (
	"go/ast"
	"go/token"
	"strings"
)

// skipTestFiles is the process-wide test-file skip flag. It is constant
// for the whole driver run (set once at analyzer build time), so a
// package variable is race-free.
var skipTestFiles = true

// SetSkipTestFiles sets the test-file skip flag (called once by
// NewAnalyzers before any analysis runs).
func SetSkipTestFiles(v bool) { skipTestFiles = v }

// SkipTestFile reports whether the file should be skipped: _test.go
// files are skipped by default because the test-heavy patterns
// (table-driven setup loops, require-based error checks) dominate the
// false-positive profile measured on the corpus.
func SkipTestFile(fset *token.FileSet, file *ast.File) bool {
	if !skipTestFiles || fset == nil {
		return false
	}
	return strings.HasSuffix(fset.Position(file.Pos()).Filename, "_test.go")
}
