// Package b provides negative fixtures for pgx-pgerror-code: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Compliant errors.As + code-check retry — not flagged (a same-package
// retry suppresses).
func compliantRetry(ctx context.Context, pool *pgxpool.Pool) error {
	for attempt := 0; attempt < 3; attempt++ {
		_, err := pool.Exec(ctx, "UPDATE t SET x=1")
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001") {
			time.Sleep(time.Second)
			continue
		}
		return err
	}
	return nil
}

// Non-retryable code (unique violation) without a retry — not flagged.
func uniqueViolation(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "INSERT INTO t VALUES (1)")
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return err
	}
	return err
}

// Custom error handling without pgconn.PgError — not flagged.
func customError(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "UPDATE t SET x=1")
	if err != nil && err.Error() == "boom" {
		return err
	}
	return err
}
