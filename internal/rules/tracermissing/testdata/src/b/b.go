// Package b provides negative fixtures for pgx-tracer-missing: no
// diagnostics are expected in this file (no expectation directives).
package b

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Tracer set — not flagged.
func newPoolWithTracer(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.Tracer = &stubTracer{}
	return pgxpool.NewWithConfig(ctx, cfg)
}

type stubTracer struct{}

func (t *stubTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (t *stubTracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {}

var _ = time.Second
