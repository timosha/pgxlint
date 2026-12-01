// Package a provides positive fixtures for pgx-conn-in-service.
package a

import (
	"github.com/jackc/pgx/v5"
)

// Service with a *pgx.Conn field — flagged.
type Service struct {
	conn *pgx.Conn // want `\[pgx-conn-in-service\]`
}

// Function parameter — flagged.
func useConn(conn *pgx.Conn) error { // want `\[pgx-conn-in-service\]`
	return conn.Ping(nil)
}

// Function result — flagged.
func getConn() (*pgx.Conn, error) { // want `\[pgx-conn-in-service\]`
	return nil, nil
}
