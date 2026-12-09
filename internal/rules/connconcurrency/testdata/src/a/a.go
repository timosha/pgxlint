// Package a provides positive fixtures for pgx-conn-concurrency.
package a

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
