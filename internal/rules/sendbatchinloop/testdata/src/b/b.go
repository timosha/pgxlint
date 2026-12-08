// Package b provides negative fixtures for pgx-sendbatch-in-loop: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Queries queued in the loop, one SendBatch after it — not flagged.
func oneBatchAfterLoop(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
	batch := &pgx.Batch{}
	for _, id := range ids {
		batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
	}
	return pool.SendBatch(ctx, batch).Close()
}

// No loop — not flagged.
func noLoop(ctx context.Context, pool *pgxpool.Pool) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	return pool.SendBatch(ctx, batch).Close()
}
