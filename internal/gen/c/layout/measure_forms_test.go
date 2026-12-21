package clayout_test

import (
	"flag"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

var measureForms = flag.String("measure.forms", "", "project directory whose values' bytes and forms are counted (\"examples\" for examples/)")

// formBreakdown are a project's bytes by what holds them, and its columns by (form, coding).
type formBreakdown struct {
	values, columns, keys, ids, lookups, enums, pool, typeOnly int
	forms, byElem                                              map[string]int
}

func arraysSize(as []*clayout.Array) int {
	n := 0
	for _, a := range as {
		n += a.Size()
	}
	return n
}

func lookupSize(l *clayout.Lookup) int {
	if l == nil || l.Index == nil {
		return 0
	}
	return l.Index.Size()
}

// add counts a package's layout.
func (f *formBreakdown) add(lay *clayout.Package) {
	f.pool += len(lay.Pool.Bytes)
	for _, v := range lay.Values {
		f.values++
		for _, s := range v.Segments {
			f.lookups += lookupSize(s.Find)
			for _, c := range s.Columns {
				f.columns += arraysSize(c.Arrays)
				f.forms[fmt.Sprintf("%-20s %s", c.Form, c.Coding)]++
				f.byElem[elemNames[c.Elem]] += arraysSize(c.Arrays)
			}
		}
		for _, l := range v.Lookups {
			f.lookups += lookupSize(l)
		}
	}
	for _, b := range lay.IDs {
		f.keys += arraysSize(b.Keys.Arrays)
		f.ids += lookupSize(b.Find) + lookupSize(b.OfCode)
		if b.Codes != nil {
			f.ids += arraysSize(b.Codes.Arrays)
		}
	}
	f.typeOnly += typeOnlyBytes(lay)
	for _, e := range lay.Enums {
		for _, c := range []*clayout.Column{e.Names, e.Wires, e.Retired, e.Codes} {
			if c != nil {
				f.enums += arraysSize(c.Arrays)
			}
		}
		f.enums += lookupSize(e.FromWire) + lookupSize(e.OfCode)
	}
}

var elemNames = map[clayout.Elem]string{
	clayout.ElemCode: "code", clayout.ElemBool: "bool", clayout.ElemRow: "row", clayout.ElemFloat: "float",
	clayout.ElemString: "string", clayout.ElemEnds: "ends", clayout.ElemFloat32: "float32", clayout.ElemMask: "mask",
	clayout.ElemCodedRef: "coded ref",
}

// typeOnlyBytes are the bytes of the unique strings only the enum and kind tables hold, no value or key.
func typeOnlyBytes(lay *clayout.Package) int {
	r := &reader{pool: lay.Pool}
	held := map[string]bool{}
	for _, c := range packageStrings(lay) {
		for _, s := range strsOf(r, c.col, c.rows) {
			held[s] = true
		}
	}
	only := map[string]bool{}
	for _, e := range lay.Enums {
		for _, s := range append(strsOf(r, e.Names, columnRows(e.Names)), strsOf(r, e.Wires, columnRows(e.Wires))...) {
			only[s] = only[s] || !held[s]
		}
	}
	n := 0
	for s, ok := range only { //canon:unordered a sum
		if ok {
			n += len(s)
		}
	}
	return n
}

// rowsCol is a string column and its rows.
type rowsCol struct {
	col  *clayout.Column
	rows int
}

// packageStrings are the string columns of lay's values and its id blocks' keys.
func packageStrings(lay *clayout.Package) []rowsCol {
	var out []rowsCol
	for _, v := range lay.Values {
		for _, s := range v.Segments {
			out = append(out, segmentStrings(s)...)
		}
	}
	for _, b := range lay.IDs {
		out = append(out, rowsCol{b.Keys, columnRows(b.Keys)})
	}
	return out
}

func segmentStrings(s *clayout.Segment) []rowsCol {
	var out []rowsCol
	for _, c := range s.Columns {
		if c.Kind == clayout.CellString {
			out = append(out, rowsCol{c, s.Rows})
		}
	}
	return out
}

// strsOf are a string column's present strings.
func strsOf(r *reader, c *clayout.Column, rows int) []string {
	var out []string
	for i := range rows {
		if s, ok, _ := r.str(c, i); ok {
			out = append(out, s)
		}
	}
	return out
}

// CODEGEN.md §8a.2 CL-06's measurement: bytes by what holds them, columns by (form, coding).
func TestMeasureForms(t *testing.T) {
	if *measureForms == "" {
		t.Skip("a measurement: run with -measure.forms=<project dir> (or examples)")
	}
	f := formBreakdown{forms: map[string]int{}, byElem: map[string]int{}}
	h := &hBreakdown{}
	for _, p := range measuredIRAt(t, *measureForms) {
		lay, err := clayout.Layout(p)
		if err != nil {
			t.Logf("%s refused: %v", p.Name, err)
			continue
		}
		f.add(lay)
		h.add(lay)
	}
	var b strings.Builder
	h.write(&b)
	fmt.Fprintf(&b, "values %d columns %d keys %d pool %d (columns+keys+pool %d)\n", f.values, f.columns, f.keys, f.pool, f.columns+f.keys+f.pool)
	fmt.Fprintf(&b, "id codes and indexes %d lookups %d enum tables %d; everything %d\n", f.ids, f.lookups, f.enums,
		f.columns+f.keys+f.pool+f.ids+f.lookups+f.enums)
	fmt.Fprintf(&b, "pool bytes of strings only enum and kind tables hold: %d\n", f.typeOnly)
	for _, k := range slices.Sorted(maps.Keys(f.byElem)) {
		fmt.Fprintf(&b, "columns of %s: %d\n", k, f.byElem[k])
	}
	for _, k := range slices.Sorted(maps.Keys(f.forms)) {
		fmt.Fprintf(&b, "%s %d\n", k, f.forms[k])
	}
	t.Log("\n" + b.String())
}
