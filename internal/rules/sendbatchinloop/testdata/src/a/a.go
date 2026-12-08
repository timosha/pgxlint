// Package a provides positive fixtures for pgx-sendbatch-in-loop.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SendBatch inside a range loop — flagged.
func batchPerIteration(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
	for _, id := range ids {
		batch := &pgx.Batch{}
		batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
		br := pool.SendBatch(ctx, batch) // want `\[pgx-sendbatch-in-loop\]`
		if err := br.Close(); err != nil {
			return err
		}
	}
	return nil
}

// SendBatch on a transaction inside a loop — flagged.
func txBatchPerIteration(ctx context.Context, tx pgx.Tx, ids []int) error {
	for _, id := range ids {
		batch := &pgx.Batch{}
		batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
		br := tx.SendBatch(ctx, batch) // want `\[pgx-sendbatch-in-loop\]`
		if err := br.Close(); err != nil {
			return err
		}
	}
	return nil
}
