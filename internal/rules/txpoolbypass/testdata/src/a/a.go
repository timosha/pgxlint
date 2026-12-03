// Package a provides positive fixtures for pgx-tx-pool-bypass.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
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

// pool.Begin inside a transaction — flagged.
func poolBeginInTx(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tx2, err := pool.Begin(ctx) // want `\[pgx-tx-pool-bypass\]`
	if err != nil {
		return err
	}
	_ = tx2.Rollback(ctx)
	return tx.Commit(ctx)
}

// pool.BeginTx inside a transaction — flagged.
func poolBeginTxInTx(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var opts pgx.TxOptions
	_, err = pool.BeginTx(ctx, opts) // want `\[pgx-tx-pool-bypass\]`
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// pgx.BeginFunc on the same pool inside a transaction — flagged.
func beginFuncInTx(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = pgx.BeginFunc(ctx, pool, func(t pgx.Tx) error { return t.Commit(ctx) }) // want `\[pgx-tx-pool-bypass\]`
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// pgx.BeginTxFunc on the same pool inside a transaction — flagged.
func beginTxFuncInTx(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{}, func(t pgx.Tx) error { return t.Commit(ctx) }) // want `\[pgx-tx-pool-bypass\]`
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
