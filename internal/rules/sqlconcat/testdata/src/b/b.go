// Package b provides negative fixtures for pgx-sql-concat: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Constant SQL — not flagged.
func constantSQL(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "SELECT 1")
	return err
}

// The format string contains no SQL keyword — not flagged.
func logMessage(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, fmt.Sprintf("log %d", id))
	return err
}

// The dynamic fragment is a sanitized identifier — trusted — not
// flagged.
func sanitizedIdentifier(ctx context.Context, pool *pgxpool.Pool, table string) error {
	_, err := pool.Query(ctx, "SELECT * FROM "+pgx.Identifier{table}.Sanitize())
	return err
}

// A variable assigned from a pgx.Identifier.Sanitize() result in the
// same function is trusted — not flagged (the teleport pgbk pattern:
// table = pgx.Identifier{table}.Sanitize()).
func sanitizedVariable(ctx context.Context, pool *pgxpool.Pool, table string) error {
	table = pgx.Identifier{table}.Sanitize()
	_, err := pool.Query(ctx, fmt.Sprintf("SELECT * FROM %v", table))
	return err
}

// A rename of a trusted variable is trusted — not flagged.
func sanitizedVariableRename(ctx context.Context, pool *pgxpool.Pool, table string) error {
	table = pgx.Identifier{table}.Sanitize()
	t := table
	_, err := pool.Query(ctx, "SELECT * FROM "+t)
	return err
}
