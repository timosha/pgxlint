// Package a provides positive fixtures for pgx-begin-func-hint.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Linear Begin; Commit with only an err check — flagged. (It also fires
// pgx-missing-rollback by design — the rules are independent.)
func linear(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx) // want `\[pgx-begin-func-hint\]`
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
