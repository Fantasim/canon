package clayout_test

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// wantClasses are the fixture's recursive classes and their cuts: the class graph's cycles, Tarjan's
// components, a cut being a field whose type holds a class of its own component (CL-02).
var wantClasses = []string{
	"r.T [kids named bySide keyed rows next]",
	"r.Slot [shape]",
	"r.Shape []",
	"r.Shape.group [parts named bySide slots rows inner]",
	"r.A [b]",
	"r.B [a]",
	"r.Box [inner]",
	"r.Link [next]",
	"r.Code [sub]",
}

// wantRows are, per class segment, its rows by one column, in CL-02's queue order: a value's own instances
// first, then each generation's occurrences field-major, one field over all the generation's rows in row order.
var wantRows = []struct {
	segment, path, rows string
	role                clayout.Role
}{
	{"trees", "n", "1 17 2 4 5 7 8 9 10 12 13 15 3 14 11 6 16", clayout.RoleValue},
	{"shelves_Box", "name", "a c b", clayout.RoleValue},
	{"forests_Box", "name", "d f e", clayout.RoleValue},
	{"pairs_Box", "name", "l1 l2 l4 r1 r2 r4 l3", clayout.RoleValue},
	{"pairs", "left", "0 1 2", clayout.RoleRow},
	{"pairs", "right", "3 4 5", clayout.RoleRow},
	{"chain", "id", "1 2 3", clayout.RoleValue},
	{"shapes_Slot", "n", "1 2", clayout.RoleValue},
	{"codes", "code", "7 3 9 70 90 900", clayout.RoleValue},
}

// CODEGEN.md §8a.11 CT-12 (CL-01-CL-03): the recursive fixture reads back, with CL-02's cuts, segments and queue order.
func TestLayoutRecursive(t *testing.T) {
	pkgs := fixtureIR(t, recursiveDir)
	for _, p := range pkgs {
		if n, err := readBack(t, p); err != nil || n == 0 {
			t.Errorf("%s: %d values read back: %v", p.Name, n, err)
		}
	}
	p := pkgs[slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "r" })]
	lay, err := clayout.Layout(p)
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	for _, c := range lay.Classes {
		classes = append(classes, fmt.Sprintf("%s %v", c.Name, c.Cuts))
	}
	if !slices.Equal(classes, wantClasses) {
		t.Errorf("classes:\n%s\nwant:\n%s", strings.Join(classes, "\n"), strings.Join(wantClasses, "\n"))
	}
	for _, v := range lay.Values {
		oneSegmentPerClass(t, v)
	}
	for _, w := range wantRows {
		if got := columnText(t, lay, w.segment, w.path, w.role); got != w.rows {
			t.Errorf("%s.%s rows %q, want %q", w.segment, w.path, got, w.rows)
		}
	}
	deepChain(t, lay)
	// the retired bits are the id block's, over the entries alone (DECISIONS 757), not a column of the class segment
	codes := lay.Values[slices.IndexFunc(lay.Values, func(v *clayout.Value) bool { return v.Name == "codes" })]
	var bits []string
	for i := range codes.Len {
		present, gone, _ := cellAt(codes.IDs.Retired, i)
		bits = append(bits, fmt.Sprint(gone))
		if !present {
			t.Errorf("codes row %d: no retired bit", i)
		}
	}
	if got := strings.Join(bits, " "); got != "0 1 0" {
		t.Errorf("codes' retired bits %q, want \"0 1 0\"", got)
	}
}

// oneSegmentPerClass checks that no two segments of v hold one class (CL-02).
func oneSegmentPerClass(t *testing.T, v *clayout.Value) {
	t.Helper()
	var seen []string
	for _, s := range v.Segments {
		if s.Class != "" && slices.Contains(seen, s.Class) {
			t.Errorf("%s: two segments of %s", v.Name, s.Class)
		}
		seen = append(seen, s.Class)
	}
}

// deepChain checks the 1,000-deep chain: one segment of 1,000 rows, the head first, each row's next the row after it.
func deepChain(t *testing.T, lay *clayout.Package) {
	t.Helper()
	v := valueOf(t, lay, "long")
	if len(v.Segments) != 1 || v.Segments[0].Rows != 1000 {
		t.Fatalf("long: %d segments, want one of 1000 rows", len(v.Segments))
	}
	depths, next := columnText(t, lay, "long", "depth", clayout.RoleValue), columnText(t, lay, "long", "next", clayout.RoleRow)
	var wantDepths, wantNext []string
	for i := range 1000 {
		wantDepths = append(wantDepths, fmt.Sprint(999-i))
		if i < 999 {
			wantNext = append(wantNext, fmt.Sprint(i+1))
		} else {
			wantNext = append(wantNext, "none")
		}
	}
	if depths != strings.Join(wantDepths, " ") || next != strings.Join(wantNext, " ") {
		t.Errorf("long: depths %.40q…, next %.40q…", depths, next)
	}
}

func valueOf(t *testing.T, lay *clayout.Package, name string) *clayout.Value {
	t.Helper()
	i := slices.IndexFunc(lay.Values, func(v *clayout.Value) bool { return v.Name == name })
	if i < 0 {
		t.Fatalf("no value %s", name)
	}
	return lay.Values[i]
}

// columnText is the cells of the column of role at path of the segment at position, each a string, a number
// or "none", through the reader's cell decoding.
func columnText(t *testing.T, lay *clayout.Package, position, path string, role clayout.Role) string {
	t.Helper()
	for _, v := range lay.Values {
		r, err := newReader("", lay, v)
		if err != nil {
			t.Fatal(err)
		}
		seg, ok := r.segs[position]
		if !ok {
			continue
		}
		c := r.cols[colKey{seg, path, role}]
		if c == nil {
			t.Fatalf("%s has no column %s of role %d", position, path, role)
		}
		return cellsText(t, r, c, v.Segments[seg].Rows)
	}
	t.Fatalf("no segment %s", position)
	return ""
}

func cellsText(t *testing.T, r *reader, c *clayout.Column, rows int) string {
	t.Helper()
	var out []string
	for row := range rows {
		present, code, _ := cellAt(c, row)
		switch {
		case !present:
			out = append(out, "none")
		case c.Kind == clayout.CellString:
			s, _, err := r.str(c, row)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		default:
			out = append(out, fmt.Sprint(int64(code)))
		}
	}
	return strings.Join(out, " ")
}

// CODEGEN.md §8a.2 CL-21: two runs at GOMAXPROCS 1 and 8 lay out every example and fixture byte for byte alike.
func TestLayoutDeterministic(t *testing.T) {
	pkgs := append(slices.Clip(exampleIR(t)), fixtureIR(t, recursiveDir)...)
	pkgs = append(pkgs, fixtureIR(t, cellsDir)...)
	pkgs = append(pkgs, lookupPackage())
	run := func(procs int) string {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
		var b strings.Builder
		for _, p := range pkgs {
			lay, err := clayout.Layout(p)
			switch {
			case errors.Is(err, clayout.ErrKind) && slices.Contains(refusedPackages, p.Name):
			case err != nil:
				t.Fatalf("%s: %v", p.Name, err)
			default:
				dumpLayout(&b, lay)
			}
		}
		return b.String()
	}
	one, eight := run(1), run(8)
	if one != eight {
		t.Fatalf("GOMAXPROCS 1 and 8 differ:\n%s", firstDiff(one, eight))
	}
	if !strings.Contains(one, "#") {
		t.Fatal("no array was dumped")
	}
}

// dumpLayout writes every array of lay and its pool, in order: values, lookups' indexes, id blocks and enum tables.
func dumpLayout(b *strings.Builder, lay *clayout.Package) {
	defer dumpTables(b, lay)
	fmt.Fprintf(b, "pool %x\n", lay.Pool.Bytes)
	for _, v := range append(slices.Clip(lay.Values), lay.Fns...) {
		fmt.Fprintf(b, "value %s %d\n%s", v.Name, v.Len, v.Record())
		cols := []*clayout.Column{}
		for _, s := range v.Segments {
			fmt.Fprintf(b, "segment %s %s %d\n", s.Position, s.Class, s.Rows)
			cols = append(cols, s.Columns...)
		}
		if v.IDs != nil {
			cols = append(cols, v.IDs.Keys)
		}
		for _, c := range cols {
			fmt.Fprintf(b, "column %q %d %d %d %d %d %q\n", c.Path, c.Role, c.Kind, c.Segment, c.Form, c.Coding, c.Entries)
			for _, a := range c.Arrays {
				fmt.Fprintf(b, "%s %d %d %d %d %d %s %x %x\n", a.Name, a.Kind, a.Width, a.Base, a.Count, a.Sentinel, a.Shares, a.Bytes, a.Words)
			}
		}
	}
}

// dumpTables writes every lookup index, every id block's and enum's arrays, with their contents.
func dumpTables(b *strings.Builder, lay *clayout.Package) {
	var cols []*clayout.Column
	var looks []*clayout.Lookup
	for _, v := range lay.Values {
		looks = append(looks, v.Lookups...)
		for _, s := range v.Segments {
			looks = append(looks, s.Find)
		}
	}
	for _, ids := range lay.IDs {
		cols, looks = append(cols, ids.Keys, ids.Codes, ids.Retired), append(looks, ids.Find, ids.OfCode)
	}
	for _, e := range lay.Enums {
		cols, looks = append(cols, e.Names, e.Wires, e.Retired, e.Codes), append(looks, e.FromWire, e.OfCode)
	}
	for _, c := range cols {
		dumpArrays(b, c)
	}
	for _, l := range looks {
		if l != nil {
			fmt.Fprintf(b, "lookup %q %v %d\n", l.Name, l.Form, l.Base)
			dumpArray(b, l.Index)
		}
	}
}

func dumpArrays(b *strings.Builder, c *clayout.Column) {
	if c == nil {
		return
	}
	fmt.Fprintf(b, "column %q %d %v %v\n", c.Path, c.Role, c.Form, c.Coding)
	for _, a := range c.Arrays {
		dumpArray(b, a)
	}
}

func dumpArray(b *strings.Builder, a *clayout.Array) {
	if a != nil {
		fmt.Fprintf(b, "%s %d %d %d %d %d %s %x %x\n", a.Name, a.Kind, a.Width, a.Base, a.Count, a.Sentinel, a.Shares, a.Bytes, a.Words)
	}
}
