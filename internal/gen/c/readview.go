package cgen

import (
	_ "embed"
	"fmt"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

//go:embed text/read_case.txt
var readCaseText string

// filling is one view being filled by Read (CS-22): the lvalue of the view ("out->", a case's "out->as.<c>."), the position whose getters it calls and their arguments, the class's qualified name, and the next presence bit.
type filling struct {
	target, args, qname string
	pl                  place
	bit, depth          int
}

// read writes position pl's Read (CS-22): it fills the view of class c, every member, absent ones as zero, defined in .gen.c; a class with no view has none.
func (w *walker) read(pl place, c ir.Type) error {
	r, isRecord := c.(*ir.Record)
	if isRecord && w.g.viewless(class{r, r.QName(), r.Doc, r.Fields, r.Methods}) {
		return nil
	}
	view := w.g.pl.ViewName(c)
	a := &accessor{ret: voidType, name: w.g.pl.Accessor(pl.name, cruntime.CRead), params: fmt.Sprintf(outParam, pl.params(w.vb.container), view), outOfLine: true}
	f := &filling{target: cruntime.CParamOut + arrow, args: pl.args(), qname: c.QName(), pl: pl, depth: 1}
	var err error
	if isRecord {
		w.zeroHas(a, f, r.Fields, r.Methods)
		err = w.fill(a, f, r.Fields, r.Methods)
	} else {
		err = w.fillVariant(a, f, c.(*ir.Variant))
	}
	if err != nil {
		return err
	}
	w.vb.add(a)
	return nil
}

// readRec writes position pl's ReadRec: the view of the row a canon_rec holds, trapping past the segment (CS-17).
func (w *walker) readRec(pl place, c ir.Type) error {
	if r, ok := c.(*ir.Record); ok && w.g.viewless(class{r, r.QName(), r.Doc, r.Fields, r.Methods}) {
		return nil
	}
	a := &accessor{ret: voidType, name: w.g.pl.Accessor(pl.name, cruntime.CReadRec), params: fmt.Sprintf(readRecParams, w.vb.container, w.g.pl.ViewName(c))}
	a.body.write(fmt.Sprintf(readRecText, pl.row, w.vb.lv.Segments[pl.seg].Rows, w.g.pl.Accessor(pl.name, cruntime.CRead)))
	w.vb.add(a)
	return nil
}

// fillVariant fills a variant's view: its kind, then the case that holds, through the case's getters at its row (CS-13, CS-20).
func (w *walker) fillVariant(a *accessor, f *filling, x *ir.Variant) error {
	kind := f.target + cruntime.CMemberKind
	a.body.line(1, assignFormat, kind, fmt.Sprintf(callFormat, w.g.pl.Accessor(f.pl.name, cruntime.CGetKind), f.args))
	for _, c := range x.Cases {
		cc := class{c, x.QName() + qnameSep + c.Name, c.Doc, c.Fields, c.Methods}
		if len(c.Fields) == 0 || w.g.viewless(cc) {
			continue
		}
		q := place{name: w.g.pl.CasePosition(f.pl.name, c)}
		q.row = w.g.pl.Row(q.name)
		inner := &accessor{}
		cf := &filling{target: fmt.Sprintf(caseTargetFormat, f.target, cruntime.CMemberAs, w.g.pl.ViewCaseMember(c)), args: caseArgs, qname: cc.qname, pl: q, depth: nestedDepth}
		w.zeroHas(inner, cf, c.Fields, c.Methods)
		if err := w.fill(inner, cf, c.Fields, c.Methods); err != nil {
			return err
		}
		a.body.write(fmt.Sprintf(readCaseText, kind, w.g.pl.KindMember(x, c), q.row, f.pl.idx(), inner.body.String()))
	}
	return nil
}

// fill fills a record's or case's view members: each field's, then each stored result's, an optional one's presence bit in declaration order (CS-20, CS-21; DECISIONS 747 (7), 748 (3)).
func (w *walker) fill(a *accessor, f *filling, fields []*ir.Field, fns []*ir.ExportFn) error {
	for _, fd := range fields {
		if fd.Input != nil || fd.Type.Kind == types.Never {
			continue
		}
		if err := w.fillField(a, f, fd); err != nil {
			return err
		}
	}
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated || neverStored(fn) {
			continue
		}
		if err := w.fillStored(a, f, fn); err != nil {
			return err
		}
	}
	return nil
}

// viewFill is one view member Read fills (CS-20, CS-21): its type, its getter and lvalue, the position a nested class
// reads, whether it is a cut held as a canon_rec or a field with no member, and its presence bit (-1 when required).
type viewFill struct {
	t               *ir.TypeRef
	getter, lv, q   string
	cut, memberless bool
	bit             int
}

// fillField fills field fd's member, through its getter.
func (w *walker) fillField(a *accessor, f *filling, fd *ir.Field) error {
	m := viewFill{t: &fd.Type, getter: w.g.pl.Getter(f.pl.name, fd, ""), lv: f.target + w.g.pl.ViewMember(fd), bit: -1}
	m.q, m.cut, m.memberless = w.g.pl.FieldPosition(f.pl.name, fd), w.cutClass(f.qname, fd), w.g.memberless(f.qname, fd)
	if !fd.Optional {
		if m.memberless {
			return nil
		}
		w.fillValue(a, f, m)
		return nil
	}
	m.bit = f.bit
	f.bit++
	return w.fillOptional(a, f, m)
}

// fillStored fills stored result fn's member: a finite method's cells as a handle (CS-20), else as a field's.
func (w *walker) fillStored(a *accessor, f *filling, fn *ir.ExportFn) error {
	m := viewFill{t: &fn.Result, getter: w.g.pl.Stored(f.pl.name, fn), lv: f.target + w.g.pl.ViewResultMember(fn), q: w.g.pl.StoredPosition(f.pl.name, fn), bit: -1}
	if len(fn.Params) > 0 {
		d := 1
		for _, dom := range fn.Domains {
			d *= len(dom)
		}
		a.body.line(f.depth, nullFormat, m.lv)
		a.body.line(f.depth, cellsAtFormat, m.lv, f.pl.idx(), d)
		a.body.line(f.depth, cellsCountFormat, m.lv, d)
		return nil
	}
	if fn.Result.Kind != types.Optional {
		w.fillValue(a, f, m)
		return nil
	}
	m.bit = f.bit
	f.bit++
	return w.fillOptional(a, f, m)
}

// fillValue fills a required member: a value, a nested view through its position's Read, a cut's handle (CS-17).
func (w *walker) fillValue(a *accessor, f *filling, m viewFill) {
	call := fmt.Sprintf(callFormat, m.getter, f.args)
	c := classOf(bare(m.t))
	switch {
	case m.cut:
		a.body.line(f.depth, nullFormat, m.lv)
		a.body.line(f.depth, recAtFormat, m.lv, call)
	case c != nil:
		a.body.line(f.depth, readIntoFormat, w.g.pl.Accessor(w.classPosition(c, m.q), cruntime.CRead), call, m.lv)
	default:
		a.body.line(f.depth, assignFormat, m.lv, call)
	}
}

// fillOptional fills an optional member and its presence bit: through the getter's out parameter; a nested view zeroed
// first, member by member, then read through a row when present.
func (w *walker) fillOptional(a *accessor, f *filling, m viewFill) error {
	has := fmt.Sprintf(hasSetFormat, f.target+cruntime.CMemberHas, m.bit/bitsPerByte, 1<<(m.bit%bitsPerByte))
	c := classOf(bare(m.t))
	if c == nil {
		a.body.line(f.depth, ifOutFormat, m.getter, f.args, m.lv)
		a.body.text(f.depth+1, has)
		a.body.text(f.depth, blockClose)
		return nil
	}
	pos := w.classPosition(c, m.q)
	if !m.memberless {
		if err := w.zeroMember(a, f.depth, m.lv, m.t, m.cut); err != nil {
			return err
		}
	}
	a.body.text(f.depth, blockOpen)
	a.body.line(f.depth+1, declFormat, w.g.pl.Row(pos), cruntime.CLocalEl)
	a.body.line(f.depth+1, ifOutFormat, m.getter, f.args, cruntime.CLocalEl)
	a.body.text(f.depth+nestedDepth, has)
	switch {
	case m.memberless:
	case m.cut:
		a.body.line(f.depth+nestedDepth, recAtFormat, m.lv, cruntime.CLocalEl)
	default:
		a.body.line(f.depth+nestedDepth, readIntoFormat, w.g.pl.Accessor(pos, cruntime.CRead), cruntime.CLocalEl, m.lv)
	}
	a.body.text(f.depth+1, blockClose)
	a.body.text(f.depth, blockClose)
	return nil
}

// classPosition is the position a member of class c reads: its recursive class's segment, else q.
func (w *walker) classPosition(c ir.Type, q string) string {
	if w.recursive(c) {
		return w.g.pl.SegmentPosition(w.root, &w.vb.iv.Type, c)
	}
	return q
}

// cutClass reports a cut held as a canon_rec: a field of the class itself; a collection of it is its handle (CS-17, CS-20).
func (w *walker) cutClass(qname string, f *ir.Field) bool {
	return w.g.cut(qname, f) && classOf(bare(&f.Type)) != nil
}

// zeroHas clears a view's presence bits before Read sets them (CS-21): one store per byte, so no compiler writes a call
// to memset into the object (CS-34, CT-09).
func (w *walker) zeroHas(a *accessor, f *filling, fields []*ir.Field, fns []*ir.ExportFn) {
	bits := 0
	for _, fd := range fields {
		if fd.Optional && fd.Input == nil && fd.Type.Kind != types.Never {
			bits++
		}
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated && len(fn.Params) == 0 && fn.Result.Kind == types.Optional && !neverStored(fn) {
			bits++
		}
	}
	for i := range (bits + bitsPerByte - 1) / bitsPerByte {
		a.body.line(f.depth, hasZeroFormat, f.target+cruntime.CMemberHas, i)
	}
}

// zeroView writes an absent nested view as zero, member by member (CS-21): a variant's kind; a record's presence bytes,
// values, handles, cuts and nested views; never an aggregate store, which a compiler may make a call to memset (CS-34).
func (w *walker) zeroView(a *accessor, depth int, target string, c ir.Type) error {
	x, ok := c.(*ir.Record)
	if !ok {
		a.body.line(depth, assignFormat, target+cruntime.CMemberKind, fmt.Sprintf(castFormat, w.g.pl.KindName(c.(*ir.Variant)), zeroText))
		return nil
	}
	w.zeroHas(a, &filling{target: target, depth: depth}, x.Fields, x.Methods)
	for _, fd := range x.Fields {
		if fd.Input != nil || fd.Type.Kind == types.Never || w.g.memberless(x.QName(), fd) {
			continue
		}
		if err := w.zeroMember(a, depth, target+w.g.pl.ViewMember(fd), &fd.Type, w.cutClass(x.QName(), fd)); err != nil {
			return err
		}
	}
	for _, fn := range x.Methods {
		if fn.Kind == ir.FnTranslated || neverStored(fn) {
			continue
		}
		t := &fn.Result
		if len(fn.Params) > 0 {
			t = &ir.TypeRef{Kind: types.List}
		}
		if err := w.zeroMember(a, depth, target+w.g.pl.ViewResultMember(fn), t, false); err != nil {
			return err
		}
	}
	return nil
}

// neverStored reports a stored result of type Never?, which writes nothing (DECISIONS 747 (5), (7)).
func neverStored(fn *ir.ExportFn) bool {
	return fn.Result.Kind == types.Optional && fn.Result.Elem != nil && fn.Result.Elem.Kind == types.Never
}

// zeroMember writes one view member as zero; a view holds no class by value on a cycle (CL-02), so this ends.
func (w *walker) zeroMember(a *accessor, depth int, member string, t *ir.TypeRef, cut bool) error {
	t = bare(t)
	switch {
	case cut:
		a.body.line(depth, nullFormat, member)
		a.body.line(depth, zeroAtFormat, member)
	case t.Kind == types.TypeApp:
		d, ok := t.Named.(*ir.Dependent)
		if !ok {
			return fmt.Errorf(fmtWrap, errMalformed, member)
		}
		a.body.line(depth, assignFormat, member+dot+cruntime.CMemberBranch, fmt.Sprintf(castFormat, w.g.pl.BranchName(d), zeroText))
	case classOf(t) != nil:
		return w.zeroView(a, depth, member+dot, classOf(t))
	case containedKinds[t.Kind]:
		a.body.line(depth, nullFormat, member)
		a.body.line(depth, zeroAtFormat, member)
		a.body.line(depth, zeroCountFormat, member)
	default:
		ret, _, err := w.g.cType(*t)
		if err != nil {
			return err
		}
		a.body.line(depth, assignFormat, member, w.zero(ret))
	}
	return nil
}
