// Package a provides positive fixtures for pgx-tracer-missing.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool created without Tracer — flagged.
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, dsn) // want `\[pgx-tracer-missing\]`
}
