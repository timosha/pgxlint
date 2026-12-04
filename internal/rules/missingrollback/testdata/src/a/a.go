// Package a provides positive fixtures for pgx-missing-rollback.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func noRollback(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-missing-rollback\]`
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func noRollbackConn(ctx context.Context, conn *pgx.Conn) error {
	tx, err := conn.Begin(ctx) // want `\[pgx-missing-rollback\]`
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// deferredRollbackHasDeferInClosure is flagged: the deferred closure calls
// Rollback on a DIFFERENT variable name.
func wrongVar(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-missing-rollback\]`
	if err != nil {
		return err
	}
	other, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = other.Rollback(ctx) }()
	return tx.Commit(ctx)
}

// Rollback only inside an error branch without defer — a panic unwinds
// without rolling back and leaks the connection: flagged.
func rollbackInBranch(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-missing-rollback\]`
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}
