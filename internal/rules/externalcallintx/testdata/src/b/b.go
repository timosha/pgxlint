// Package b provides negative fixtures for pgx-external-call-in-tx: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

// HTTP call BEFORE Begin — not flagged.
func fetchBeforeBegin(ctx context.Context, pool *pgxpool.Pool, url string) error {
	client := &http.Client{}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// HTTP call AFTER Commit — not flagged.
func fetchAfterCommit(ctx context.Context, pool *pgxpool.Pool, url string) error {
	client := &http.Client{}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

// No transaction at all — not flagged.
func fetchWithoutTx(ctx context.Context, url string) error {
	client := &http.Client{}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}
