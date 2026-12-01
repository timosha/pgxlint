// Package b provides negative fixtures for pgx-batch-close: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Close via defer — not flagged.
func closeViaDefer(ctx context.Context, pool *pgxpool.Pool) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	br := pool.SendBatch(ctx, batch)
	defer br.Close()
	err := br.QueryRow().Scan(nil)
	return err
}

// Close via a deferred closure — not flagged.
func closeViaDeferClosure(ctx context.Context, pool *pgxpool.Pool) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	br := pool.SendBatch(ctx, batch)
	defer func() { _ = br.Close() }()
	err := br.QueryRow().Scan(nil)
	return err
}

// Straight-line Close — not flagged.
func straightLineClose(ctx context.Context, pool *pgxpool.Pool) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	br := pool.SendBatch(ctx, batch)
	err := br.QueryRow().Scan(nil)
	if err != nil {
		_ = br.Close()
		return err
	}
	return br.Close()
}

// Ownership transfer to a same-package helper that closes — not
// flagged.
func ownershipTransfer(ctx context.Context, pool *pgxpool.Pool) error {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	br := pool.SendBatch(ctx, batch)
	return drainResults(ctx, br)
}

// drainResults closes br before returning (same package).
func drainResults(ctx context.Context, br pgx.BatchResults) error {
	err := br.QueryRow().Scan(nil)
	closeErr := br.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// Ownership escapes via return — not flagged (the caller closes).
func returnedToCaller(ctx context.Context, pool *pgxpool.Pool) (pgx.BatchResults, error) {
	batch := &pgx.Batch{}
	batch.Queue("SELECT 1")
	br := pool.SendBatch(ctx, batch)
	return br, nil
}
