// Package b provides negative fixtures for pgx-namedargs-mix: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only positional placeholders — not flagged.
func positional(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select * from t where a = $1 and b = $2", 1, 2)
	return err
}

// Only named placeholders with pgx.NamedArgs — not flagged.
func named(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select * from t where a = @a and b = @b", pgx.NamedArgs{"a": 1, "b": 2})
	return err
}

// At-sign inside a single-quoted string literal — not flagged.
func emailLiteral(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select * from t where email = 'user@example.com' and id = $1", 1)
	return err
}

// At-sign inside a double-quoted identifier, alongside a positional
// placeholder — not flagged.
func quotedIdent(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select \"@weird\", $1 from t", 1)
	return err
}

// At-sign inside a line comment — not flagged.
func lineComment(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select * from t -- @weird\nwhere id = $1", 1)
	return err
}

// At-sign inside a block comment — not flagged.
func blockComment(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select /* @weird */ * from t where id = $1", 1)
	return err
}

// At-sign inside a dollar-quoted section — not flagged.
func dollarQuoted(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select $$ @x $$, $1", 1)
	return err
}

// Non-constant SQL (a variable) — silent skip.
func dynamicSQL(ctx context.Context, pool *pgxpool.Pool) error {
	query := "select @a, $1 from t"
	_, err := pool.Query(ctx, query)
	return err
}

// Non-constant SQL (fmt.Sprintf) — silent skip.
func sprintfSQL(ctx context.Context, pool *pgxpool.Pool, email string) error {
	_, err := pool.Query(ctx, fmt.Sprintf("select @a, $1 from t where email = %s", email), 1)
	return err
}

// No placeholders at all — not flagged.
func noPlaceholders(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "select * from t")
	return err
}
