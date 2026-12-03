package rulesutil

import "strings"

// StripSQL removes dollar-quoted sections, string literals, quoted
// identifiers, and comments from the SQL so placeholders inside them are
// not analyzed. Unterminated sections are treated as quoted to the end of
// the input.
func StripSQL(sql string) string {
	var out []byte
	i := 0
	for i < len(sql) {
		rest := sql[i:]
		switch {
		case strings.HasPrefix(rest, "$$"):
			// Dollar-quoted section: skip until the closing $$.
			end := strings.Index(sql[i+2:], "$$")
			if end < 0 {
				return string(out) // unterminated: treat the rest as quoted
			}
			i += 2 + end + 2
		case strings.HasPrefix(rest, "'"):
			// Single-quoted string literal: skip until the closing '
			// (honoring '' escaping).
			j := i + 1
			closed := false
			for j < len(sql) {
				if sql[j] == '\'' {
					if j+1 < len(sql) && sql[j+1] == '\'' {
						j += 2 // escaped quote
						continue
					}
					closed = true
					break
				}
				j++
			}
			if !closed {
				return string(out) // unterminated: treat the rest as literal
			}
			i = j + 1
		case strings.HasPrefix(rest, `"`):
			// Double-quoted identifier: skip until the closing "
			// (honoring "" escaping).
			j := i + 1
			closed := false
			for j < len(sql) {
				if sql[j] == '"' {
					if j+1 < len(sql) && sql[j+1] == '"' {
						j += 2 // escaped quote
						continue
					}
					closed = true
					break
				}
				j++
			}
			if !closed {
				return string(out) // unterminated: treat the rest as quoted
			}
			i = j + 1
		case strings.HasPrefix(rest, "--"):
			// Line comment: skip until newline.
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				return string(out)
			}
			i += end + 1
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return string(out)
			}
			i += 2 + end + 2
		default:
			out = append(out, sql[i])
			i++
		}
	}
	return string(out)
}
