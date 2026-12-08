// Package a provides positive fixtures for pgx-pool-conn-close.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Close on the underlying conn of a pooled connection — flagged.
func closeUnderlying(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	conn.Conn().Close(ctx) // want `\[pgx-pool-conn-close\]`
	_, err = conn.Exec(ctx, "SELECT 1")
	return err
}

// Close on a rename of the underlying conn — flagged.
func closeUnderlyingRename(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	pc := conn.Conn()
	pc.Close(ctx) // want `\[pgx-pool-conn-close\]`
	return nil
}
