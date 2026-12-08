// Package b provides negative fixtures for pgx-waitfornotification-hold:
// no diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A dedicated connection from pgx.Connect — not pooled — not flagged.
func dedicated(ctx context.Context, dsn string) error {
	pgConn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pgConn.Close(ctx)
	_, err = pgConn.WaitForNotification(ctx)
	return err
}

// The connection was hijacked — the caller owns it — not flagged.
func hijacked(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	pgConn := conn.Hijack()
	defer pgConn.Close(ctx)
	_, err = pgConn.WaitForNotification(ctx)
	return err
}
