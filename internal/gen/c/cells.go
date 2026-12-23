package cgen

import (
	"fmt"
	"math"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// cellsOf is a finite-parameter method's cells (CL-01, CL-09): its child segment, its cell count per row, and its
// parameters' ordinals (ordinals).
type cellsOf struct {
	seg, d int
	ordinals
}

// ordinals are a lookup's C parameters, its entry checks in parameter order and its cell's ordinal (§5.10; CS-25, CS-26).
type ordinals struct {
	params, args, ordinal string
	checks                []string
}

// cells writes method fn's per-row reader pfx_<P>_<Fn>(v, row, params…) and its cells' reader <Fn>Cell(v, cells, params…), each reading cell row·D + ordinal (CS-11, CS-20).
func (w *walker) cells(pl place, fn *ir.ExportFn, s site) error {
	cs, err := w.cellsOf(pl, fn, s)
	if err != nil {
		return err
	}
	q := w.g.pl.CellPosition(pl.name, fn)
	at := fmt.Sprintf(cellRowFormat, pl.idx(), cs.d, cs.ordinal)
	a := &accessor{name: w.g.pl.Stored(pl.name, fn), params: pl.params(w.vb.container) + cs.params}
	unreadParams(&a.body, fn, w.vb.lv.Segments[cs.seg])
	for _, c := range cs.checks {
		a.body.text(1, c)
	}
	if err := w.slot(a, &fn.Result, false, slotAt{site{seg: cs.seg}, at, q}); err != nil {
		return err
	}
	w.vb.add(a)
	cell := &accessor{name: w.g.pl.CellFn(pl.name, fn), params: fmt.Sprintf(cellsParams, w.vb.container, cruntime.CParamCells) + cs.params}
	unreadParams(&cell.body, fn, w.vb.lv.Segments[cs.seg])
	cell.body.text(1, fmt.Sprintf(cellsCheckFormat, cruntime.CParamCells, cs.d, w.vb.lv.Segments[cs.seg].Rows))
	for _, c := range cs.checks {
		cell.body.text(1, c)
	}
	if err := w.slot(cell, &fn.Result, false, slotAt{site{seg: cs.seg}, fmt.Sprintf(elemRowFormat, cruntime.CParamCells, cs.ordinal), q}); err != nil {
		return err
	}
	w.vb.add(cell)
	return w.nested(q, &fn.Result, site{seg: cs.seg})
}

// cellsOf finds fn's cells segment at s and renders its parameters' ordinal; a method's integer parameter is never
// finite (DECISIONS 529, 530), so one is a construct this generator does not write.
func (w *walker) cellsOf(pl place, fn *ir.ExportFn, s site) (cellsOf, error) {
	position := w.vb.lv.Segments[pl.seg].Position + qnameSep + s.path
	seg := slices.IndexFunc(w.vb.lv.Segments, func(x *clayout.Segment) bool { return x.Position == position })
	if seg < 0 || len(fn.Domains) != len(fn.Params) {
		return cellsOf{}, fmt.Errorf(fmtWrap, errMalformed, fn.Name)
	}
	os, err := w.ordinals(fn, false)
	if err != nil {
		return cellsOf{}, err
	}
	os.params = strings.TrimPrefix(os.params, voidParams)
	if os.params != "" {
		os.params = listSep + space + os.params
	}
	d := 1
	for _, dom := range fn.Domains {
		d *= len(dom)
	}
	return cellsOf{seg: seg, d: d, ordinals: os}, nil
}

// ordinals renders lookup fn's ordinals, an integer parameter only in a package-level lookup, pkg (CS-25, CS-26).
func (w *walker) ordinals(fn *ir.ExportFn, pkg bool) (ordinals, error) {
	if len(fn.Domains) != len(fn.Params) {
		return ordinals{}, fmt.Errorf(fmtWrap, errMalformed, fn.Name)
	}
	var params, args []string
	if pkg && slices.ContainsFunc(fn.Params, func(p *ir.Param) bool { return p.Type.Kind == types.Int }) {
		params, args = append(params, evParam), append(args, cruntime.CParamEval)
	}
	os := ordinals{ordinal: zeroRow}
	for i, p := range fn.Params {
		name, n := ir.CParamName(p.Name), len(fn.Domains[i])
		typ, ord, err := w.paramOrdinal(p, name, fn.Domains[i], pkg)
		if err != nil {
			return ordinals{}, err
		}
		params, args = append(params, fmt.Sprintf(valueParamFormat, typ, name)), append(args, name)
		os.checks = append(os.checks, paramChecks(p, name, ord, fn.Domains[i])...)
		os.ordinal = fmt.Sprintf(ordinalStepFormat, os.ordinal, n, ord)
	}
	os.params, os.args = voidParams, strings.Join(args, listSep+space)
	if len(params) > 0 {
		os.params = strings.Join(params, listSep+space)
	}
	return os, nil
}

// paramChecks are a parameter's entry checks, a trap past its last ordinal or with no member (§8a.9; CS-25, CS-26).
func paramChecks(p *ir.Param, name, ord string, dom []value.Value) []string {
	switch {
	case p.Type.Kind == types.Int:
		return intChecks(p, name, dom)
	case p.Type.Kind == types.Bool:
		return nil
	case len(dom) == 0:
		return []string{fmt.Sprintf(trapAlwaysFormat, name)}
	}
	return []string{fmt.Sprintf(paramCheckFormat, ord, len(dom)-1)}
}

// paramOrdinal is a parameter's C type and its ordinal in its domain (CODEGEN.md §5.10; CS-25, CS-26).
func (w *walker) paramOrdinal(p *ir.Param, name string, dom []value.Value, pkg bool) (string, string, error) {
	k := p.Type.Kind
	if k == types.Bool {
		return boolType, fmt.Sprintf(boolOrdinalFormat, name), nil
	}
	if k == types.Enum {
		return w.enumOrdinal(p, name)
	}
	if k == types.Ref {
		return w.refOrdinal(p, name, dom)
	}
	if k == types.Int && pkg {
		return intType(bits64, true), fmt.Sprintf(intOrdinalFormat, name, intMacro(bits64, true, intSpan(p, dom).lo)), nil
	}
	return "", "", fmt.Errorf(fmtKind, ErrUnbuilt, p.Name, k)
}

// enumOrdinal is an enum parameter's C type and declaration position (CS-25; DECISIONS 754 (3), 759 (4)).
func (w *walker) enumOrdinal(p *ir.Param, name string) (string, string, error) {
	e, ok := p.Type.Named.(*ir.Enum)
	if !ok {
		return "", "", fmt.Errorf(fmtKind, errMalformed, p.Name, p.Type.Kind)
	}
	pl := w.g.plan(e)
	typ := pl.EnumName(e)
	switch {
	case e.Codes == nil:
		return typ, fmt.Sprintf(castFormat, uint64Type, paren(name)), nil
	case e.Pkg == w.g.p.Name:
		return typ, fmt.Sprintf(castFormat, uint64Type, fmt.Sprintf(callFormat, pl.Helper(typ, cruntime.CToPosition), name)), nil
	}
	codes := make([]int64, len(e.Members))
	for i, m := range e.Members {
		codes[i] = m.Code
	}
	ord, err := w.codeOrdinal(pl.EnumOrdinalOfCode(e), e.QName(), name, codes, e.Codes)
	return typ, ord, err
}

// refOrdinal is a ref parameter's id and entry position; a key that is no id enum is unbuilt (CS-15, CS-25; DECISIONS 753 (1), 759 (4)).
func (w *walker) refOrdinal(p *ir.Param, name string, dom []value.Value) (string, string, error) {
	r, set := ir.RefLeaf(p.Type).Ref, ir.RefLeaf(p.Type).Coded
	typ, _, err := w.g.cType(p.Type)
	if err != nil {
		return "", "", err
	}
	rec, _ := r.Elem.(*ir.Record)
	if rec == nil || typ != w.g.planOf(r.Pkg).IDName(rec) {
		return "", "", fmt.Errorf(fmtKind, ErrUnbuilt, p.Name, p.Type.Kind)
	}
	switch {
	case set == nil:
		return typ, fmt.Sprintf(castFormat, uint64Type, paren(name)), nil
	case r.Pkg == w.g.p.Name:
		return typ, fmt.Sprintf(castFormat, uint64Type, fmt.Sprintf(callFormat, w.g.pl.Helper(typ, cruntime.CToPosition), name)), nil
	}
	codes := make([]int64, len(dom))
	for i, x := range dom {
		k, ok := x.(*value.Ref)
		at := -1
		if ok {
			at = slices.Index(set.Keys, k.Key.Text())
		}
		if at < 0 || at >= len(set.Codes) {
			return "", "", fmt.Errorf(fmtValue, errMalformed, p.Name, x)
		}
		codes[i] = set.Codes[at]
	}
	ord, err := w.codeOrdinal(w.g.planOf(r.Pkg).IDOrdinalOfCode(rec), r.Pkg+qnameSep+r.Value, name, codes, &ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed})
	return typ, ord, err
}

// codeOrdinal is the position of another package's code name holds, through this package's own copy of the domain's
// codes (DECISIONS 759 (4)).
func (w *walker) codeOrdinal(base, key, name string, codes []int64, codeType *ir.TypeRef) (string, error) {
	fn, err := w.g.foreignOrdinal(base, key, codes, codeType)
	return fmt.Sprintf(castFormat, uint64Type, fmt.Sprintf(callCastFormat, fn, passedType(codeType), name)), err
}

// span is an integer parameter's domain lo..=hi and its sized type's limits wlo..=whi.
type span struct {
	lo, hi, wlo, whi int64
}

// intSpan is an integer parameter's span, from its values, or its type and range when none is listed (DECISIONS 593).
func intSpan(p *ir.Param, dom []value.Value) span {
	wlo, whi, _ := types.Basic{K: types.Int, Bits: p.Type.Bits, Signed: p.Type.Signed}.Limits()
	if len(dom) > 0 {
		first, _ := dom[0].(*value.Int)
		last, _ := dom[len(dom)-1].(*value.Int)
		if first != nil && last != nil {
			return span{first.V, last.V, wlo, whi}
		}
	}
	s := span{wlo, whi, wlo, whi}
	if r := p.Type.Range; r != nil && r.HasLo {
		s.lo = max(s.lo, r.Lo.I)
	}
	if r := p.Type.Range; r != nil && r.HasHi {
		h := r.Hi.I
		if !r.HiIncluded {
			h--
		}
		s.hi = min(s.hi, h)
	}
	return s
}

// intChecks check an integer's sized type (E3201), then its range (E3204), a failure making it its lower bound (CS-26).
func intChecks(p *ir.Param, name string, dom []value.Value) []string {
	s := intSpan(p, dom)
	var out []string
	if c := outside(name, s.wlo, s.whi, math.MinInt64, math.MaxInt64); c != "" {
		out = append(out, fmt.Sprintf(faultFormat, c, widthFault, cruntime.CParamEval, name, intMacro(bits64, true, s.lo)))
	}
	if c := outside(name, s.lo, s.hi, s.wlo, s.whi); c != "" {
		out = append(out, fmt.Sprintf(faultFormat, c, rangeFault, cruntime.CParamEval, name, intMacro(bits64, true, s.lo)))
	}
	return out
}

// outside is the test that name lies outside lo..=hi, each side written only where it narrows from..=to; "" when neither does.
func outside(name string, lo, hi, from, to int64) string {
	var conds []string
	if lo > from {
		conds = append(conds, fmt.Sprintf(belowFormat, name, intMacro(bits64, true, lo)))
	}
	if hi < to {
		conds = append(conds, fmt.Sprintf(aboveFormat, name, intMacro(bits64, true, hi)))
	}
	return strings.Join(conds, orText)
}
