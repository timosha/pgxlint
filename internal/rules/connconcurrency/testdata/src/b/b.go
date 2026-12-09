// Package b provides negative fixtures for pgx-conn-concurrency: none of
// these functions may be reported.
package b

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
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

// WaitGroup-synchronized usage: wg.Wait() is tied to a Done() on the
// same WaitGroup in the goroutine body, so the parent-side use after
// the wait is ordered and must not be reported.
func wgSynchronized(ctx context.Context, conn *pgx.Conn) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = conn.Exec(ctx, "SELECT 1")
	}()
	wg.Wait()
	_, _ = conn.Exec(ctx, "SELECT 2")
}

// Errgroup-synchronized usage: g.Wait() waits for the body started by
// g.Go on the same group.
func errgroupSynchronized(ctx context.Context, conn *pgx.Conn) {
	g := &errgroup.Group{}
	g.Go(func() error { _, _ = conn.Exec(ctx, "SELECT 1"); return nil })
	if err := g.Wait(); err != nil {
		return
	}
	_ = conn.Ping(ctx)
}

// Done-channel-synchronized usage: the receive is unconditional, the
// channel is closed by the goroutine after its last use of the
// connection, and the parent use follows the receive.
func doneChannelSynchronized(ctx context.Context, conn *pgx.Conn) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = conn.Exec(ctx, "SELECT 1")
	}()
	<-done
	_, _ = conn.Exec(ctx, "SELECT 2")
}
