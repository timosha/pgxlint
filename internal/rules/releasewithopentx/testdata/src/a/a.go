// Package a provides positive fixtures for pgx-release-with-open-tx.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Release before any Commit/Rollback — flagged.
func releaseBeforeCommit(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE t SET x=1"); err != nil {
		return err
	}
	conn.Release() // want `\[pgx-release-with-open-tx\]`
	return nil
}

// Release deferred after the Rollback defer — on unwind Release runs
// first (LIFO) and the pool destroys the connection — flagged.
func unsafeDeferOrder(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	defer conn.Release() // want `\[pgx-release-with-open-tx\]`
	return nil
}

// Release before the commit — the later Commit does not close the
// transaction at the release moment — flagged.
func releaseThenCommit(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	conn.Release() // want `\[pgx-release-with-open-tx\]`
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

// The transaction was begun from a rename of the connection — flagged.
func txFromRename(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	c2 := conn
	tx, err := c2.Begin(ctx)
	if err != nil {
		return err
	}
	conn.Release() // want `\[pgx-release-with-open-tx\]`
	_ = tx
	return nil
}

// A shadowed variable with a Commit method does not close the real
// transaction — flagged.
func shadowedCommit(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	{
		tx := &fakeTx{}
		_ = tx.Commit(ctx)
	}
	conn.Release() // want `\[pgx-release-with-open-tx\]`
	_ = tx
	return nil
}

type fakeTx struct{}

func (f *fakeTx) Commit(ctx context.Context) error { return nil }

// A guard right after Begin whose condition has no NEQ-nil
// subexpression does not shield the release — flagged.
func nonNilGuard(ctx context.Context, pool *pgxpool.Pool, retries int) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if retries != 5 {
		conn.Release() // want `\[pgx-release-with-open-tx\]`
		return nil
	}
	_ = tx
	return nil
}
