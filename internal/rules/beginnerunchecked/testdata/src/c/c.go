// Package c provides P2 refinement fixtures for pgx-begin-err-unchecked.
package c

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// tx used via a rename before the err check — flagged (P2 rename
// tracking).
func renamedUseBeforeCheck(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-begin-err-unchecked\]`
	tx2 := tx
	_, _ = tx2.Exec(ctx, "SELECT 1")
	if err != nil {
		return err
	}
	return tx2.Commit(ctx)
}

// A bare err mention (logging) is not a check — flagged.
func loggedNotChecked(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-begin-err-unchecked\]`
	println("begin:", err.Error())
	_, _ = tx.Exec(ctx, "SELECT 1")
	return nil
}

// errors.Is on err counts as a check — not flagged.
func errorsIsCheck(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if errors.Is(err, pgx.ErrTxClosed) {
		return err
	}
	return tx.Commit(ctx)
}
