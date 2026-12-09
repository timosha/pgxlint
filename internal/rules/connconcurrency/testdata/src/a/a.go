// Package a provides positive fixtures for pgx-conn-concurrency.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

// useConn is the helper the spawned goroutines call.
func useConn(ctx context.Context, conn *pgx.Conn, item string) {
	_, _ = conn.Exec(ctx, item)
}

// A closure captures conn and the parent uses it again after the go
// statement.
func capturedByGoroutine(ctx context.Context, conn *pgx.Conn) {
	go func() { _, _ = conn.Exec(ctx, "SELECT 1") }() // want `\[pgx-conn-concurrency\] Info: Conn captured by a goroutine`
	_, _ = conn.Exec(ctx, "SELECT 2")
}

// The receiver of the method call escapes via the go statement while the
// parent keeps using conn.
func methodCallAsGoroutine(ctx context.Context, conn *pgx.Conn) {
	go conn.Ping(ctx) // want `\[pgx-conn-concurrency\] Info: Method call started as a goroutine`
	_, _ = conn.Exec(ctx, "SELECT 1")
}

// An interface pgx.Tx receiver reaches the goroutine through the invoke
// path while the parent is still mid-transaction.
func txInvokeAsGoroutine(ctx context.Context, pool *pgxpool.Pool) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return
	}
	go tx.Exec(ctx, "SELECT 1") // want `\[pgx-conn-concurrency\] Info: Method call started as a goroutine`
	_ = tx.Rollback(ctx)
}

// Two go statements receive the same value: the second spawn is a later
// use of the same slot, so the first go is reported.
func twoGoroutinesShareValue(ctx context.Context, conn *pgx.Conn) {
	go func() { _, _ = conn.Exec(ctx, "SELECT 1") }() // want `\[pgx-conn-concurrency\] Info: Conn captured by a goroutine`
	go func() { _, _ = conn.Exec(ctx, "SELECT 2") }()
}

// The go statement sits in a loop body while conn is declared outside:
// the spawn re-executes on the back edge with the same value.
func loopSpawn(ctx context.Context, conn *pgx.Conn, items []string) {
	for _, item := range items {
		go useConn(ctx, conn, item) // want `\[pgx-conn-concurrency\] Info: Conn captured by a goroutine`
	}
}

// An errgroup Go call runs the closure body asynchronously: the
// captured connection escapes even though no go statement exists.
func errgroupEscape(ctx context.Context, conn *pgx.Conn) {
	g := &errgroup.Group{}
	g.Go(func() error { _, _ = conn.Exec(ctx, "SELECT 1"); return nil }) // want `\[pgx-conn-concurrency\] Info: Conn captured by a goroutine`
	_ = conn.Ping(ctx)
}

// Sending the connection on a channel is an escape point: the parent
// keeps using it after the send.
func channelSendEscape(ctx context.Context, conn *pgx.Conn) {
	ch := make(chan *pgx.Conn)
	go func() {
		c := <-ch
		_, _ = c.Exec(ctx, "SELECT 1")
	}()
	ch <- conn // want `\[pgx-conn-concurrency\] Info: Conn sent to another goroutine`
	_ = conn.Ping(ctx)
}

// A ready signal sent before the goroutine's uses of the connection
// does not suppress: the goroutine keeps using conn after the signal.
func readySignalNotSuppressed(ctx context.Context, conn *pgx.Conn) {
	done := make(chan struct{})
	go func() { done <- struct{}{}; _, _ = conn.Exec(ctx, "SELECT 1") }() // want `\[pgx-conn-concurrency\] Info: Conn captured by a goroutine`
	<-done
	_, _ = conn.Exec(ctx, "SELECT 2")
}
