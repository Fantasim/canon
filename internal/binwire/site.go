package binwire

import "strings"

// Level is one step of a static site into a collection's type (BINARY.md §6.5).
type Level uint8

// SiteOf is the static site of BINARY.md §6.5: `<owner>.<field>` (a value's row in a file of a non-record type: the value's name, owner ""), then one step per level: `[]` for an element or a nested table's entry, `{key}` and `{value}` for a map's key and value. A stored function's field is `$<fn>`, a lookup cell's `$<fn>()`.
func SiteOf(owner, field string, levels []Level) string {
	var b strings.Builder
	if owner != "" {
		b.WriteString(owner + siteDot)
	}
	b.WriteString(field)
	for _, l := range levels {
		b.WriteString(levelTexts[l])
	}
	return b.String()
}
