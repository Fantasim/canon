package shell

import (
	"errors"
	"fmt"
	"testing"
)

// SHELL.md SH-21: a POSIX shell prints its variables as set does, in single quotes, with "'"
// written '\” (dash and busybox: '"'"'); the parser reads them back, a malformed text is refused.
func TestParseSet(t *testing.T) {
	tests := []struct {
		name, in, want string
		err            error
	}{
		{"empty", "", "map[]", nil},
		{"quoted", "A='x y'\nB=''\n", "map[A:x y B:]", nil},
		{"unquoted", "A=x\n", "map[A:x]", nil},
		{"dash quote", "A='it'\"'\"'s'\n", "map[A:it's]", nil},
		{"backslash quote", "A='it'\\''s'\n", "map[A:it's]", nil},
		{"value with a line that looks like a variable", "A='x\nB=y'\n", "map[A:x\nB=y]", nil},
		{"backslash kept in quotes", "A='a\\\\b'\n", "map[A:a\\\\b]", nil},
		{"no equals", "A\n", "map[]", errSetOutput},
		{"unterminated quote", "A='x\n", "map[]", errSetOutput},
		{"bad name", "1A=x\n", "map[]", errSetOutput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSet([]byte(tt.in))
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
			if err == nil {
				if s := fmt.Sprint(scalarValues(got)); s != tt.want {
					t.Errorf("parseSet = %q, want %q", s, tt.want)
				}
			}
		})
	}
}

// scalarValues is the values of vars by name, for comparison.
func scalarValues(vars map[string]Var) map[string]string {
	out := map[string]string{}
	for k, v := range vars {
		out[k] = v.Value
	}
	return out
}

// SHELL.md SH-07, SH-20: bash's dump is NUL-delimited records: name, kind, then a value, or a
// count and that many subscript/value pairs.
func TestParseDump(t *testing.T) {
	tests := []struct {
		name, in string
		want     string
		err      error
	}{
		{"empty", "", "map[]", nil},
		{"scalar", "A\x00s\x00x\x00", "map[A:{115 x []}]", nil},
		{"array", "L\x00a\x001\x000\x00z\x00", "map[L:{97  [{0 z}]}]", nil},
		{"associative sorted", "M\x00A\x002\x00b\x001\x00a\x002\x00", "map[M:{65  [{a 2} {b 1}]}]", nil},
		{"truncated", "A\x00s\x00", "map[]", errDump},
		{"bad count", "L\x00a\x00x\x00", "map[]", errDump},
		{"unknown kind", "A\x00q\x00x\x00", "map[]", errDump},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseDump([]byte(tt.in))
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
			if err == nil && fmt.Sprint(got) != tt.want {
				t.Errorf("parseDump = %v, want %v", got, tt.want)
			}
		})
	}
}
