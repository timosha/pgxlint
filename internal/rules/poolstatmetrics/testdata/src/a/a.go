// Package a provides positive fixtures for pgx-pool-stat-metrics.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool created, Stat never accessed — flagged.
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, dsn) // want `\[pgx-pool-stat-metrics\]`
}
