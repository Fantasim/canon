package clayout_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// CODEGEN.md §8a.2 CL-17: offset, direct or search by the tenth rule; direct against sorted, ties to direct.
func TestLookupForms(t *testing.T) {
	for _, c := range []struct {
		name   string
		codes  []int64
		others uint64
		want   clayout.Form
	}{
		{"codes from the first", []int64{5, 6, 7}, 0, clayout.FormOffset},
		{"no other byte: search", []int64{0, 10, 20, 31}, 0, clayout.FormSearch},
		{"search saves less than a tenth: direct", []int64{0, 10, 20, 31}, 1000, clayout.FormDirect},
		{"search saves exactly a tenth", []int64{0, 10, 20, 31}, 135, clayout.FormSearch},
		{"one byte short of a tenth", []int64{0, 10, 20, 31}, 136, clayout.FormDirect},
		{"out of order: a permutation", []int64{31, 0, 20, 10}, 0, clayout.FormSearch},
		{"signed codes", []int64{-5, 3, -1}, 1000, clayout.FormDirect},
	} {
		l := clayout.CodeIndexOf(c.codes, true, c.others)
		if l.Form != c.want {
			t.Errorf("%s: %v, want %v", c.name, l.Form, c.want)
		}
		checkLookup(t, c.name, l, codeKeys(c.codes), 1<<63)
	}
	for _, c := range []struct {
		name string
		keys []int64
		want clayout.Form
	}{
		{"in key order: no index", []int64{1, 2, 3}, clayout.FormInOrder},
		{"equal bytes: direct", []int64{3, 1, 2}, clayout.FormDirect},
		{"a wide span: sorted", []int64{900, 1, 40000, 7}, clayout.FormSorted},
	} {
		l := clayout.IntIndexOf(c.keys, true)
		if l.Form != c.want {
			t.Errorf("%s: %v, want %v", c.name, l.Form, c.want)
		}
		checkLookup(t, c.name, l, codeKeys(c.keys), 1<<63)
	}
}

// tkey is a key read back: a string, or a code in its column's order.
type tkey struct {
	s string
	o uint64
}

func cmpKey(a, b tkey) int {
	if c := strings.Compare(a.s, b.s); c != 0 {
		return c
	}
	return cmpU(a.o, b.o)
}

func codeKeys(codes []int64) []tkey {
	out := make([]tkey, len(codes))
	for i, c := range codes {
		out[i] = tkey{o: uint64(c) ^ 1<<63}
	}
	return out
}

// find is what the C lookup does with l over keys in position order: the position of probe, or false.
func find(l *clayout.Lookup, keys []tkey, flip uint64, probe tkey) (int, bool) {
	n := len(keys)
	switch l.Form {
	case clayout.FormOffset, clayout.FormDirect:
		idx := probe.o - (l.Base ^ flip)
		if l.Form == clayout.FormOffset {
			return int(idx), idx < uint64(n)
		}
		if idx >= uint64(l.Index.Count) {
			return 0, false
		}
		e := elem(l.Index, int(idx))
		return int(e), e < uint64(n)
	case clayout.FormLinear:
		i := slices.IndexFunc(keys, func(k tkey) bool { return k == probe })
		return i, i >= 0
	}
	at := func(i int) int {
		if l.Index == nil {
			return i
		}
		return int(elem(l.Index, i))
	}
	lo, hi := 0, n
	for lo < hi {
		mid := (lo + hi) / 2
		if cmpKey(keys[at(mid)], probe) < 0 {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < n && keys[at(lo)] == probe {
		return at(lo), true
	}
	return 0, false
}

// checkLookup checks that every key finds its own position through l, and that keys just outside miss;
// flip turns a signed key back into its code.
func checkLookup(t *testing.T, name string, l *clayout.Lookup, keys []tkey, flip uint64) {
	t.Helper()
	for i, k := range keys {
		if got, ok := find(l, keys, flip, k); !ok || got != i {
			t.Errorf("%s: key %d found at %d (%v), want %d", name, i, got, ok, i)
		}
	}
	for _, k := range missesOf(keys) {
		if _, ok := find(l, keys, flip, k); ok {
			t.Errorf("%s: absent key %+v found", name, k)
		}
	}
}

// missesOf are keys no position holds: each string key extended by a byte, each code's neighbours.
func missesOf(keys []tkey) []tkey {
	strs := slices.ContainsFunc(keys, func(k tkey) bool { return k.s != "" })
	var out []tkey
	for _, k := range keys {
		near := []tkey{{o: k.o + 1}, {o: k.o - 1}}
		if strs {
			near = []tkey{{s: k.s + "\xff"}, {s: k.s + "\x00"}}
		}
		for _, m := range near {
			if !slices.Contains(keys, m) {
				out = append(out, m)
			}
		}
	}
	return out
}

// lookupPackage holds every lookup: a coded table with codes out of order, a table with @stable fields, a map
// field of 20 pairs, a keyed list keyed by a signed Int, a @codes enum, and a coded table no value bakes.
func lookupPackage() *ir.Package {
	level := &ir.Enum{Pkg: "demo", Name: "Level", Codes: &ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}, Members: []*ir.EnumMember{
		{Name: "lo", Wire: "lo", Code: 10}, {Name: "hi", Wire: "high", Index: 1, Code: -3}, {Name: "mid", Wire: "mid", Index: 2, Code: 700},
	}}
	stringType := ir.TypeRef{Kind: types.String}
	item := &ir.Record{Pkg: "demo", Name: "Item", Fields: []*ir.Field{
		{Name: "code", Type: intType, Stable: true},
		{Name: "tags", Type: ir.TypeRef{Kind: types.Map, Key: &stringType, Elem: &intType}},
		{Name: "label", Type: stringType, Stable: true},
	}}
	plain := &ir.Record{Pkg: "demo", Name: "Plain", Fields: []*ir.Field{
		{Name: "id", Type: intType, Stable: true}, {Name: "name", Type: stringType, Stable: true},
	}}
	kr := &ir.Record{Pkg: "demo", Name: "K", Fields: []*ir.Field{{Name: "k", Type: intType}}}
	set := &ir.IDSet{Table: "demo.items", Bits: 64, Signed: true, Keys: []string{"b", "a", "c"}, Codes: []int64{7, 3, 900}, Retired: []bool{false, true, false}}
	unbaked := &ir.IDSet{Table: "demo.unbaked", Bits: 64, Keys: []string{"q", "p"}, Codes: []int64{4, 5}, Retired: []bool{true, false}}
	tags := &value.Map{}
	for i := range 20 {
		tags.Keys, tags.Vals = append(tags.Keys, &value.Str{V: fmt.Sprintf("t%02d", (i*7)%20)}), append(tags.Vals, &value.Int{V: int64(i)})
	}
	items := &value.Table{}
	for i, k := range set.Keys {
		m := &value.Map{}
		if i == 0 {
			m = tags
		}
		items.Entries = append(items.Entries, &value.Record{Ident: &value.Identity{Key: value.Key{S: k}, Retired: set.Retired[i]},
			Fields: []value.Value{&value.Int{V: set.Codes[i]}, m, &value.Str{V: "lb" + k}}})
	}
	plains := &value.Table{}
	for i, k := range []string{"x", "w", "y"} {
		plains.Entries = append(plains.Entries, &value.Record{Ident: &value.Identity{Key: value.Key{S: k}},
			Fields: []value.Value{&value.Int{V: int64([]int{40, -2, 9}[i])}, &value.Str{V: []string{"m", "a", "z"}[i]}}})
	}
	kl := &value.List{}
	for _, k := range []int64{5, -3, 12} {
		kl.Elems = append(kl.Elems, &value.Record{Fields: []value.Value{&value.Int{V: k}}})
	}
	return &ir.Package{Name: "demo", Types: []ir.Type{level, item, plain, kr}, Values: []*ir.Value{
		{Name: "items", Type: ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: item}, Coded: set}, V: items, IDs: set.Keys},
		{Name: "plains", Type: ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: plain}}, V: plains, IDs: []string{"x", "w", "y"}},
		{Name: "kl", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Record, Named: kr}, KeyedBy: &ir.KeyField{Name: "k"}}, V: kl},
		{Name: "unbaked", Type: ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: item}, Coded: unbaked}},
	}}
}

// CODEGEN.md §8a.2 CL-17, CL-18, CS-14: every lookup finds every key at its position and misses absent keys.
func TestLayoutLookups(t *testing.T) {
	pkgs := slices.Clip(exampleIR(t))
	pkgs = append(pkgs, fixtureIR(t, recursiveDir)...)
	pkgs = append(pkgs, lookupPackage())
	forms := map[clayout.Form]int{}
	for _, p := range pkgs {
		lay, err := clayout.Layout(p)
		if err != nil {
			continue
		}
		if n, err := readBack(t, p); err != nil || n == 0 && len(p.Values) > 0 {
			t.Errorf("%s: %d values read back: %v", p.Name, n, err)
		}
		for _, l := range packageLookups(t, lay) {
			forms[l.l.Form]++
			checkLookup(t, p.Name+" "+l.name, l.l, l.keys, l.flip)
		}
		countFinds(lay, forms)
	}
	for _, f := range []clayout.Form{clayout.FormOffset, clayout.FormDirect, clayout.FormSearch, clayout.FormInOrder, clayout.FormSorted, clayout.FormLinear, clayout.FormPermutation} {
		if forms[f] == 0 {
			t.Errorf("no lookup in form %v", f)
		}
	}
	t.Logf("lookups by form: %v", forms)
}

// countFinds counts the forms of every collection segment's Find.
func countFinds(lay *clayout.Package, forms map[clayout.Form]int) {
	for _, v := range lay.Values {
		for _, s := range v.Segments {
			if s.Find != nil {
				forms[s.Find.Form]++
			}
		}
	}
}

// namedLookup is a lookup, the keys it is over in position order, read back from their column, and what
// turns a signed key back into its code.
type namedLookup struct {
	name string
	l    *clayout.Lookup
	keys []tkey
	flip uint64
}

// keyReader reads lookups' keys back.
type keyReader struct {
	t *testing.T
	r *reader
}

func (kr keyReader) of(name string, l *clayout.Lookup, c *clayout.Column, rows int) namedLookup {
	kr.t.Helper()
	flip := uint64(0)
	if c.Signed() {
		flip = 1 << 63
	}
	return namedLookup{name, l, keysOf(kr.t, kr.r, c, rows), flip}
}

// packageLookups are every lookup of lay but the collections' Find, which checkOrders checks.
func packageLookups(t *testing.T, lay *clayout.Package) []namedLookup {
	t.Helper()
	var out []namedLookup
	r := &reader{pool: lay.Pool}
	kr := keyReader{t, r}
	for _, b := range lay.IDs {
		if b.Codes != nil && b.Codes.Role != clayout.RoleCode || b.Keys.Role != clayout.RoleKey {
			t.Errorf("%s: id block keys of role %d, or codes of another role", b.Table, b.Keys.Role)
		}
		rows := columnRows(b.Keys)
		out = append(out, kr.of(b.Table+" Find", b.Find, b.Keys, rows))
		if b.Codes != nil {
			out = append(out, kr.of(b.Table+" OfCode", b.OfCode, b.Codes, rows))
		}
	}
	for _, e := range lay.Enums {
		if e.Wires.Role != clayout.RoleWire || e.Names.Role != clayout.RoleName {
			t.Errorf("%s: enum tables of roles %d and %d", e.Name, e.Names.Role, e.Wires.Role)
		}
		rows := columnRows(e.Wires)
		out = append(out, kr.of(e.Name+" FromWire", e.FromWire, e.Wires, rows))
		if e.Codes != nil {
			out = append(out, kr.of(e.Name+" OfCode", e.OfCode, e.Codes, rows))
		}
	}
	for _, v := range lay.Values {
		r.v = v
		for _, l := range v.Lookups {
			c := columnOf(t, lay, v.Segments[0].Position, l.Name, clayout.RoleValue)
			out = append(out, kr.of(v.Name+" Find "+l.Name, l, c, v.Segments[0].Rows))
		}
		checkOrders(t, r, v)
	}
	return out
}

// columnRows are the rows of a column of every cell present, by its arrays.
func columnRows(c *clayout.Column) int {
	rows := 0
	for _, a := range c.Arrays {
		if a.Kind != clayout.ArrayDict && a.Kind != clayout.ArrayPairOffsets && a.Kind != clayout.ArrayPairLengths {
			rows = max(rows, a.Count)
		}
	}
	return rows
}

// checkOrders checks each collection segment's Find (CS-14): linear, or each instance's rows in a
// permutation that sorts them by key.
func checkOrders(t *testing.T, r *reader, v *clayout.Value) {
	t.Helper()
	for i, s := range v.Segments {
		if s.Find == nil || s.Find.Form != clayout.FormPermutation {
			continue
		}
		role := clayout.RoleValue
		if s.Find.Name == "" {
			role = clayout.RoleKey
		}
		keys := keysOf(t, r, colIn(t, s, s.Find.Name, role), s.Rows)
		for _, b := range instances(v, i, s) {
			var sorted []tkey
			var perm []int
			for j := b[0]; j < b[1]; j++ {
				p := int(elem(s.Find.Index, j))
				perm, sorted = append(perm, p), append(sorted, keys[b[0]+p])
			}
			if !slices.IsSortedFunc(sorted, cmpKey) || len(slices.Compact(slices.Sorted(slices.Values(perm)))) != len(perm) {
				t.Errorf("%s: instance %v is not sorted by its permutation %v", s.Position, b, perm)
			}
		}
	}
}

func colIn(t *testing.T, s *clayout.Segment, path string, role clayout.Role) *clayout.Column {
	t.Helper()
	for _, c := range s.Columns {
		if c.Path == path && c.Role == role {
			return c
		}
	}
	t.Fatalf("%s: no key column %q", s.Position, path)
	return nil
}

// instances are the [begin, end) row ranges of segment i's instances, by its parent's ends column.
func instances(v *clayout.Value, i int, s *clayout.Segment) [][2]int {
	for _, p := range v.Segments {
		for _, c := range p.Columns {
			if c.Role != clayout.RoleEnds || c.Segment != i {
				continue
			}
			var out [][2]int
			for row := range p.Rows {
				b, e := endsAt(c, row)
				out = append(out, [2]int{int(b), int(e)})
			}
			return out
		}
	}
	return [][2]int{{0, s.Rows}}
}

func keysOf(t *testing.T, r *reader, c *clayout.Column, rows int) []tkey {
	t.Helper()
	out := make([]tkey, rows)
	for i := range out {
		if c.Kind == clayout.CellString {
			s, _, err := r.str(c, i)
			if err != nil {
				t.Fatal(err)
			}
			out[i] = tkey{s: s}
			continue
		}
		_, code, _ := cellAt(c, i)
		if c.Signed() {
			code ^= 1 << 63
		}
		out[i] = tkey{o: code}
	}
	return out
}

// CODEGEN.md §8a.2 CL-17, CS-10 (DECISIONS 737): FindBy of each required @stable field but a coded code field.
func TestLayoutFindBy(t *testing.T) {
	lay, err := clayout.Layout(lookupPackage())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"items": "label", "plains": "id name", "kl": "k"}
	for _, v := range lay.Values {
		var got []string
		for _, l := range v.Lookups {
			got = append(got, l.Name)
		}
		if g := strings.Join(got, " "); g != want[v.Name] {
			t.Errorf("%s: lookups by %q, want %q", v.Name, g, want[v.Name])
		}
	}
	kl := lay.Values[slices.IndexFunc(lay.Values, func(v *clayout.Value) bool { return v.Name == "kl" })]
	if len(kl.Lookups) != 1 || kl.Lookups[0].Index == nil || !strings.HasSuffix(kl.Lookups[0].Index.Name, "##find") {
		t.Errorf("kl: a keyed list's Find is named ##find: %+v", kl.Lookups)
	}
}
