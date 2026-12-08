// Package b provides negative fixtures for pgx-exec-in-loop: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Retry loop with time.Sleep between attempts — not flagged.
func retryLoop(ctx context.Context, pool *pgxpool.Pool) error {
	for attempt := 0; attempt < 3; attempt++ {
		_, err := pool.Exec(ctx, "UPDATE t SET x=1")
		if err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return nil
}

// Batch usage in the loop — not flagged.
func batchLoop(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
	for _, id := range ids {
		batch := &pgx.Batch{}
		batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
		br := pool.SendBatch(ctx, batch)
		if err := br.Close(); err != nil {
			return err
		}
	}
	return nil
}

// No loop — not flagged.
func noLoop(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "SELECT 1")
	return err
}

// Loop without pgx calls — not flagged.
func plainLoop(ids []int) int {
	sum := 0
	for _, id := range ids {
		sum += id
	}
	return sum
}

// Range-value receiver: each iteration queries a different pool —
// cross-shard fan-out — not flagged.
func rangeValueReceiver(ctx context.Context, shards []*pgxpool.Pool) error {
	for _, shard := range shards {
		if _, err := shard.Exec(ctx, "UPDATE t SET x=1"); err != nil {
			return err
		}
	}
	return nil
}

// Range-key index receiver: a different pool per shard key — not flagged.
func rangeKeyIndexReceiver(ctx context.Context, shards []*pgxpool.Pool, sharded map[int][]int64) error {
	for k, v := range sharded {
		rows, err := shards[k].Query(ctx, "SELECT * FROM t WHERE id=ANY($1)", v)
		if err != nil {
			return err
		}
		rows.Close()
	}
	return nil
}

// Body alias assigned from the loop counter — a different pool per
// iteration — not flagged.
func aliasFromCounter(ctx context.Context, shards []*pgxpool.Pool, n int) error {
	for i := 0; i < n; i++ {
		shard := shards[i]
		if _, err := shard.Exec(ctx, "UPDATE t SET x=1"); err != nil {
			return err
		}
	}
	return nil
}

// Cross-container index: the range key of one collection indexes another —
// not flagged.
func crossContainerIndex(ctx context.Context, shards []*pgxpool.Pool, cfgIdx map[int]int) error {
	for k := range cfgIdx {
		rows, err := shards[cfgIdx[k]].Query(ctx, "SELECT 1")
		if err != nil {
			return err
		}
		rows.Close()
	}
	return nil
}

// Inner-loop receiver depends on the outer range key — not flagged.
func outerKeyInInnerLoop(ctx context.Context, shards []*pgxpool.Pool, xs, ys []int) error {
	for x := range xs {
		for _, y := range ys {
			rows, err := shards[x].Query(ctx, "SELECT $1, $2", x, y)
			if err != nil {
				return err
			}
			rows.Close()
			_ = y
		}
	}
	return nil
}

// Loop-varying tx receiver: each iteration uses a different transaction —
// cross-shard fan-out over transactions — not flagged.
func txLoopVaryingReceiver(ctx context.Context, txs []pgx.Tx) error {
	for _, tx := range txs {
		if _, err := tx.Exec(ctx, "UPDATE t SET x=1"); err != nil {
			return err
		}
	}
	return nil
}

// The receiver map is assigned inside the loop (pools[k] = ...) — the
// map depends on the loop iteration — not flagged.
func mapAssignedInLoop(ctx context.Context, pools map[string]*pgxpool.Pool, keys []string, ids []int) error {
	for _, k := range keys {
		pools["last"] = pools[k]
		for _, id := range ids {
			if _, err := pools["last"].Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id); err != nil {
				return err
			}
		}
	}
	return nil
}
