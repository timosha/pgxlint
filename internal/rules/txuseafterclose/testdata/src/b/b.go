// Package b provides negative fixtures for pgx-tx-use-after-close: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// tx methods only before Commit — not flagged.
func methodsBeforeCommit(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// tx methods only before Rollback (in the error branch) — not flagged.
func methodsBeforeRollback(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

// Pool call after Commit — not this rule (no tx method involved).
func poolAfterCommit(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_, err = pool.Exec(ctx, "SELECT 1")
	return err
}
