// Package c provides the skip-tests negative fixture for
// pgx-stdlib-import: the sql.Open("pgx") call lives only in the _test.go
// file of this package.
package c

import "database/sql"

// Non-triggering use of database/sql keeps the base package valid.
var _ *sql.DB
