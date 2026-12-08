// Package b provides negative fixtures for pgx-rows-close-missing: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Rows closed via defer — not flagged.
func deferredClose(ctx context.Context, pool *pgxpool.Pool) error {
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

// Rows closed explicitly after the loop — not flagged.
func explicitClose(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 2")
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if serr := rows.Scan(&v); serr != nil {
			rows.Close()
			return serr
		}
	}
	rows.Close()
	return rows.Err()
}

// CollectRows consumes the rows — not flagged.
func collectRows(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, "select 3")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int])
}

// ForEachRow consumes the rows — not flagged.
func forEachRow(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 4")
	if err != nil {
		return err
	}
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
	return pgx.CollectOneRow(rows, pgx.RowTo[int])
}

// CollectExactlyOneRow consumes the rows — not flagged.
func collectExactlyOneRow(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	rows, err := pool.Query(ctx, "select 6")
	if err != nil {
		return 0, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowTo[int])
}

// A var declaration bound from a call and closed — not flagged
// (exercises the ValueSpec binding path).
func varSpecClose(ctx context.Context, pool *pgxpool.Pool) error {
	var rows, err = pool.Query(ctx, "select 7")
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

// A closed same-named rows variable in a sibling scope does not alias
// the other one; both are closed — not flagged.
func siblingScopes(ctx context.Context, pool *pgxpool.Pool) error {
	if err := func() error {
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
	}(); err != nil {
		return err
	}
	rows, err := pool.Query(ctx, "select 9")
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

// Returned rows transfer the close duty to the caller — not flagged.
func returnRows(ctx context.Context, pool *pgxpool.Pool) (pgx.Rows, error) {
	rows, err := pool.Query(ctx, "select 10")
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// rowsWrapper hands a Rows value back to the caller inside a struct.
type rowsWrapper struct {
	rows pgx.Rows
}

// Rows stored into a composite value transfer the close duty — not
// flagged.
func wrapInStruct(ctx context.Context, pool *pgxpool.Pool) (*rowsWrapper, error) {
	rows, err := pool.Query(ctx, "select 11")
	if err != nil {
		return nil, err
	}
	return &rowsWrapper{rows: rows}, nil
}

// wrapRows returns the rows unchanged (a stand-in for a wrapping type).
func wrapRows(rows pgx.Rows) pgx.Rows { return rows }

// Rows returned through a wrapping call transfer the close duty — not
// flagged.
func returnWrappedRows(ctx context.Context, pool *pgxpool.Pool) (pgx.Rows, error) {
	rows, err := pool.Query(ctx, "select 12")
	if err != nil {
		return nil, err
	}
	return wrapRows(rows), nil
}

// AppendRows consumes the rows — not flagged.
func appendRows(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, "select 13")
	if err != nil {
		return nil, err
	}
	var out []int
	out, err = pgx.AppendRows(out, rows, pgx.RowTo[int])
	return out, err
}

// rowsStore holds a Rows value in a struct field.
type rowsStore struct {
	store pgx.Rows
}

// Rows stored into a field transfer the close duty — not flagged.
func fieldStore(ctx context.Context, pool *pgxpool.Pool, s *rowsStore) error {
	rows, err := pool.Query(ctx, "select 14")
	if err != nil {
		return err
	}
	s.store = rows
	return nil
}

// Rows sent over a channel transfer the close duty — not flagged.
func sendRows(ctx context.Context, pool *pgxpool.Pool, ch chan<- pgx.Rows) error {
	rows, err := pool.Query(ctx, "select 15")
	if err != nil {
		return err
	}
	ch <- rows
	return nil
}

// Rows passed to a helper that closes them — the close duty transfers
// with the argument — not flagged at the call site.
func passToClosingHelper(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, "select 16")
	if err != nil {
		return err
	}
	drain(rows)
	return nil
}

// drain receives the rows and closes them: the parameter is the owner.
func drain(rows pgx.Rows) {
	defer rows.Close()
	for rows.Next() {
	}
}

// A pgx.Rows parameter consumed by a pgx collector — not flagged.
func paramCollect(rows pgx.Rows) ([]int, error) {
	return pgx.CollectRows(rows, pgx.RowTo[int])
}

// A pgx.Rows parameter returned to the caller re-escapes — not flagged.
func paramReEscape(rows pgx.Rows) pgx.Rows {
	return rows
}
