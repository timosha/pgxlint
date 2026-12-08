// Package a provides positive fixtures for pgx-pool-close-missing.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The pool is created and never closed in the package — flagged.
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn) // want `\[pgx-pool-close-missing\]`
	if err != nil {
		return nil, err
	}
	return pool, nil
}
