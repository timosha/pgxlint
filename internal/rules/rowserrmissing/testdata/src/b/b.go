// Package b provides negative fixtures for pgx-rows-err-missing: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Err checked directly after the loop — not flagged.
func errAfterLoop(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 1")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return rows.Err()
}

// Err checked inside an if after the loop — not flagged.
func errIfAfterLoop(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 2")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate: %w", err)
	}
	return nil
}

// CollectRows consumes the rows and checks the iteration error — not
// flagged.
func collectRows(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, "select 3")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, pgx.RowTo[int])
}

// ForEachRow consumes the rows — not flagged.
func forEachRow(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 4")
	if err != nil {
		return err
	}
	defer rows.Close()
	var dest int
	_, err = pgx.ForEachRow(rows, []any{&dest}, func() error { return nil })
	return err
}

// CollectOneRow consumes the rows — not flagged.
func collectOneRow(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, "select 5")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	return pgx.CollectOneRow(rows, pgx.RowTo[int])
}

// CollectExactlyOneRow consumes the rows — not flagged.
func collectExactlyOneRow(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, "select 6")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[int])
}

// A same-named rows variable in a sibling scope does not mask the
// checked one; both loops are checked — not flagged.
func siblingScopes(ctx context.Context, pool *pgxpool.Pool) error {
	if err := func() error {
		rows, err := pool.Query(ctx, "select 7")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v int
			if serr := rows.Scan(&v); serr != nil {
				return serr
			}
		}
		return rows.Err()
	}(); err != nil {
		return err
	}
	rows, err := pool.Query(ctx, "select 8")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return serr
		}
	}
	return rows.Err()
}

// AppendRows consumes the rows and checks the iteration error: the
// manual loop needs no rows.Err() — not flagged.
func appendRowsNoErr(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, "select 9")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			return nil, serr
		}
	}
	out, err = pgx.AppendRows(out, rows, pgx.RowTo[int])
	return out, err
}
