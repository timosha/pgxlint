// Package b provides negative fixtures for pgx-tx-pool-bypass: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool call BEFORE Begin — not flagged.
func beforeBegin(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return tx.Commit(ctx)
}

// Pool call AFTER Commit — not flagged.
func afterCommit(ctx context.Context, pool *pgxpool.Pool) error {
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

// tx.Exec inside the interval — not flagged (the transaction itself).
func txExecInTx(ctx context.Context, pool *pgxpool.Pool) error {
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

// Pool passed to a helper (txbypass domain) — not flagged here.
func helper(ctx context.Context, pool *pgxpool.Pool) error {
	return doWork(ctx, pool)
}

func doWork(ctx context.Context, q interface {
	Exec(ctx context.Context, sql string, args ...any) (pgx.CommandTag, error)
}) error {
	_, err := q.Exec(ctx, "SELECT 1")
	return err
}
