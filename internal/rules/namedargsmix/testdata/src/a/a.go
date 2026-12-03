// Package a provides positive fixtures for pgx-namedargs-mix.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Positional and named placeholders in one query — flagged.
func poolQuery(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select * from t where a = $1 and b = @b", pgx.NamedArgs{"b": 2}, 1) // want `\[pgx-namedargs-mix\]`
	return err
}

// The same mix through tx.Exec — flagged.
func txExec(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "insert into t (a, b) values (@a, $2)") // want `\[pgx-namedargs-mix\]`
	return err
}

// The same mix through conn.QueryRow — flagged.
func connQueryRow(ctx context.Context, conn *pgx.Conn) error {
	row := conn.QueryRow(ctx, "select @x, $1 from t") // want `\[pgx-namedargs-mix\]`
	return row.Scan()
}

// The same mix through a pooled connection — flagged.
func poolConnQuery(ctx context.Context, conn *pgxpool.Conn) error {
	_, err := conn.Query(ctx, "select @a, $1 from t") // want `\[pgx-namedargs-mix\]`
	return err
}

// Named-then-positional order reversed — flagged.
func reversed(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "select * from t where a = @a and b = $1", 1) // want `\[pgx-namedargs-mix\]`
	return err
}

// A mix across a concatenation of literals — flagged.
func concat(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Query(ctx, "select @a "+"where b = $1", 1) // want `\[pgx-namedargs-mix\]`
	return err
}
