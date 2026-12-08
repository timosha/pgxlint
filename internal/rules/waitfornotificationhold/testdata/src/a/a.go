// Package a provides positive fixtures for pgx-waitfornotification-hold.
package a

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// WaitForNotification on a pooled connection — flagged.
func subscribe(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	_, err = conn.WaitForNotification(ctx) // want `\[pgx-waitfornotification-hold\]`
	return err
}
