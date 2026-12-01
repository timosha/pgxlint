// Package a provides positive fixtures for pgx-stdlib-import.
package a

import (
	"database/sql"
)

// sql.Open("pgx") without a blank stdlib import — flagged.
func openPgx(dsn string) (*sql.DB, error) {
	return sql.Open("pgx", dsn) // want `\[pgx-stdlib-import\]`
}

// sql.Open("pgx/v5") — flagged.
func openPgxV5(dsn string) (*sql.DB, error) {
	return sql.Open("pgx/v5", dsn) // want `\[pgx-stdlib-import\]`
}
