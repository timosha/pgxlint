// Package cmdapp is a main-package fixture inside the cmd/... allowlist:
// no diagnostics are expected here (no expectation directives).
package main

import (
	"github.com/jackc/pgx/v5"
)

func run(conn *pgx.Conn) error {
	return conn.Ping(nil)
}
