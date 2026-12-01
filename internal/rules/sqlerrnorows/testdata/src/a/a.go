// Package a provides positive fixtures for pgx-sql-errnorows.
package a

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Scan result compared with sql.ErrNoRows — flagged.
func scanVsSQLErrNoRows(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if err == sql.ErrNoRows { // want `\[pgx-sql-errnorows\]`
		return err
	}
	return err
}

// Mirrored form — flagged.
func mirrored(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if sql.ErrNoRows != err { // want `\[pgx-sql-errnorows\]`
		return err
	}
	return err
}
