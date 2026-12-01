// Package b provides negative fixtures for pgx-v4-import: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	pgxv5 "github.com/jackc/pgx/v5"
)

func onlyV5(ctx context.Context) error {
	_ = pgxv5.ErrNoRows
	return nil
}
