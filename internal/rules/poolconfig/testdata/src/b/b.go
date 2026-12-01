// Package b provides negative fixtures for pgx-pool-config: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Fully configured pool — not flagged.
func fullyConfigured(ctx context.Context, dsn string) error {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return err
	}
	cfg.MaxConns = 10
	cfg.MaxConnLifetimeJitter = time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	return nil
}

// No pool configuration at all — not flagged (rule requires a Config
// value tracked into a pool construction).
func unrelated(ctx context.Context) error {
	return nil
}
