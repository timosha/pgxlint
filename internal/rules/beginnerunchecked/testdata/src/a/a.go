// Package a provides positive fixtures for pgx-begin-err-unchecked.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// tx.Exec before the err check — flagged.
func execBeforeCheck(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-begin-err-unchecked\]`
	_, _ = tx.Exec(ctx, "SELECT 1")
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// tx.Commit before the err check — flagged.
func commitBeforeCheck(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-begin-err-unchecked\]`
	_ = err
	return tx.Commit(ctx)
}
