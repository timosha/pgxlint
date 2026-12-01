// Package a provides positive fixtures for pgx-placeholder-count.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Three placeholders, two arguments — flagged.
func mismatch(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "SELECT $1, $2, $3", 1, 2) // want `\[pgx-placeholder-count\]`
	return err
}

// One placeholder, two arguments — flagged.
func tooManyArgs(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT $1", 1, 2) // want `\[pgx-placeholder-count\]`
	return err
}
