// Package b provides negative fixtures for pgx-pool-conn-close: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Release instead of Close — not flagged.
func release(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	_, err = conn.Exec(ctx, "SELECT 1")
	return err
}

// The connection was hijacked — the caller owns it and may close it —
// not flagged.
func hijacked(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	pc := conn.Hijack()
	pc.Close(ctx)
	return nil
}

// A standalone connection from pgx.Connect — not pooled — not flagged.
func standalone(ctx context.Context, dsn string) error {
	pgConn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pgConn.Close(ctx)
	_, err = pgConn.Exec(ctx, "SELECT 1")
	return err
}
