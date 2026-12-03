// Package a provides positive fixtures for pgx-rows-close-missing.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool Query rows with Err checked but never closed — flagged at the
// Query call: the loop body returns early.
func poolQueryNoClose(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 1") // want `\[pgx-rows-close-missing\]`
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return rows.Err()
}

// BatchResults Query rows never closed — flagged. The deferred
// br.Close() does not close the rows.
func batchQueryNoClose(ctx context.Context, pool *pgxpool.Pool) error {
	br := pool.SendBatch(ctx, &pgx.Batch{})
	defer br.Close()
	rows, err := br.Query() // want `\[pgx-rows-close-missing\]`
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return rows.Err()
}

// Rows from tx.Query never closed — flagged.
func txQueryNoClose(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, "select 2") // want `\[pgx-rows-close-missing\]`
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return rows.Err()
}

// Rows from conn.Query never closed — flagged.
func connQueryNoClose(ctx context.Context, conn *pgx.Conn) error {
	rows, err := conn.Query(ctx, "select 3") // want `\[pgx-rows-close-missing\]`
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return rows.Err()
}

// Rows passed to a plain helper function — flagged: the escape analysis
// covers returns, composite stores and channels, not helper calls
// (documented false positive).
func helperSinkNoClose(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 4") // want `\[pgx-rows-close-missing\]`
	if err != nil {
		return err
	}
	sink(rows)
	return nil
}

func sink(rows pgx.Rows) {}
