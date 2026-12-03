// Package b (dot.go) exercises a dot-imported collector call: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	. "github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A dot-imported CollectRows consumes the rows and checks the iteration
// error: the manual loop needs no rows.Err() — not flagged.
func dotCollectRows(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, "select 10")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return nil, serr
		}
	}
	out, err := CollectRows(rows, RowTo[int])
	return out, err
}
