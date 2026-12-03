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

// tx.Begin (savepoint pseudo-nesting) is not flagged.
func txBeginSavepoint(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	inner, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if err := inner.Commit(ctx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// pool.Begin before the outer Begin is not flagged.
func beginBeforeBegin(ctx context.Context, pool *pgxpool.Pool) error {
	other, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	if err := other.Commit(ctx); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return tx.Commit(ctx)
}

// pgx.BeginFunc on a different pool inside a transaction is not flagged.
func beginFuncOtherPool(ctx context.Context, pool, other *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_ = pgx.BeginFunc(ctx, other, func(t pgx.Tx) error { return t.Commit(ctx) })
	return tx.Commit(ctx)
}

// conn.Begin inside a pool transaction is not flagged.
func connBeginInPoolTx(ctx context.Context, pool *pgxpool.Pool, conn *pgx.Conn) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ct, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	_ = ct.Rollback(ctx)
	return tx.Commit(ctx)
}
