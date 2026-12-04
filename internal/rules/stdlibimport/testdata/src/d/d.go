// Package d provides the skip-tests=false fixture base for
// pgx-stdlib-import: this file does not trigger the rule; the diagnostic
// expectation lives in d_test.go.
package d

import "database/sql"

// Non-triggering use of database/sql keeps the base package valid.
var _ *sql.DB
