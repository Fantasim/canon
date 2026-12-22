package clayout

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// valueFinds are a value's own lookups by key (CL-17, CS-10): a keyed list's Find, and FindBy of each required
// @stable field of a table but a coded table's code field, which OrdinalOfCode finds (DECISIONS 737).
func valueFinds(v *ir.Value) []findPlan {
	if v.Type.KeyedBy != nil && v.Type.Kind == types.List {
		return []findPlan{{path: v.Type.KeyedBy.Name}}
	}
	if v.Type.Kind != types.Table || v.Type.Elem == nil {
		return nil
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		return nil
	}
	code, coded := ir.CodeField(v)
	var out []findPlan
	for i, f := range rec.Fields {
		if f.Stable && !f.Optional && (!coded || i != code) {
			out = append(out, findPlan{name: f.Name, path: f.Name})
		}
	}
	return out
}

// endColl ends an empty or absent collection where it begins, and its mask, if CL-10 may store one, at 0.
func endColl(s *slot, row int) {
	if !s.col.cells[row].present {
		s.col.cells[row] = codeCell(count(s.child.seg.Rows))
	}
	if m := s.col.mask; m != nil {
		m.cells = append(m.cells, make([]cell, max(0, row+1-len(m.cells)))...)
		if !m.cells[row].present {
			m.cells[row] = codeCell(0)
		}
	}
}

// maskOf is a bits list's mask, and whether its codes are strictly ascending, as CL-10 needs to store it.
func maskOf(en *ir.Enum, elems []value.Value) (uint64, bool) {
	mask, last := uint64(0), uint64(0)
	for _, x := range elems {
		m, ok := x.(*value.Member)
		if !ok || m.Index < 0 || m.Index >= len(en.Members) {
			return 0, false
		}
		code := codeBits(en, en.Members[m.Index].Code)
		if code <= last {
			return 0, false
		}
		mask, last = mask|code, code
	}
	return mask, true
}

// keysColumn is a table's id keys, in entry order (CL-18).
func keysColumn(rows []value.Value) *Column {
	c := &Column{Role: RoleKey, Kind: CellString, Elem: ElemString, Segment: -1}
	for _, x := range rows {
		if e, ok := x.(*value.Record); ok && e.Ident != nil {
			c.cells = append(c.cells, cell{present: true, str: e.Ident.Key.Text()})
		}
	}
	return c
}

// fnValue is a package fn as the value C stores, named <Fn>Result (CL-19, CS-24, CS-25): a lookup's cells as a
// list of its result in domain order; a precomputed result that is no scalar as a value of its own type, its
// natural rows (DECISIONS 737); nil for one C does not store.
func fnValue(fn *ir.ExportFn) *ir.Value {
	switch {
	case fn.Kind == ir.FnLookup && fn.Table != nil:
		return &ir.Value{Name: fn.Name + nameResult, Type: ir.TypeRef{Kind: types.List, Elem: &fn.Result}, V: &value.List{Elems: fn.Table.Cells}}
	case fn.Kind == ir.FnPrecomputed && fn.Value != nil && !scalar(&fn.Result):
		return &ir.Value{Name: fn.Name + nameResult, Type: fn.Result, V: fn.Value}
	}
	return nil
}

// constValue is a list or map constant as the value C stores, named by the constant (CS-08); nil for a constant C
// writes as a macro.
func constValue(c *ir.Const) *ir.Value {
	if c.Type.Kind != types.List && c.Type.Kind != types.Map {
		return nil
	}
	return &ir.Value{Name: c.Name, Type: c.Type, V: c.V}
}

// scalar reports a type of one leaf, optional or not: a constant, not a value (CS-08).
func scalar(t *ir.TypeRef) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		t = t.Elem
	}
	return slices.Contains(leafKinds, t.Kind)
}

// resultStrings are the strings C returns of p's precomputed scalar results, as pool offsets and lengths
// (CS-24, CL-15): a String or literal union result, and a ref result held by its string key; a none result
// holds none, and a value that does not fit its result type is refused.
func resultStrings(p *ir.Package, held *heldTables) ([]string, error) {
	w := &walker{p: p, held: held}
	var out []string
	for _, fn := range p.Fns {
		t, ok := storedScalar(fn)
		if _, none := fn.Value.(*value.None); !ok || none {
			continue
		}
		if _, _, byPosition := held.entries(t); byPosition {
			continue
		}
		c, err := w.code(t, fn.Value)
		if err != nil {
			return nil, fmt.Errorf(fmtWrap, fn.Name, err)
		}
		if c.str != "" {
			out = append(out, c.str)
		}
	}
	return out, nil
}

// storedScalar is the type of a precomputed scalar result C returns as a literal, its optional unwrapped.
func storedScalar(fn *ir.ExportFn) (*ir.TypeRef, bool) {
	t := &fn.Result
	if t.Kind == types.Optional && t.Elem != nil {
		t = t.Elem
	}
	return t, fn.Kind == ir.FnPrecomputed && fn.Value != nil && slices.Contains(leafKinds, t.Kind)
}
