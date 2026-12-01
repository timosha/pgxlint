// Package b provides negative fixtures for pgx-begin-err-unchecked: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// err checked before the first tx method call — not flagged.
func checkedFirst(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// err returned before any tx use — not flagged.
func returnedFirst(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	_ = tx
	return nil
}
