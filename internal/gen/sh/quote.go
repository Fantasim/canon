package shgen

import "strings"

// quote is SH-19's quoting: s between single quotes, each single quote in s closed, escaped and reopened.
func quote(s string) string {
	return quoteMark + strings.ReplaceAll(s, quoteMark, quoteEscaped) + quoteMark
}
