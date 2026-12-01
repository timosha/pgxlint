// Package c provides P2 fixtures for pgx-missing-rollback (rename
// tracking and exact reachability).
package c

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Renamed tx with a deferred Rollback on the rename — not flagged.
func renamedWithRollback(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	tx2 := tx
	defer func() { _ = tx2.Rollback(ctx) }()
	return tx.Commit(ctx)
}

// Renamed tx without any Rollback — flagged.
func renamedWithoutRollback(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-missing-rollback\]`
	if err != nil {
		return err
	}
	tx2 := tx
	return tx2.Commit(ctx)
}

// Rollback on every path (both branches) without defer — at P2 this is
// compliant (exact reachability), unlike the P1 heuristic which treats
// any Rollback as handling.
func rollbackEveryPath(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	if ok := check(); ok {
		if err := tx.Commit(ctx); err != nil {
			return tx.Rollback(ctx)
		}
		return nil
	}
	return tx.Rollback(ctx)
}

func check() bool { return true }
