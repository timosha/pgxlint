// Package b provides negative fixtures for pgx-pool-close-missing: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The pool is closed via defer — not flagged.
func newPool(ctx context.Context, dsn string) error {
	pool, err := pgxpool.NewWithConfig(ctx, mustConfig(dsn))
	if err != nil {
		return err
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, "SELECT 1")
	return err
}

func mustConfig(dsn string) *pgxpool.Config {
	cfg, _ := pgxpool.ParseConfig(dsn)
	return cfg
}
