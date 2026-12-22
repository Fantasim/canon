package clayout

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Pool is a package's one pool of strings (CL-15): Bytes is the array, with no terminator; one 0 byte when the
// package has no string but the empty one, which is never stored.
type Pool struct {
	Bytes []byte
	at    map[string]uint64
}

// newPool lays out the unique non-empty strings of strs: kept strings sorted by bytes, every other string at
// the tail of its host (CL-15); each cell holds a length beside its offset (CL-16 (a), DECISIONS 735).
func newPool(strs []string) *Pool {
	slices.Sort(strs)
	strs = slices.DeleteFunc(slices.Compact(strs), func(s string) bool { return s == "" })
	p := &Pool{at: map[string]uint64{}}
	p.shared(strs)
	if len(p.Bytes) == 0 {
		p.Bytes = []byte{0}
	}
	return p
}

// shared lays out sorted unique non-empty strs with suffix sharing: a string that ends another unique string
// lies at the tail of its host, the kept string first in byte order among those it ends.
func (p *Pool) shared(strs []string) {
	rev := make([]string, len(strs))
	for i, s := range strs {
		rev[i] = reverse(s)
	}
	order := make([]int, len(strs))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(rev[a], rev[b]) })
	kept := make([]bool, len(strs))
	for k, i := range order {
		kept[i] = k+1 == len(order) || !strings.HasPrefix(rev[order[k+1]], rev[i])
	}
	for i, s := range strs {
		if kept[i] {
			p.at[s] = count(len(p.Bytes))
			p.Bytes = append(p.Bytes, s...)
		}
	}
	for k, i := range order {
		if !kept[i] {
			h := host(order[k+1:], rev, kept, i)
			p.at[strs[i]] = p.at[strs[h]] + count(len(strs[h])-len(strs[i]))
		}
	}
}

// host is the kept string first in byte order among those the string i ends: they follow it in after,
// the indexes in reversed-string order, as long as their reversal starts with its own.
func host(after []int, rev []string, kept []bool, i int) int {
	best := -1
	for _, j := range after {
		if !strings.HasPrefix(rev[j], rev[i]) {
			break
		}
		if kept[j] && (best < 0 || j < best) {
			best = j
		}
	}
	return best
}

func reverse(s string) string {
	b := []byte(s)
	slices.Reverse(b)
	return string(b)
}

// extend lays out strs that the pool does not hold yet after its bytes (DECISIONS 757): the declared prefix keeps every
// offset, the values' strings follow, sorted and suffix-shared among themselves; an empty prefix's placeholder byte goes.
func (p *Pool) extend(strs []string) {
	if len(p.at) == 0 {
		p.Bytes = nil
	}
	fresh := slices.DeleteFunc(slices.Clone(strs), func(s string) bool {
		_, held := p.at[s]
		return s == "" || held
	})
	slices.Sort(fresh)
	q := &Pool{at: map[string]uint64{}}
	q.shared(slices.Compact(fresh))
	base := count(len(p.Bytes))
	for s, at := range q.at { //canon:unordered each string's own offset, written once
		p.at[s] = base + at
	}
	p.Bytes = append(p.Bytes, q.Bytes...)
	if len(p.Bytes) == 0 {
		p.Bytes = []byte{0}
	}
}

// offset is where s lies; the empty string, never stored, at 0 (CL-16).
func (p *Pool) offset(s string) uint64 {
	return p.at[s]
}

// Offset is where s lies in the pool, and whether the pool holds it: a precomputed String result's place (CS-24,
// CL-15); the empty string, never stored, at 0.
func (p *Pool) Offset(s string) (uint64, bool) {
	at, ok := p.at[s]
	return at, ok || s == ""
}

// place sets each string cell of c to its offset and length in the pool (CL-16 (a)).
func (p *Pool) place(c *Column) {
	for i, x := range c.cells {
		c.cells[i].code, c.cells[i].length = p.offset(x.str), count(len(x.str))
	}
}

// poolStrings are every string p's C output reads: values' strings, table keys, enum and kind names and
// wires, branch names (CL-15).
func poolStrings(p *ir.Package, lay *Package) []string {
	var out []string
	for _, c := range lay.columns() {
		out = c.strings(out)
	}
	for _, t := range p.Types {
		out = typeStrings(t, out)
	}
	return out
}

// columns are every column of the package: its values', its id blocks' and its enums' tables.
func (lay *Package) columns() []*Column {
	var out []*Column
	for _, v := range slices.Concat(lay.Values, lay.Fns, lay.Consts) {
		out = append(out, valueColumns(v)...)
	}
	for _, b := range lay.IDs {
		out = append(out, b.Keys)
	}
	for _, e := range lay.Enums {
		out = append(out, e.Names, e.Wires)
	}
	return out
}

func typeStrings(t ir.Type, out []string) []string {
	add := func(ss ...string) {
		for _, s := range ss {
			if s != "" {
				out = append(out, s)
			}
		}
	}
	switch x := t.(type) {
	case *ir.Enum:
		for _, m := range x.Members {
			add(m.Name, m.Wire)
		}
	case *ir.Variant:
		for _, c := range x.Cases {
			add(c.Name, c.Wire)
		}
	case *ir.Dependent:
		for _, b := range x.Branches {
			add(b.Name)
		}
	}
	return out
}

// valueColumns are every column of v's segments and the masks CL-10 may put in place of a list's ends.
func valueColumns(v *Value) []*Column {
	var out []*Column
	for _, s := range v.Segments {
		out = append(out, s.Columns...)
	}
	return out
}

func (c *Column) strings(out []string) []string {
	if c.Kind != CellString {
		return out
	}
	for _, x := range c.cells {
		if x.present {
			out = append(out, x.str)
		}
	}
	return out
}
