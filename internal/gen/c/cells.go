package cgen

import (
	"fmt"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// cellsOf is a finite-parameter method's cells (CL-01, CL-09): its child segment, its cell count per row, the ordinal of its parameters in domain order (CODEGEN.md §5.10: row-major, the first parameter slowest) and the traps of a parameter no member holds.
type cellsOf struct {
	seg, d          int
	params, ordinal string
	checks          []string
}

// cells writes method fn's per-row reader pfx_<P>_<Fn>(v, row, params…) and its cells' reader <Fn>Cell(v, cells, params…), each reading cell row·D + ordinal (CS-11, CS-20); an enum or Bool parameter is built, any other is GEN-C-FNS's.
func (w *walker) cells(pl place, fn *ir.ExportFn, s site) error {
	cs, err := w.cellsOf(pl, fn, s)
	if err != nil {
		return err
	}
	q := w.g.pl.CellPosition(pl.name, fn)
	at := fmt.Sprintf(cellRowFormat, pl.idx(), cs.d, cs.ordinal)
	a := &accessor{name: w.g.pl.Stored(pl.name, fn), params: pl.params(w.vb.container) + cs.params}
	for _, c := range cs.checks {
		a.body.text(1, c)
	}
	if err := w.slot(a, &fn.Result, false, slotAt{site{seg: cs.seg}, at, q}); err != nil {
		return err
	}
	w.vb.add(a)
	cell := &accessor{name: w.g.pl.Stored(pl.name, fn) + cruntime.CCell, params: fmt.Sprintf(cellsParams, w.vb.container, cruntime.CParamCells) + cs.params}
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

// cellsOf finds fn's cells segment at s and renders its parameters' ordinal.
func (w *walker) cellsOf(pl place, fn *ir.ExportFn, s site) (cellsOf, error) {
	position := w.vb.lv.Segments[pl.seg].Position + qnameSep + s.path
	seg := slices.IndexFunc(w.vb.lv.Segments, func(x *clayout.Segment) bool { return x.Position == position })
	if seg < 0 || len(fn.Domains) != len(fn.Params) {
		return cellsOf{}, fmt.Errorf(fmtWrap, errMalformed, fn.Name)
	}
	cs := cellsOf{seg: seg, d: 1, ordinal: zeroRow}
	var params strings.Builder
	for i, p := range fn.Params {
		name := ir.CParamName(p.Name)
		typ, ord, err := w.paramOrdinal(p, name)
		if err != nil {
			return cellsOf{}, err
		}
		n := len(fn.Domains[i])
		fmt.Fprintf(&params, paramFormat, typ, name)
		if p.Type.Kind != types.Bool {
			cs.checks = append(cs.checks, fmt.Sprintf(paramCheckFormat, ord, n))
		}
		cs.d *= n
		cs.ordinal = fmt.Sprintf(ordinalStepFormat, cs.ordinal, n, ord)
	}
	cs.params = params.String()
	return cs, nil
}

// paramOrdinal is a parameter's C type and its ordinal in its domain (CODEGEN.md §5.10): an enum's declaration position, a Bool's 0 or 1.
func (w *walker) paramOrdinal(p *ir.Param, name string) (string, string, error) {
	switch p.Type.Kind {
	case types.Bool:
		return boolType, fmt.Sprintf(boolOrdinalFormat, name), nil
	case types.Enum:
		e, ok := p.Type.Named.(*ir.Enum)
		if !ok || e.Pkg != w.g.p.Name {
			return "", "", fmt.Errorf(fmtKind, ErrUnbuilt, p.Name, p.Type.Kind)
		}
		typ := w.g.plan(e).EnumName(e)
		if e.Codes != nil {
			return typ, fmt.Sprintf(castFormat, uint64Type, fmt.Sprintf(callFormat, w.g.pl.Helper(typ, cruntime.CToPosition), name)), nil
		}
		return typ, fmt.Sprintf(castFormat, uint64Type, paren(name)), nil
	default:
		return "", "", fmt.Errorf(fmtKind, ErrUnbuilt, p.Name, p.Type.Kind)
	}
}
