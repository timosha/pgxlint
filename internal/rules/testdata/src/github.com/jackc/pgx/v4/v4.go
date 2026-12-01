// Package pgx is a test stub of github.com/jackc/pgx/v4.
package pgx

import "context"

type Tx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// ErrNoRows mirrors the pgx v4 sentinel.
var ErrNoRows = errorString("no rows in result set")

type errorString string

func (e errorString) Error() string { return string(e) }
