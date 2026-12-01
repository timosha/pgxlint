// Package a provides positive fixtures for pgx-pool-config.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// No MaxConns — flagged.
func noMaxConns(ctx context.Context, dsn string) error {
	cfg, err := pgxpool.ParseConfig(dsn) // want `\[pgx-pool-config\]`
	if err != nil {
		return err
	}
	cfg.MaxConnLifetimeJitter = 0
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	return nil
}

// MaxConns set but no jitter — flagged.
func noJitter(ctx context.Context, dsn string) error {
	cfg, err := pgxpool.ParseConfig(dsn) // want `\[pgx-pool-config\]`
	if err != nil {
		return err
	}
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	return nil
}
