package rulesutil

import "testing"

func TestStripSQL(t *testing.T) {
	cases := []struct {
		sql  string
		want string
	}{
		{"SELECT $1", "SELECT $1"},                             // bare placeholder kept
		{"select @name, $2", "select @name, $2"},               // bare @name kept
		{"SELECT $$ $1 $$", "SELECT "},                         // dollar-quoted section removed
		{"SELECT $$unclosed $1", "SELECT "},                    // unterminated dollar-quoting
		{"SELECT 1 -- comment with $1\n, $2", "SELECT 1 , $2"}, // line comment removed
		{"SELECT /* $1 $2 */ $3", "SELECT  $3"},                // block comment removed
		{"SELECT 'a$1b', $2", "SELECT , $2"},                   // string literal removed
		{"SELECT 'it''s $1', $2", "SELECT , $2"},               // '' escaping honored
		{"SELECT 'user@example.com', $1", "SELECT , $1"},       // @name removed inside a literal
		{"SELECT 1 -- @x\n, @a", "SELECT 1 , @a"},              // @name removed inside a line comment
		{"SELECT /* @x */ @a", "SELECT  @a"},                   // @name removed inside a block comment
		{"SELECT $$ @x $$, @a", "SELECT , @a"},                 // @name removed inside dollar-quoting
		{`SELECT "quoted"`, `SELECT `},                         // quoted identifier removed
		{`SELECT "@weird", $1`, `SELECT , $1`},                 // @name inside a quoted identifier is removed
		{`select "a""@b", $1`, `select , $1`},                  // "" escaped quote stays inside the identifier
		{`select """a@b""", $1`, `select , $1`},                // escaped quotes at the identifier edges
		{`select "abc`, `select `},                             // unterminated double-quoting
		{`SELECT "col$1", $2`, `SELECT , $2`},                  // $n inside a quoted identifier is removed
	}
	for _, c := range cases {
		if got := StripSQL(c.sql); got != c.want {
			t.Errorf("StripSQL(%q) = %q, want %q", c.sql, got, c.want)
		}
	}
}
