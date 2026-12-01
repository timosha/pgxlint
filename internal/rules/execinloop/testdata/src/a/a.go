// Package a provides positive fixtures for pgx-exec-in-loop.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Exec inside a range loop — flagged.
func execInRange(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
	for _, id := range ids {
		_, err := pool.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id) // want `\[pgx-exec-in-loop\]`
		if err != nil {
			return err
		}
	}
	return nil
}

// Query inside a classic for loop — flagged.
func queryInFor(ctx context.Context, pool *pgxpool.Pool, n int) error {
	for i := 0; i < n; i++ {
		_, err := pool.Query(ctx, "SELECT 1") // want `\[pgx-exec-in-loop\]`
		if err != nil {
			return err
		}
	}
	return nil
}
