// Package b provides negative fixtures for pgx-error-is-check: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Correct errors.Is usage — not flagged.
func errorsIs(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return err
}

// Correct errors.As usage — not flagged.
func errorsAs(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT 1")
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		_ = pgErr.Code
		return err
	}
	return err
}

// Comparison of a NON-pgx sentinel with == — not flagged.
func otherSentinel(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT 1")
	sentinel := errors.New("custom")
	if err == sentinel {
		return err
	}
	return err
}
