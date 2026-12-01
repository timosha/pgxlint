// Package b provides negative fixtures for pgx-pool-stat-metrics: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Stat accessed — not flagged.
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	go func() {
		_ = pool.Stat()
	}()
	return pool, nil
}
