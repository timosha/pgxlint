// Package a provides positive fixtures for pgx-tx-use-after-close.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// tx.Exec after Commit — flagged.
func execAfterCommit(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "SELECT 2") // want `\[pgx-tx-use-after-close\]`
	return err
}

// tx.QueryRow after Rollback — flagged.
func queryAfterRollback(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		_ = tx.Rollback(ctx)
		_, _ = tx.Query(ctx, "SELECT 2") // want `\[pgx-tx-use-after-close\]`
		return err
	}
	return tx.Commit(ctx)
}
