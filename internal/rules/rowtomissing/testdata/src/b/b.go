// Package b provides negative fixtures for pgx-rowto-missing: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	ID   int
	Name string
}

// CollectRows with RowToStructByPos — not flagged.
func collectRows(ctx context.Context, pool *pgxpool.Pool) ([]User, error) {
	rows, err := pool.Query(ctx, "SELECT id, name FROM users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows[User, pgx.RowScanner](rows, pgx.RowToStructByPos[User])
}
