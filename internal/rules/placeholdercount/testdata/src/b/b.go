// Package b provides negative fixtures for pgx-placeholder-count: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Counts match — not flagged.
func match(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "SELECT $1, $2", 1, 2)
	return err
}

// Repeated placeholder maps to one argument — not flagged.
func repeated(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT $1 + $1", 1)
	return err
}

// Non-analyzable SQL (fmt.Sprintf) — silent skip.
func dynamic(ctx context.Context, pool *pgxpool.Pool, table string) error {
	_, err := pool.Exec(ctx, fmt.Sprintf("SELECT * FROM %s WHERE id=$1", table), 1)
	return err
}

// Named placeholders (pgx.NamedArgs) — silent skip at P1.
func named(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "SELECT * FROM users WHERE id=@id", pgx.NamedArgs{"id": 1})
	return err
}

// Dollar-quoted body containing $1 — not counted, counts match.
func dollarQuoted(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT $$ body $1 $$, $1", 1)
	return err
}

// Comment containing $1 — not counted.
func comment(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT 1 -- uses $1 and $2\n")
	return err
}
