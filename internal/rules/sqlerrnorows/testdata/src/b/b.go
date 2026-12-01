// Package b provides negative fixtures for pgx-sql-errnorows: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Comparison with pgx.ErrNoRows — not flagged.
func pgxErrNoRows(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return err
}

// errors.Is with sql.ErrNoRows on an arbitrary error — not this rule's
// domain at P1 (no pgx origin).
func arbitraryErr(ctx context.Context, pool *pgxpool.Pool) error {
	err := doWork()
	if errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

func doWork() error { return nil }
