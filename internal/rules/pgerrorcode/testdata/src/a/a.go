// Package a provides positive fixtures for pgx-pgerror-code. This file
// must not contain any retry loops (a same-package retry suppresses).
package a

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Deadlock handled without a retry — flagged.
func deadlockWithoutRetry(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "UPDATE t SET x=1")
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "40P01" { // want `\[pgx-pgerror-code\]`
		return err
	}
	return err
}

// Serialization failure handled without a retry — flagged.
func serializationWithoutRetry(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "UPDATE t SET x=1")
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) { // want `\[pgx-pgerror-code\]`
		if pgErr.Code == "40001" {
			return err
		}
	}
	return err
}
