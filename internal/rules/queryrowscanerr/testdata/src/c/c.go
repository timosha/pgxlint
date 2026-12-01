// Package c provides P2 wrapper-suppression fixtures for
// pgx-queryrow-scan-err.
package c

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Wrapper: the overwrite wraps the original err and the value reaches a
// return — suppressed at P2 (no diagnostic expected here).
func wrapsAndReturns(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name)
	if name == "" {
		err = fmt.Errorf("user not found: %w", err)
	}
	return err
}

// Genuine loss: the overwrite does not wrap the old err — flagged even
// at P2.
func losesError(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name) // want `\[pgx-queryrow-scan-err\]`
	err = pool.Ping(ctx)
	return err
}

// A bare err mention (logging) is not a check — the overwrite still
// loses the query error (P2 exact dataflow).
func loggedNotChecked(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name) // want `\[pgx-queryrow-scan-err\]`
	println("scan:", err.Error())
	err = pool.Ping(ctx)
	return err
}
