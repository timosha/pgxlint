// Package a provides positive fixtures for pgx-rollback-no-defer.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Rollback only inside an error branch without defer — flagged.
func rollbackInBranch(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-rollback-no-defer\]`
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}
