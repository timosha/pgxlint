// Package d provides P1-only fixtures for pgx-queryrow-scan-err: under
// the P1 heuristic the wrapping overwrite is flagged; the P2 wrapper
// suppression suppresses it (package c).
package d

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Wrapper: the overwrite wraps the original err — flagged by the P1
// heuristic.
func wrapsAndReturns(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name) // want `\[pgx-queryrow-scan-err\]`
	if name == "" {
		err = fmt.Errorf("user not found: %w", err)
	}
	return err
}
