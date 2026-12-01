// Package b provides negative fixtures for pgx-queryrow-scan-err: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// err checked immediately — not flagged.
func checked(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name)
	if err != nil {
		return err
	}
	return nil
}

// err checked via errors.Is — not flagged.
func checkedWithIs(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_ = name
	return nil
}

// err returned directly — not flagged.
func returned(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name)
	return err
}

// Overwrite AFTER the first check — not flagged.
func overwrittenAfterCheck(ctx context.Context, pool *pgxpool.Pool) error {
	var a, b string
	err := pool.QueryRow(ctx, "SELECT a FROM t1").Scan(&a)
	if err != nil {
		return err
	}
	err = pool.QueryRow(ctx, "SELECT b FROM t2").Scan(&b)
	if err != nil {
		return err
	}
	return nil
}
