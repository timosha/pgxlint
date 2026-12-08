// Package a provides positive fixtures for pgx-exec-in-loop.
package a

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exec inside a range loop — flagged.
func execInRange(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
	for _, id := range ids {
		_, err := pool.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id) // want `\[pgx-exec-in-loop\]`
		if err != nil {
			return err
		}
	}
	return nil
}

// Query inside a classic for loop — flagged.
func queryInFor(ctx context.Context, pool *pgxpool.Pool, n int) error {
	for i := 0; i < n; i++ {
		_, err := pool.Query(ctx, "SELECT 1") // want `\[pgx-exec-in-loop\]`
		if err != nil {
			return err
		}
	}
	return nil
}

// Loop-invariant body alias — the index is declared before the loop, so
// the same shard is used on every iteration — flagged.
func invariantAliasFlagged(ctx context.Context, shards []*pgxpool.Pool, shardID int, ids []int) error {
	for _, id := range ids {
		shard := shards[shardID]
		_, err := shard.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id) // want `\[pgx-exec-in-loop\]`
		if err != nil {
			return err
		}
	}
	return nil
}

// The counter is initialized from a pre-loop variable and the receiver
// does not use the counter — the same shard every iteration — flagged.
func counterUnusedInReceiver(ctx context.Context, shards []*pgxpool.Pool, shardID, maxShard int) error {
	for i := shardID; i <= maxShard; i++ {
		_, err := shards[shardID].Query(ctx, "SELECT 1") // want `\[pgx-exec-in-loop\]`
		if err != nil {
			return err
		}
		_ = i
	}
	return nil
}

// Nested loops with an invariant receiver — reported exactly once.
func nestedLoopsInvariant(ctx context.Context, pool *pgxpool.Pool, xs, ys []int) error {
	for _, x := range xs {
		for _, y := range ys {
			_, err := pool.Exec(ctx, "UPDATE t SET x=$1, y=$2", x, y) // want `\[pgx-exec-in-loop\]`
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// Tx.QueryRow inside a range loop — flagged.
func txQueryRows(ctx context.Context, tx pgx.Tx, ids []int) error {
	for _, id := range ids {
		var x int
		if err := tx.QueryRow(ctx, "SELECT x FROM t WHERE id=$1", id).Scan(&x); err != nil { // want `\[pgx-exec-in-loop\]`
			return err
		}
	}
	return nil
}

// Tx.Exec inside a classic for loop — flagged.
func txExecInFor(ctx context.Context, tx pgx.Tx, n int) error {
	for i := 0; i < n; i++ {
		_, err := tx.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", i) // want `\[pgx-exec-in-loop\]`
		if err != nil {
			return err
		}
	}
	return nil
}

// Nested loop: the outer body uses a batch, the inner one does not —
// the exemption is per loop body ("in the same block"), so the inner
// Exec is flagged.
func nestedBatchOuterOnly(ctx context.Context, pool *pgxpool.Pool, groups [][]int) error {
	for _, group := range groups {
		batch := &pgx.Batch{}
		for _, id := range group {
			batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
		}
		if err := pool.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		for _, id := range group {
			_, err := pool.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id) // want `\[pgx-exec-in-loop\]`
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// Nested loop: the outer body sleeps (a retry loop), the inner one
// does not — the inner Exec is flagged.
func nestedRetryOuterOnly(ctx context.Context, pool *pgxpool.Pool, groups [][]int) error {
	for _, group := range groups {
		for _, id := range group {
			_, err := pool.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id) // want `\[pgx-exec-in-loop\]`
			if err != nil {
				return err
			}
		}
		time.Sleep(time.Second)
	}
	return nil
}
