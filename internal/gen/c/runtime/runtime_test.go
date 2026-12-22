package cruntime

import (
	"slices"
	"testing"
)

// CODEGEN.md §3.5 CN-08 (DECISIONS 722, 733, 739): Identifiers reads code alone: comments, string and character literals, directive names and #include lines hold none (DECISIONS 739); words split on every other byte, and numbers are no identifiers.
func TestIdentifiersOfText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"line comment", "int a; // b c\nint d;", []string{"a", "d", "int"}},
		{"block comment over lines", "x /* y\nz */ w", []string{"w", "x"}},
		{"unclosed block comment", "x /* y", []string{"x"}},
		{"string and char", "f(\"g \\\" h\", 'i', '\\'')", []string{"f"}},
		{"directive", "#ifndef A_B\n#  define C 1\n#error \"D e\"\n#endif", []string{"A_B", "C"}},
		{"include", "#include <stdint.h>\n#include \"x.h\"\nuint8_t y;", []string{"uint8_t", "y"}},
		{"directive after a comment line", "// m\n#ifndef G\n/* a\n * b */\n#define H", []string{"G", "H"}},
		{"numbers", "z = 0x1fu + 12 + UINT64_C(3);", []string{"UINT64_C", "z"}},
	} {
		if got := identifiersOf(c.text); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// CODEGEN.md §3.5 CN-08, DECISIONS 739: no directive name of canon_c.h is one of its identifiers. A directive right after a `code // comment` line would leak its name, since cppruntime.Code swallows that line's break.
func TestIdentifiersHoldNoDirectiveName(t *testing.T) {
	t.Parallel()
	ids := Identifiers()
	for _, name := range []string{"define", "elif", "endif", "ifdef", "ifndef", "include", "pragma", "undef"} {
		if slices.Contains(ids, name) {
			t.Errorf("Identifiers holds the directive name %s", name)
		}
	}
}
