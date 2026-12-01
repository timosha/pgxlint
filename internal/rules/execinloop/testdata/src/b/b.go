// Package b provides negative fixtures for pgx-exec-in-loop: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Retry loop with time.Sleep between attempts — not flagged.
func retryLoop(ctx context.Context, pool *pgxpool.Pool) error {
	for attempt := 0; attempt < 3; attempt++ {
		_, err := pool.Exec(ctx, "UPDATE t SET x=1")
		if err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return nil
}

// Batch usage in the loop — not flagged.
func batchLoop(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
	for _, id := range ids {
		batch := &pgx.Batch{}
		batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
		br := pool.SendBatch(ctx, batch)
		if err := br.Close(); err != nil {
			return err
		}
	}
	return nil
}

// No loop — not flagged.
func noLoop(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT 1")
	return err
}

// Loop without pgx calls — not flagged.
func plainLoop(ids []int) int {
	sum := 0
	for _, id := range ids {
		sum += id
	}
	return sum
}
