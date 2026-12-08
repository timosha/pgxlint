// Package a provides positive fixtures for pgx-sql-concat.
package a

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sprintf-built SQL with an interpolation — flagged.
func userByName(ctx context.Context, pool *pgxpool.Pool, name string) error {
	_, err := pool.Query(ctx, fmt.Sprintf("SELECT * FROM users WHERE name = '%s'", name)) // want `\[pgx-sql-concat\]`
	return err
}

// Concatenation-built SQL — flagged.
func updateName(ctx context.Context, pool *pgxpool.Pool, name string) error {
	_, err := pool.Exec(ctx, "UPDATE users SET name = '" + name + "'") // want `\[pgx-sql-concat\]`
	return err
}

// Sprintf-built SQL inside a batch Queue — flagged.
func queueDynamic(ctx context.Context, batch *pgx.Batch, table string) {
	batch.Queue(fmt.Sprintf("SELECT * FROM %s", table)) // want `\[pgx-sql-concat\]`
}
