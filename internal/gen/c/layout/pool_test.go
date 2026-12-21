package clayout_test

import (
	"fmt"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// listOf is a package with one value, a list of elem holding vals.
func listOf(elem types.Kind, vals ...value.Value) *ir.Package {
	return &ir.Package{Name: "demo", Values: []*ir.Value{{
		Name: "v",
		Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: elem}},
		V:    &value.List{Elems: vals},
	}}}
}

func strs(ss ...string) []value.Value {
	out := make([]value.Value, len(ss))
	for i, s := range ss {
		out[i] = &value.Str{V: s}
	}
	return out
}

// CODEGEN.md §8a.2 CL-15, CL-16: the pool's kept strings, hosts, the empty string, and each cell's offset and length.
func TestPool(t *testing.T) {
	cases := []struct {
		name, pool string
		strs       []string
		cells      string
	}{
		{"kept strings sorted by bytes", "abc", []string{"c", "a", "b"}, "2+1 0+1 1+1"},
		{"the host is the first kept string in byte order", "xabyab", []string{"yab", "ab", "xab"}, "3+3 1+2 0+3"},
		{"a suffix of a suffix lies at its kept host's tail", "abc", []string{"c", "bc", "abc"}, "2+1 1+2 0+3"},
		{"the empty string is never stored", "x", []string{"", "x", ""}, "0+0 0+1 0+0"},
		{"a pool of only the empty string is one 0 byte", "\x00", []string{""}, "0+0"},
		{"a package with no string has a pool of one 0 byte", "\x00", nil, ""},
		{"an embedded NUL is a byte", "a\x00b", []string{"a\x00b"}, "0+3"},
	}
	for _, c := range cases {
		lay, err := clayout.Layout(listOf(types.String, strs(c.strs...)...))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := string(lay.Pool.Bytes); got != c.pool {
			t.Errorf("%s: pool %q, want %q", c.name, got, c.pool)
		}
		if got := cellsOf(t, lay); got != c.cells {
			t.Errorf("%s: cells %q, want %q", c.name, got, c.cells)
		}
	}
}

// cellsOf is each string cell of the value's one segment as offset+length, read back.
func cellsOf(t *testing.T, lay *clayout.Package) string {
	t.Helper()
	s := lay.Values[0].Segments
	if len(s) != 1 || len(s[0].Columns) != 1 {
		t.Fatalf("%d segments, want one of one column", len(s))
	}
	out := ""
	for row := range s[0].Rows {
		present, off, n := cellAt(s[0].Columns[0], row)
		if !present {
			t.Errorf("row %d absent", row)
		}
		out += fmt.Sprintf(" %d+%d", off, n)
	}
	if out == "" {
		return ""
	}
	return out[1:]
}

// CODEGEN.md §8a.2 CL-05, CL-16: equal lengths cost 0 bytes; dense tails at 25/26/57/58 bits.
func TestPackedWidths(t *testing.T) {
	cases := []struct {
		name         string
		p            *ir.Package
		array, width int
		base         uint64
		size         int
	}{
		{"equal lengths: the constant form", listOf(types.String, strs("ab", "cd", "ef")...), 1, 0, 2, 0},
		{"lengths from the shortest", listOf(types.String, strs("a", "bc", "def")...), 1, 2, 1, 4},
		{"25 bits: 3 bytes of tail", ints(0, 1<<25-1), 0, 25, 0, 7 + 3},
		{"26 bits: 7 bytes of tail", ints(0, 1<<26-1), 0, 26, 0, 7 + 7},
		{"57 bits: 7 bytes of tail", ints(0, 1<<57-1), 0, 57, 0, 15 + 7},
		{"58 bits: a typed 64-bit word each", ints(0, 1<<58-1), 0, 58, 0, 16},
	}
	for _, c := range cases {
		lay, err := clayout.LayoutForced(c.p, clayout.FormDense, clayout.CodingFOR)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		a := lay.Values[0].Segments[0].Columns[0].Arrays[c.array]
		if a.Width != c.width || a.Base != c.base || a.Size() != c.size {
			t.Errorf("%s: width %d base %d size %d, want %d %d %d", c.name, a.Width, a.Base, a.Size(), c.width, c.base, c.size)
		}
	}
}

func ints(vs ...int64) *ir.Package {
	out := make([]value.Value, len(vs))
	for i, v := range vs {
		out[i] = &value.Int{V: v}
	}
	return listOf(types.Int, out...)
}
