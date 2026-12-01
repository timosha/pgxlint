// Package b provides negative fixtures for pgx-acquire-release: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Release via defer — not flagged.
func releaseViaDefer(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	_, err = conn.Exec(ctx, "SELECT 1")
	return err
}

// Release via a deferred closure — not flagged.
func releaseViaDeferClosure(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer func() { conn.Release() }()
	_, err = conn.Exec(ctx, "SELECT 1")
	return err
}

// Straight-line Release — not flagged.
func straightLineRelease(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	_, err = conn.Exec(ctx, "SELECT 1")
	conn.Release()
	return err
}

// Ownership transfer to a same-package helper that releases — not
// flagged.
func ownershipTransfer(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	return useAndRelease(ctx, conn)
}

// useAndRelease releases conn before returning (same package).
func useAndRelease(ctx context.Context, conn *pgxpool.Conn) error {
	_, err := conn.Exec(ctx, "SELECT 1")
	conn.Release()
	return err
}

// Ownership escapes via return — not flagged (the caller releases).
func returnedToCaller(ctx context.Context, pool *pgxpool.Pool) (*pgxpool.Conn, error) {
	conn, err := pool.Acquire(ctx)
	return conn, err
}
