package c

import (
	"database/sql"
	"testing"
)

// sql.Open("pgx") inside a _test.go file is skipped under the default
// skip-tests configuration: no diagnostic is expected here, so this file
// carries no want directive.
func TestOpenPgx(t *testing.T) {
	_, _ = sql.Open("pgx", "")
}
