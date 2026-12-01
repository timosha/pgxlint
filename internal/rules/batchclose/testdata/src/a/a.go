// Package a provides positive fixtures for pgx-batch-close.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SendBatch without any Close — flagged.
func sendBatchWithoutClose(ctx context.Context, pool *pgxpool.Pool) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	br := pool.SendBatch(ctx, batch) // want `\[pgx-batch-close\]`
	err := br.QueryRow().Scan(nil)
	return err
}

// Early return between SendBatch and Close — flagged.
func earlyReturnBeforeClose(ctx context.Context, pool *pgxpool.Pool) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	br := pool.SendBatch(ctx, batch) // want `\[pgx-batch-close\]`
	if err := step(ctx); err != nil {
		return err // exits without Close
	}
	return br.Close()
}

func step(ctx context.Context) error { return nil }
