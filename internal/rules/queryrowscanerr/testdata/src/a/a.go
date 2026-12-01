// Package a provides positive fixtures for pgx-queryrow-scan-err.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// err overwritten before the first check — flagged.
func overwritten(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name) // want `\[pgx-queryrow-scan-err\]`
	err = pool.Ping(ctx)
	if err != nil {
		return err
	}
	_ = name
	return nil
}

// err immediately shadowed by another Scan — flagged.
func twoScans(ctx context.Context, pool *pgxpool.Pool) error {
	var a, b string
	err := pool.QueryRow(ctx, "SELECT a FROM t1").Scan(&a) // want `\[pgx-queryrow-scan-err\]`
	err = pool.QueryRow(ctx, "SELECT b FROM t2").Scan(&b)
	if err != nil {
		return err
	}
	_ = a
	_ = b
	return nil
}
