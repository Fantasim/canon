package cppgen

import "testing"

// ADR-0028 §15.1 rule 1.a, M-R: textf fills a template and indents every non-empty line at base+depth levels on top of its own; a blank line stays empty.
func TestWriterTextf(t *testing.T) {
	tests := []struct {
		name  string
		base  int
		depth int
		text  string
		args  []any
		want  string
	}{
		{"flat at depth zero", 0, 0, "a;\nb;\n", nil, "a;\nb;\n"},
		{"relative indentation kept", 0, 1, "if (x) {\n    y;\n}\n", nil, "    if (x) {\n        y;\n    }\n"},
		{"arguments, one repeated", 0, 2, "%[1]s = %[2]d;\n%[1]s++;\n", []any{"n", 3}, "        n = 3;\n        n++;\n"},
		{"blank lines stay empty", 0, 1, "a;\n\nb;\n", nil, "    a;\n\n    b;\n"},
		{"base adds to depth", 2, 1, "a;\n", nil, "            a;\n"},
		{"no final line break", 0, 1, "a;\nb;", nil, "    a;\n    b;"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := writer{base: tc.base}
			w.textf(tc.depth, tc.text, tc.args...)
			if got := w.String(); got != tc.want {
				t.Errorf("textf = %q, want %q", got, tc.want)
			}
		})
	}
}

// ADR-0028 §15.1 rule 1.a: indented prefixes every non-empty line, and a line holding only whitespace is left as is.
func TestIndented(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		depth int
		want  string
	}{
		{"empty text", "", 1, ""},
		{"depth zero", "a\nb\n", 0, "a\nb\n"},
		{"two levels", "a\n  b\n", 2, "        a\n          b\n"},
		{"a line holding only whitespace is left as is", "a\n   \nb\n", 1, "    a\n   \n    b\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := indented(tc.text, tc.depth); got != tc.want {
				t.Errorf("indented = %q, want %q", got, tc.want)
			}
		})
	}
}
