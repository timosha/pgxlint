// Package a provides positive fixtures for pgx-tx-pool-bypass.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// pool.Exec inside the tx interval — flagged.
func poolExecInTx(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil { // want `\[pgx-tx-pool-bypass\]`
		return err
	}
	return tx.Commit(ctx)
}

// pool.Query inside the tx interval — flagged.
func poolQueryInTx(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := pool.Query(ctx, "SELECT 1") // want `\[pgx-tx-pool-bypass\]`
	if err != nil {
		return err
	}
	defer rows.Close()
	return tx.Commit(ctx)
}
