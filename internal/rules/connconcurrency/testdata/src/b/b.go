// Package b provides negative fixtures for pgx-conn-concurrency: none of
// these functions may be reported.
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// worker consumes the connection in a dedicated goroutine.
func worker(ctx context.Context, conn *pgx.Conn) {
	_, _ = conn.Exec(ctx, "SELECT 1")
}

// Sequential handoff: the parent hands conn to a goroutine and does not
// use it after the go statement.
func sequentialHandoff(ctx context.Context, conn *pgx.Conn) {
	go worker(ctx, conn)
}

// Channel handoff: conn reaches a goroutine through a channel send; a
// send is never the anchor, and the spawned closure does not capture it.
func channelHandoff(ctx context.Context, conn *pgx.Conn) {
	ch := make(chan *pgx.Conn)
	go func() {
		c := <-ch
		_, _ = c.Exec(ctx, "SELECT 1")
	}()
	ch <- conn
}

// Deferred closure: conn is captured only by a defer, which runs on the
// parent goroutine.
func deferredClosure(ctx context.Context, conn *pgx.Conn) {
	defer func() {
		_, _ = conn.Exec(ctx, "SELECT 1")
	}()
	_, _ = conn.Exec(ctx, "SELECT 2")
}

// A defer written before the go statement: its receiver load precedes
// the spawn, so it is not a later parent use.
func deferBeforeGo(ctx context.Context, conn *pgx.Conn) {
	defer conn.Close(ctx)
	go worker(ctx, conn)
}

// A slot declared inside the loop body: every iteration hands a fresh
// connection to its own goroutine.
func slotInsideLoop(ctx context.Context, pool *pgxpool.Pool) {
	for i := 0; i < 3; i++ {
		c, err := pool.Acquire(ctx)
		if err != nil {
			continue
		}
		go func() { _, _ = c.Exec(ctx, "SELECT 1") }()
	}
}

// The same shape without an intervening branch: the allocation, the
// closure and the go statement share one block.
func slotInsideLoopSameBlock(ctx context.Context, pool *pgxpool.Pool) {
	for i := 0; i < 3; i++ {
		c, _ := pool.Acquire(ctx)
		go func() { _, _ = c.Exec(ctx, "SELECT 1") }()
	}
}
