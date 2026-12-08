// Package b provides negative fixtures for pgx-release-with-open-tx: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Commit before the release — not flagged.
func commitBeforeRelease(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE t SET x=1"); err != nil {
		tx.Rollback(ctx)
		conn.Release()
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	conn.Release()
	return nil
}

// Release deferred before the Rollback defer — Rollback runs first on
// unwind (LIFO) — not flagged.
func safeDeferOrder(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "UPDATE t SET x=1")
	return err
}

// Hijack transfers the ownership — the caller owns the connection —
// not flagged.
func hijacked(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	pgConn := conn.Hijack()
	_ = pgConn
	conn.Release()
	_ = tx
	return nil
}

// The transaction was begun from a different connection — not flagged.
func txFromOtherConn(ctx context.Context, pool *pgxpool.Pool, standalone *pgx.Conn) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := standalone.Begin(ctx)
	if err != nil {
		return err
	}
	conn.Release()
	_ = tx
	return nil
}

// No transaction begun from the connection — not flagged.
func noTx(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	_, err = conn.Exec(ctx, "SELECT 1")
	return err
}

// Release inside the begin error guard — the begin failed, no
// transaction is open (the pgx Pool.BeginTx pattern) — not flagged.
func beginErrGuard(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		conn.Release()
		return err
	}
	_ = tx
	return nil
}

// A compound error guard (an err != nil subexpression in the
// condition) with a terminating body — the begin failed — not flagged
// (path-insensitive approximation).
func compoundErrGuard(ctx context.Context, pool *pgxpool.Pool, strict bool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{})
	if err != nil && strict {
		conn.Release()
		return err
	}
	_ = tx
	return nil
}

// A direct Commit after a deferred Release still runs before the defer
// fires — not flagged.
func deferReleaseThenDirectCommit(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_ = tx
	return nil
}
