// Package a provides positive fixtures for pgx-error-is-check.
package a

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// == instead of errors.Is — flagged.
func eqInsteadOfIs(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if err == pgx.ErrNoRows { // want `\[pgx-error-is-check\]`
		return err
	}
	return err
}

// != instead of !errors.Is — flagged.
func neqInsteadOfIs(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if err != pgx.ErrNoRows { // want `\[pgx-error-is-check\]`
		return err
	}
	return err
}

// Mirrored form: sentinel on the left — flagged.
func mirrored(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if pgx.ErrNoRows == err { // want `\[pgx-error-is-check\]`
		return err
	}
	return err
}

// PgError via type assertion instead of errors.As — flagged.
func typeAssertion(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT 1")
	if pgErr, ok := err.(*pgconn.PgError); ok { // want `\[pgx-error-is-check\]`
		_ = pgErr.Code
		return err
	}
	return err
}

// Comparison with sql.ErrNoRows is the pgx-sql-errnorows domain: NOT
// flagged by this rule (verified in this fixture by its absence).
func sqlErrNoRowsDomain(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
	if err == sql.ErrNoRows {
		return err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}
