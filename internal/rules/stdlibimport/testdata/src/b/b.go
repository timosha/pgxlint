// Package b provides negative fixtures for pgx-stdlib-import: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"database/sql"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Blank stdlib import present — not flagged.
func openPgx(dsn string) (*sql.DB, error) {
	return sql.Open("pgx", dsn)
}

// Non-pgx driver — not flagged.
func openOther(dsn string) (*sql.DB, error) {
	return sql.Open("postgres", dsn)
}
