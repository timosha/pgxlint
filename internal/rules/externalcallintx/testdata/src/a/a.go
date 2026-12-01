// Package a provides positive fixtures for pgx-external-call-in-tx.
package a

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

// HTTP call inside the tx interval — flagged.
func fetchInTx(ctx context.Context, pool *pgxpool.Pool, url string) error {
	client := &http.Client{}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	resp, err := client.Get(url) // want `\[pgx-external-call-in-tx\]`
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
