// Package a provides positive fixtures for pgx-v4-import.
package a

import (
	"context"

	pgxv4 "github.com/jackc/pgx/v4"
	pgxv5 "github.com/jackc/pgx/v5" // want `\[pgx-v4-import\]`
)

func mixed(ctx context.Context) error {
	_ = pgxv4.ErrNoRows
	_ = pgxv5.ErrNoRows
	return nil
}
