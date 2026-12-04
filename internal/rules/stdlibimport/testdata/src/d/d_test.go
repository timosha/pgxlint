package d

import (
	"database/sql"
	"testing"
)

// With skip-tests disabled, the test-file call site is reported.
func TestOpenPgx(t *testing.T) {
	_, _ = sql.Open("pgx", "") // want `\[pgx-stdlib-import\]`
}
