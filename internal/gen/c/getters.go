package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/optional_get.txt
	optionalGetText string
	//go:embed text/required_get.txt
	requiredGetText string
)

// got is a value an accessor returns (CS-11-CS-15): its C type, the lines that build it, the expression returned, its presence ("" when every cell holds one, "false" when none does), and the lines writing *out's zero.
type got struct {
	ret, expr, present string
	setup, zero        []string
}

// slotAt is where a slot's value is: its cells' site, its row index, and the position q a record, variant or collection takes.
type slotAt struct {
	s      site
	idx, q string
}

// slot writes accessor a's body: the value of type t (opt its outer ?) at at (CS-11-CS-14). A required value is
// returned; an optional one is written through a bool and its out parameter, *out zero when absent (C7).
func (w *walker) slot(a *accessor, t *ir.TypeRef, opt bool, at slotAt) error {
	v, err := w.slotValue(a, t, at.s, at.idx, at.q)
	if err != nil {
		return err
	}
	w.result(a, v, opt || t.Kind == types.Optional)
	return nil
}

// result writes a's result and body from v: returned when required, through a bool and *out when optional (C7).
func (w *walker) result(a *accessor, v got, opt bool) {
	a.ret = v.ret
	if opt {
		a.ret = boolType
		a.params = fmt.Sprintf(outParam, a.params, v.ret)
	}
	w.finish(a, v, opt)
}

// defineValue is the define value of the ref at s, row idx, from the column clayout lays out beside its key, as int64_t
// (CS-15, CS-20; DECISIONS 750 (6)).
func (w *walker) defineValue(a *accessor, s site, idx string) (got, error) {
	col, err := w.column(s, clayout.RoleDefine)
	if err != nil {
		return got{}, err
	}
	cr, err := w.cell(a, col, idx)
	if err != nil {
		return got{}, err
	}
	return w.leaf(&ir.TypeRef{Kind: types.Int}, col, cr)
}

// defineGetter writes a define value's accessor a (Get<F>Value, Get<F>As<B>Value, AtValue): the value at at, after a's
// lines so far; bool + out when opt (CS-13, CS-14, CS-15).
func (w *walker) defineGetter(a *accessor, at slotAt, opt bool) error {
	v, err := w.defineValue(a, at.s, at.idx)
	if err != nil {
		return err
	}
	w.result(a, v, opt)
	w.vb.add(a)
	return nil
}

// finish writes a's body from v: required, its setup and its return; optional, through *out.
func (w *walker) finish(a *accessor, v got, opt bool) {
	if !opt {
		a.body.write(fmt.Sprintf(requiredGetText, lines(v.setup, 1), v.expr))
		return
	}
	present := v.present
	if present == "" {
		present = trueText
	}
	a.body.write(fmt.Sprintf(optionalGetText, present, lines(v.setup, nestedDepth), v.expr, lines(v.zero, 1)))
}

// lines are ls, one per line at depth.
func lines(ls []string, depth int) string {
	var b writer
	for _, l := range ls {
		b.text(depth, l)
	}
	return b.String()
}

// slotValue is the value of type t at s: a recursive class's row in its segment, a record's or variant's row at q, a collection's handle, a leaf.
func (w *walker) slotValue(a *accessor, t *ir.TypeRef, s site, idx, q string) (got, error) {
	t = bare(t)
	c := classOf(t)
	switch {
	case c != nil && w.recursive(c):
		return w.rowValue(a, c, s, idx)
	case c != nil:
		return w.flatValue(a, t, s, idx, q)
	case containedKinds[t.Kind]:
		return w.handleValue(a, t, s, idx)
	}
	col := w.find(s, clayout.RoleValue)
	if col == nil {
		col = w.codeColumn(s)
	}
	if col == nil {
		return got{}, fmt.Errorf(fmtColumn, errMalformed, s.path, clayout.RoleValue)
	}
	cr, err := readCell(&reading{b: w.vb.block, col: col, at: idx, inline: w.vb.header(a), codeTable: w.codeTable(t)})
	if err != nil {
		return got{}, err
	}
	return w.leaf(t, col, cr)
}

// codeColumn is the code table a coded table's code field reads at the row (CL-03, CL-18): the root's code field has no column.
func (w *walker) codeColumn(s site) *clayout.Column {
	ids := w.vb.lv.IDs
	code, coded := ir.CodeField(w.vb.iv)
	if ids == nil || !coded || s.seg != 0 || w.vb.lv.Segments[0].Class != "" {
		return nil
	}
	if rec, ok := w.vb.iv.Type.Elem.Named.(*ir.Record); ok && rec.Fields[code].Name == s.path {
		return ids.Codes
	}
	return nil
}

// rowValue is an occurrence of recursive class c: the row its row-index column holds in c's segment (CL-02, CS-17).
func (w *walker) rowValue(a *accessor, c ir.Type, s site, idx string) (got, error) {
	col, err := w.column(s, clayout.RoleRow)
	if err != nil {
		return got{}, err
	}
	cr, err := w.cell(a, col, idx)
	if err != nil {
		return got{}, err
	}
	if c == w.rootClass {
		return recGot(cr.vals[0], cr.present), nil
	}
	row := w.g.pl.Row(w.g.pl.SegmentPosition(w.root, &w.vb.iv.Type, c))
	return rowGot(row, cr.vals[0], cr.present), nil
}

// recGot is an occurrence of a record or variant value's own recursive class: a canon_rec of its segment's row, read by
// the root's ReadRec (CS-17; DECISIONS 750 (4)).
func recGot(at, present string) got {
	e := cruntime.CLocalEl
	return got{
		ret: recType, expr: e, present: present,
		setup: []string{fmt.Sprintf(declFormat, recType, e), fmt.Sprintf(nullFormat, e), fmt.Sprintf(handleAtSetFormat, e, at)},
		zero:  []string{fmt.Sprintf(recZeroFormat, cruntime.CParamOut)},
	}
}

// flatValue is a record or variant flattened into the row: the same index at q; an optional record's presence column, an optional variant's kind cell (CS-12, CS-13; DECISIONS 735 (3)).
func (w *walker) flatValue(a *accessor, t *ir.TypeRef, s site, idx, q string) (got, error) {
	role := clayout.RolePresence
	if t.Kind == types.Variant {
		role = clayout.RoleKind
	}
	present := ""
	if col := w.find(s, role); col != nil {
		cr, err := w.cell(a, col, idx)
		if err != nil {
			return got{}, err
		}
		present = cr.present
		if role == clayout.RolePresence {
			present = presentAnd(cr.present, fmt.Sprintf(nonZeroFormat, cr.vals[0]))
		}
	}
	return rowGot(w.g.pl.Row(q), idx, present), nil
}

// presentAnd is a cell's presence and its value's test.
func presentAnd(present, test string) string {
	switch present {
	case "":
		return test
	case falseText:
		return falseText
	}
	return fmt.Sprintf(andFormat, present, test)
}

// rowGot is a row handle of type row at index at (CS-06).
func rowGot(row, at, present string) got {
	return got{
		ret: row, expr: cruntime.CLocalRow, present: present,
		setup: []string{fmt.Sprintf(declFormat, row, cruntime.CLocalRow), fmt.Sprintf(rowSetFormat, cruntime.CLocalRow, at)},
		zero:  []string{fmt.Sprintf(rowZeroFormat, cruntime.CParamOut)},
	}
}

// handleValue is a collection's handle (CS-14): its begin and count from its ends (CL-09), or a mask's row and its count (CL-10); an optional one's presence column.
func (w *walker) handleValue(a *accessor, t *ir.TypeRef, s site, idx string) (got, error) {
	typ := listType
	if t.Kind == types.Map || t.Kind == types.DepMap {
		typ = mapType
	}
	v := got{ret: typ, expr: cruntime.CLocalEl, zero: handleZero(cruntime.CParamOut)}
	if col := w.find(s, clayout.RolePresence); col != nil {
		cr, err := w.cell(a, col, idx)
		if err != nil {
			return got{}, err
		}
		v.present = presentAnd(cr.present, fmt.Sprintf(nonZeroFormat, cr.vals[0]))
	}
	at, n, err := w.span(a, s, idx)
	e := cruntime.CLocalEl
	v.setup = []string{fmt.Sprintf(declFormat, typ, e), fmt.Sprintf(nullFormat, e), fmt.Sprintf(handleAtSetFormat, e, at), fmt.Sprintf(handleNSetFormat, e, n)}
	return v, err
}

// span is a collection's at_ and n_ at s, row idx: its begin and its count, or a mask's row and its population count.
func (w *walker) span(a *accessor, s site, idx string) (string, string, error) {
	if m := w.find(s, clayout.RoleMask); m != nil {
		cr, err := w.cell(a, m, idx)
		if err != nil {
			return "", "", err
		}
		return idx, cr.vals[0], nil
	}
	ends, err := w.column(s, clayout.RoleEnds)
	if err != nil {
		return "", "", err
	}
	if ends.Form == clayout.FormEmpty {
		return zeroValue, zeroValue, nil
	}
	cr, err := w.cell(a, ends, idx)
	if err != nil {
		return "", "", err
	}
	return cr.vals[0], fmt.Sprintf(subFormat, cr.vals[1], cr.vals[0]), nil
}

// handleZero writes an empty handle into *name (C7).
func handleZero(name string) []string {
	return []string{fmt.Sprintf(handleZeroFormat, name)}
}

// leaf is a leaf cell's value as its getter's C type (CS-07, CS-08, CS-15): a Bool, an integer or a Duration, a float, a string from the pool, an enum, a kind, a ref's id or key.
func (w *walker) leaf(t *ir.TypeRef, col *clayout.Column, cr cellRead) (got, error) {
	ret, _, err := w.g.cType(*t)
	if err != nil {
		return got{}, err
	}
	v := got{ret: ret, present: cr.present, zero: []string{fmt.Sprintf(zeroOutFormat, cruntime.CParamOut, w.zero(ret))}}
	if t.Kind == types.Float && width(*t) == bits64 && col.Elem == clayout.ElemFloat32 {
		v.expr = fmt.Sprintf(widenFloatFormat, cr.vals[0]) // canon_c.h widens by bits alone (DECISIONS 750 (5))
		return v, nil
	}
	v.expr, err = w.convert(t, ret, col, cr.vals)
	return v, err
}

// convert is a cell's values as a value of C type ret (CS-07).
func (w *walker) convert(t *ir.TypeRef, ret string, col *clayout.Column, vals []string) (string, error) {
	if col.Kind == clayout.CellString {
		if t.Kind == types.Ref && ret != strType || len(vals) < stringCells {
			return "", fmt.Errorf(fmtColumn, errMalformed, col.Path, col.Role)
		}
		return fmt.Sprintf(strFormat, w.g.pl.Pool(), vals[0], vals[1]), nil
	}
	x := vals[0]
	switch t.Kind {
	case types.Bool:
		return fmt.Sprintf(nonZeroFormat, x), nil
	case types.Float:
		return x, nil // leaf widens a binary32-stored Float (DECISIONS 750 (5)); no other reader holds a Float
	case types.Enum:
		return w.enumValue(t, ret, col, x)
	case types.Ref:
		return w.refValue(t, ret, col, x)
	default:
		return fmt.Sprintf(castFormat, ret, paren(x)), nil
	}
}

// enumValue is an enum's value from its declaration position (CL-04): the position, or a @codes enum's code its column's
// composed step read from the enum's code table (DECISIONS 751 (4)).
func (w *walker) enumValue(t *ir.TypeRef, ret string, col *clayout.Column, x string) (string, error) {
	e, ok := t.Named.(*ir.Enum)
	if !ok || e.Codes == nil {
		return fmt.Sprintf(castFormat, ret, paren(x)), nil
	}
	if e.Pkg != w.g.p.Name { // its owner's Member reads its code table (CS-08, CS-16)
		return fmt.Sprintf(callFormat, w.g.plan(e).Helper(ret, cruntime.CMember), fmt.Sprintf(castFormat, sizeType, paren(x))), nil
	}
	if col.Elem != clayout.ElemCodedRef {
		return "", fmt.Errorf(fmtColumn, errMalformed, col.Path, col.Role)
	}
	return fmt.Sprintf(doubleCastFormat, ret, intType(width(*e.Codes), e.Codes.Signed), paren(x)), nil
}

// refValue is a ref's value (CS-15): the target's id at an entry position, a coded id's code from its code table, else its key.
func (w *walker) refValue(t *ir.TypeRef, ret string, col *clayout.Column, x string) (string, error) {
	if col.Entries == nil {
		kt := w.refKey(t)
		if kt == nil {
			return "", fmt.Errorf(fmtColumn, errMalformed, col.Path, col.Role)
		}
		return w.convert(kt, ret, col, []string{x})
	}
	target := w.refTarget(t)
	if target == nil || target.Type.Coded == nil {
		return fmt.Sprintf(castFormat, ret, paren(x)), nil
	}
	set := target.Type.Coded
	if col.Elem != clayout.ElemCodedRef {
		ids, err := w.g.idLayout(target)
		if err != nil {
			return "", err
		}
		cr, err := readCell(&reading{b: w.vb.block, col: ids.Codes, at: x, inline: w.vb.inline})
		if err != nil {
			return "", err
		}
		x = cr.vals[0]
	}
	return fmt.Sprintf(doubleCastFormat, ret, intType(width(ir.TypeRef{Bits: set.Bits}), set.Signed), paren(x)), nil
}

// refTarget is the table or keyed list a ref of this package names, nil for another target.
func (w *walker) refTarget(t *ir.TypeRef) *ir.Value {
	r := ir.RefLeaf(*t).Ref
	if r == nil || r.Pkg != w.g.p.Name || r.Coll != types.CollLet || len(r.Path) > 0 {
		return nil
	}
	i := slices.IndexFunc(w.g.p.Values, func(v *ir.Value) bool { return v.Name == r.Value })
	if i < 0 {
		return nil
	}
	return w.g.p.Values[i]
}

// refKey is the key type of a ref held by its key: a keyed list's key field's (CS-15); nil for a string key, held as a pool string.
func (w *walker) refKey(t *ir.TypeRef) *ir.TypeRef {
	r := ir.RefLeaf(*t).Ref
	if r == nil {
		return nil
	}
	i := slices.IndexFunc(w.g.p.Values, func(v *ir.Value) bool { return v.Name == r.Value })
	if i < 0 || w.g.p.Values[i].Type.KeyedBy == nil || w.g.p.Values[i].Type.Elem == nil {
		return nil
	}
	rec, ok := w.g.p.Values[i].Type.Elem.Named.(*ir.Record)
	if !ok {
		return nil
	}
	k := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == w.g.p.Values[i].Type.KeyedBy.Name })
	if k < 0 {
		return nil
	}
	return &rec.Fields[k].Type
}

// zero is the value an absent leaf of C type ret writes into *out (CS-11): false, an empty string at the pool's start
// (L6), else the type's 0.
func (w *walker) zero(ret string) string {
	switch ret {
	case strType:
		return fmt.Sprintf(strFormat, w.g.pl.Pool(), zeroValue, zeroValue)
	case boolType:
		return falseText
	}
	return fmt.Sprintf(castFormat, ret, zeroText)
}

// returned is the line returning x.
func returned(x string) string { return fmt.Sprintf(requiredGetText, "", x) }

// countText is a count as an unsigned C literal.
func countText(n int) string { return strconv.Itoa(n) + lowerUnsigned }

// codeTable is the code table a coded column reads (CL-18): a ref into a coded table's, its id block's codes; a @codes
// enum's, its enum table's codes (DECISIONS 751 (4)); nil for any other type.
func (w *walker) codeTable(t *ir.TypeRef) *clayout.Array {
	if e, ok := t.Named.(*ir.Enum); ok && t.Kind == types.Enum && e.Codes != nil {
		le, err := w.g.enumLayout(e.QName())
		if err != nil || le.Codes == nil || len(le.Codes.Arrays) == 0 {
			return nil
		}
		return le.Codes.Arrays[0]
	}
	if t.Kind != types.Ref {
		return nil
	}
	if r := ir.RefLeaf(*t).Ref; r != nil && r.Pkg != w.g.p.Name && ir.RefLeaf(*t).Coded != nil && w.g.err == nil {
		// CL-04 holds it by entry position, but CS-16 lets Q address no object of P and P's header gives no
		// position-to-code reader (CS-04's pfx_d_<Id>At is not built): refused (reported gap).
		w.g.err = fmt.Errorf(fmtForeign, ErrUnbuilt, r.Value, r.Pkg+qnameSep+r.Value, r.Pkg)
	}
	target := w.refTarget(t)
	if target == nil || target.Type.Coded == nil {
		return nil
	}
	ids, err := w.g.idLayout(target)
	if err != nil || ids.Codes == nil || len(ids.Codes.Arrays) == 0 {
		return nil
	}
	return ids.Codes.Arrays[0]
}
