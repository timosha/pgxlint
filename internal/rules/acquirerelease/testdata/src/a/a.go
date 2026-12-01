// Package a provides positive fixtures for pgx-acquire-release.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Acquire without any Release — flagged.
func acquireWithoutRelease(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx) // want `\[pgx-acquire-release\]`
	if err != nil {
		return err
	}
	_, err = conn.Exec(ctx, "SELECT 1")
	return err
}

// Early return between Acquire and Release — flagged.
func earlyReturnBeforeRelease(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx) // want `\[pgx-acquire-release\]`
	if err != nil {
		return err
	}
	if err := step(ctx); err != nil {
		return err // exits without Release
	}
	conn.Release()
	return nil
}

func step(ctx context.Context) error { return nil }
