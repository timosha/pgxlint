// Package a provides positive fixtures for pgx-rows-err-missing.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A pool Query loop with no Err check — flagged at the for statement.
func poolQueryNoErr(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 1")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() { // want `\[pgx-rows-err-missing\]`
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return nil
}

// A BatchResults Query loop with no Err check — flagged.
func batchQueryNoErr(ctx context.Context, pool *pgxpool.Pool) error {
	br := pool.SendBatch(ctx, &pgx.Batch{})
	defer br.Close()
	rows, err := br.Query()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() { // want `\[pgx-rows-err-missing\]`
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return nil
}

// A deferred Err call drops the error and is not a check — flagged.
func deferredErrOnly(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 2")
	if err != nil {
		return err
	}
	defer rows.Close()
	defer rows.Err()  // the deferred result is discarded
	for rows.Next() { // want `\[pgx-rows-err-missing\]`
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return nil
}

// A transaction query loop with no Err check — flagged.
func txQueryNoErr(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, "select 3")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() { // want `\[pgx-rows-err-missing\]`
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return tx.Commit(ctx)
}
