package clayout

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// LayoutRowMajor is Layout in CL-02's refused walk order, each generation's occurrences in the order met, for
// the measurement that fixed field-major (measure_test.go).
func LayoutRowMajor(p *ir.Package) (*Package, error) {
	return layout(p, nil, func([]*occurrence) {}, nil)
}

// LayoutForced is Layout with every column whose cells allow it in form f and coding c, every other one as
// the chooser takes it; a list's ends forced the same way by FormEnds or FormSparseEnds.
func LayoutForced(p *ir.Package, f Form, c Coding) (*Package, error) {
	return layout(p, nil, fieldMajor, &choice{f, c})
}

// ColumnCase is one column for the chooser alone: its cells (codes, or strings placed in a pool of their
// own), and the bitmaps its segment emitted before it, with their rank directories when Ranked.
type ColumnCase struct {
	Kind    CellKind
	Elem    Elem
	Signed  bool
	NoDict  bool
	Present []bool
	Codes   []uint64
	Strs    []string
	Before  [][]uint64
	Ranked  bool
	Force   *[2]uint8
}

// Choose is the column the chooser writes for cc, and the pool its strings lie in.
func Choose(cc ColumnCase) (*Column, *Pool) {
	c := &Column{Path: "c", Kind: cc.Kind, Elem: cc.Elem, Segment: -1, signed: cc.Signed, noDict: cc.NoDict}
	for i, p := range cc.Present {
		x := cell{present: p}
		if i < len(cc.Codes) {
			x.code = cc.Codes[i]
		}
		if i < len(cc.Strs) {
			x.str = cc.Strs[i]
		}
		c.cells = append(c.cells, x)
	}
	pool := newPool(slices.Clone(cc.Strs))
	sh := &shared{}
	for _, b := range cc.Before {
		if m := sh.emit(b, "before"); cc.Ranked {
			m.rank = "before-rank"
		}
	}
	e := &encoder{pool: pool}
	if cc.Force != nil {
		e.force = &choice{Form(cc.Force[0]), Coding(cc.Force[1])}
	}
	if c.Elem == ElemEnds {
		c.Role = RoleEnds
		e.list(&Value{}, "t", c, sh)
		return c, pool
	}
	e.column("t", c, sh)
	return c, pool
}

// CodeIndexOf is CL-17's code-to-position of codes in position order, the table's other bytes others.
func CodeIndexOf(codes []int64, signed bool, others uint64) *Lookup {
	c := codeColumn(codes, signed)
	return codeIndex(columnKeys(c), c.flip(), others, "t")
}

// IntIndexOf is CL-17's lookup by integer of keys in position order.
func IntIndexOf(keys []int64, signed bool) *Lookup {
	c := codeColumn(keys, signed)
	return intIndex(columnKeys(c), c.flip(), "", "t")
}

// PoolBytes is the size of the pool that holds strs alone (CL-15).
func PoolBytes(strs []string) int { return len(newPool(slices.Clone(strs)).Bytes) }

// PoolOffset is where s lies in p.
func PoolOffset(p *Pool, s string) uint64 { return p.offset(s) }

// ByValueCycle is a class of p on a cycle of the class graph's by-value edges (a variant to its cases, a
// required field held directly), which C++'s closes refuses, or "" for none.
func ByValueCycle(p *ir.Package) string {
	g := newGraph(p)
	state := map[any]int{}
	var visit func(c any) bool
	visit = func(c any) bool {
		state[c] = 1
		for _, d := range byValue(c) {
			if state[d] == 1 || state[d] == 0 && visit(d) {
				return true
			}
		}
		state[c] = 2
		return false
	}
	for _, c := range g.own {
		if state[c] == 0 && visit(c) {
			return g.names[c]
		}
	}
	return ""
}

func byValue(c any) []any {
	if v, ok := c.(*ir.Variant); ok {
		return casesWithFields(v)
	}
	var out []any
	for _, f := range classFields(c) {
		if !f.Optional && (f.Type.Kind == types.Record || f.Type.Kind == types.Variant) && f.Type.Named != nil {
			out = append(out, f.Type.Named)
		}
	}
	return out
}
