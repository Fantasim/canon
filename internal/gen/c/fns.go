package cgen

import (
	"fmt"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// fn writes package fn fn: a precomputed result or a lookup; a translated one is refused at stage E first (CS-24-CS-27).
func (g *gen) fn(fn *ir.ExportFn) error {
	r := ir.FnResult(fn)
	switch {
	case fn.Kind == ir.FnPrecomputed && r != nil:
		return g.value(r, g.pl.ResultPosition(fn), g.pl.ResultContainer(fn), g.pl.ResultAcquire(fn))
	case fn.Kind == ir.FnPrecomputed:
		return g.precomputed(fn)
	case fn.Kind == ir.FnLookup && r != nil:
		root, cells := g.pl.ResultPosition(fn), *r
		cells.Doc = fn.Doc // the block's doc is the lookup's
		return g.valueWith(&cells, root, g.pl.ResultContainer(fn), g.pl.ResultAcquire(fn), func(w *walker) error { return w.lookup(fn, root) })
	case fn.Kind == ir.FnLookup:
		return g.scalarLookup(fn)
	}
	return fmt.Errorf(fmtKind, ErrUnbuilt, fn.Name, fn.Result.Kind)
}

// bareBlock opens the block of an accessor without a container, owner its name: no stamp object, its functions defined
// under stamped names when out of line, its stamp hashing its header with the type blocks it names (CS-04 rules 2, 4).
func (g *gen) bareBlock(owner string, lv *clayout.Value, iv *ir.Value, inline bool) *vblock {
	b := &block{owner: owner, byName: map[string]*cArray{}, global: g.globalRef, value: &valueStamp{}}
	return &vblock{block: b, g: g, lv: lv, iv: iv, inline: inline}
}

// closeBare closes a block without a container: its header redeclares the other packages' stamp objects its functions
// read, then its prototypes, wrappers and inline functions (CS-04 rule 4).
func (g *gen) closeBare(vb *vblock) {
	externs, _ := g.stampReads(vb.protos.String() + vb.defs.String())
	vb.h.write(externs)
	vb.inl.write(vb.protos.String())
	vb.inl.write(vb.defs.String())
	g.close(vb.block)
}

// addBare writes an accessor without a container (CS-04 rule 4, "Inline functions without a container"): inline in the
// header, after a volatile read of each other package's type stamp object it names; else defined in .gen.c under its
// stamped name, behind a static inline wrapper of its public name that makes those reads.
func (vb *vblock) addBare(a *accessor) {
	_, reads := vb.g.stampReads(fmt.Sprintf(prototypeFormat, a.ret, a.name, a.params) + a.body.String())
	if vb.header(a) {
		vb.defs.write(fmt.Sprintf(inlineFnFormat, a.ret, a.name, a.params, reads+a.body.String()))
		return
	}
	stamped := vb.g.stamped(vb.block, a.name)
	vb.protos.line(0, prototypeFormat, a.ret, stamped, a.params)
	vb.protos.write(wrapper{a.ret, a.name, a.params, stamped, a.args}.text(reads))
	vb.c.blank()
	vb.c.write(fmt.Sprintf(definedFnFormat, a.ret, stamped, a.params, a.body.String()))
}

// precomputed writes a precomputed scalar, String, enum or id result's R pfx_<Fn>(void), an optional one's
// bool pfx_<Fn>(T *out), defined in .gen.c behind its stamped wrapper and returning the literal the build computed
// (CS-24; DECISIONS 750 (3)).
func (g *gen) precomputed(fn *ir.ExportFn) error {
	vb := g.bareBlock(g.pl.FnName(fn), nil, nil, false)
	w := &walker{g: g, vb: vb}
	v, err := w.resultLiteral(fn)
	if err != nil {
		return err
	}
	a := &accessor{name: g.pl.FnName(fn), params: voidParams, bare: true}
	if fn.Result.Kind == types.Optional {
		a.params = ""
		w.result(a, v, true)
		a.params = strings.TrimPrefix(a.params, listSep+space)
	} else {
		w.result(a, v, false)
	}
	vb.h.doc(0, fn.Doc)
	vb.add(a)
	g.closeBare(vb)
	return nil
}

// scalarLookup writes a lookup whose result is a scalar, String, enum or id (CS-25, CS-26): inline in an inline header,
// reading its stamped cells column at the parameters' ordinal; defined in .gen.c behind its stamped wrapper when the
// cells are in the constant form or the header is stable (CS-04, CS-05).
func (g *gen) scalarLookup(fn *ir.ExportFn) error {
	lv, err := g.layValue(fn.Name + cruntime.CResult)
	if err != nil {
		return err
	}
	cells := &ir.Value{Name: lv.Name, Type: ir.TypeRef{Kind: types.List, Elem: &fn.Result}}
	vb := g.bareBlock(g.pl.FnName(fn), lv, cells, g.e.CHeader == ir.CHeaderInline)
	if err := g.ownValue(vb); err != nil {
		return err
	}
	vb.h.doc(0, fn.Doc)
	w := &walker{g: g, vb: vb, segs: map[ir.Type]bool{}}
	if err := w.lookupFn(fn, ""); err != nil {
		return err
	}
	g.closeBare(vb)
	return nil
}

// lookup writes a structured lookup's result position <Fn>Result, whose rows are its cells (CL-19), then the lookup
// returning its cell's row or collection handle (CS-25; DECISIONS 747 (4)).
func (w *walker) lookup(fn *ir.ExportFn, root string) error {
	if err := w.nested(root, &fn.Result, site{}); err != nil {
		return err
	}
	return w.lookupFn(fn, root)
}

// lookupFn writes lookup fn: its entry checks, then its cell at the parameters' ordinal (CS-25, CS-26); out of line when
// its cells are in the constant form (CS-04's sweep). A record or variant result's row reads no cell, so it stays inline.
func (w *walker) lookupFn(fn *ir.ExportFn, root string) error {
	ps, err := w.ordinals(fn, true)
	if err != nil {
		return err
	}
	a := &accessor{name: w.g.pl.FnName(fn), params: ps.params, args: ps.args, bare: true, outOfLine: constantCells(w.vb.lv.Segments[0])}
	unreadParams(&a.body, fn, w.vb.lv.Segments[0])
	for _, c := range ps.checks {
		a.body.text(1, c)
	}
	if err := w.slot(a, &fn.Result, false, slotAt{site{}, ps.ordinal, root}); err != nil {
		return err
	}
	w.vb.add(a)
	return nil
}

// unreadParams casts to void lookup fn's Bool parameters where its cells, the rows of s, are in the constant form: no cell reads its ordinal, and a Bool has no entry check (CS-20, CS-25).
func unreadParams(b *writer, fn *ir.ExportFn, s *clayout.Segment) {
	if !constantCells(s) {
		return
	}
	for _, p := range fn.Params {
		if p.Type.Kind == types.Bool {
			b.line(1, voidFormat, ir.CParamName(p.Name))
		}
	}
}

// constantCells reports a lookup whose cells, at the root of segment s, are in the constant form: every leaf
// column constant, every list empty, and no class row (CS-25, CL-06, CL-09).
func constantCells(s *clayout.Segment) bool {
	found := false
	for _, c := range s.Columns {
		if c.Path != "" {
			continue
		}
		if c.Role != clayout.RoleValue && c.Role != clayout.RoleEnds && c.Role != clayout.RolePresence || !constantForms[c.Form] {
			return false
		}
		found = true
	}
	return found
}
