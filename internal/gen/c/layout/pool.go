package clayout

import (
	"encoding/binary"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Pool is a package's one pool of strings (CL-15): Bytes is the array, never empty, with no terminator.
type Pool struct {
	Form  StringForm
	Bytes []byte
	at    map[string]uint64
}

// newPool lays out the unique strings of strs in form f: (a) kept strings sorted by bytes with every other
// string at the tail of its host (CL-15); (b) every string sorted by bytes, each after its length (CL-16 b).
func newPool(strs []string, f StringForm) *Pool {
	slices.Sort(strs)
	strs = slices.Compact(strs)
	p := &Pool{Form: f, at: map[string]uint64{}}
	if f == LengthPrefix {
		p.prefixed(strs)
	} else {
		p.shared(slices.DeleteFunc(strs, func(s string) bool { return s == "" }))
	}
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

// prefixed lays out sorted unique strs, each after its length as an unsigned LEB128 varint: one byte to 127,
// two to 16,383, three past that (CL-16 b).
func (p *Pool) prefixed(strs []string) {
	for _, s := range strs {
		p.at[s] = count(len(p.Bytes))
		p.Bytes = append(binary.AppendUvarint(p.Bytes, count(len(s))), s...)
	}
}

// offset is where s lies; the empty string of a length column, never stored, at 0.
func (p *Pool) offset(s string) uint64 {
	return p.at[s]
}

// poolStrings are every string p's C output reads: values' strings and table keys, enum names and wires,
// kind names and wires, branch names (CL-15).
func poolStrings(p *ir.Package, values []*Value) []string {
	var out []string
	for _, v := range values {
		for _, c := range valueColumns(v) {
			out = c.strings(out)
		}
	}
	for _, t := range p.Types {
		out = typeStrings(t, out)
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

// valueColumns are every column of v, its id keys last.
func valueColumns(v *Value) []*Column {
	var out []*Column
	for _, s := range v.Segments {
		out = append(out, s.Columns...)
	}
	if v.Keys != nil {
		out = append(out, v.Keys)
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
