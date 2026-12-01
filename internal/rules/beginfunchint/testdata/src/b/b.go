// Package b provides negative fixtures for pgx-begin-func-hint: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Branching manual transaction (Rollback in an error branch) — not
// flagged.
func branching(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

// Loop inside the transaction — not flagged.
func loopInside(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	for i := 0; i < 3; i++ {
		if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// BeginFunc — not flagged.
func withBeginFunc(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT 1")
		return err
	})
}

// Two transactions — not flagged (not a single linear pair).
func twoTx(ctx context.Context, pool *pgxpool.Pool) error {
	tx1, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	if err := tx1.Commit(ctx); err != nil {
		return err
	}
	tx2, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	return tx2.Commit(ctx)
}
