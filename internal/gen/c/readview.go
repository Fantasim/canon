package cgen

import (
	_ "embed"
	"fmt"
	"strconv"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

//go:embed text/read_case.txt
var readCaseText string

// filling is one view being filled (CS-22): the lvalue of the view ("out->", a case's "out->as.<c>."), the position
// whose cells it reads and the row it reads them at, its class's fields (a dependent member's discriminant), the class's
// qualified name, and the next presence bit.
type filling struct {
	target, qname string
	pl            place
	fields        []*ir.Field
	bit, depth    int
}

// read writes position pl's Read (CS-22): it fills the view of class c, every member, absent ones as zero, defined in .gen.c; a class with no view has none.
func (w *walker) read(pl place, c ir.Type) error {
	r, isRecord := c.(*ir.Record)
	if isRecord && w.g.viewless(class{r, r.QName(), r.Doc, r.Fields, r.Methods}) {
		return nil
	}
	view := w.g.plan(c).ViewName(c)
	a := &accessor{ret: voidType, name: w.g.pl.Accessor(pl.name, cruntime.CRead), params: fmt.Sprintf(outParam, pl.params(w.vb.container), view), outOfLine: true}
	if err := w.fillClass(a, pl, c); err != nil {
		return err
	}
	w.vb.add(a)
	return nil
}

// fillClass fills out, the view of class c, from the cells of pl's row (CS-22).
func (w *walker) fillClass(a *accessor, pl place, c ir.Type) error {
	f := &filling{target: cruntime.CParamOut + arrow, qname: c.QName(), pl: pl, depth: 1}
	if r, ok := c.(*ir.Record); ok {
		f.fields = r.Fields
		w.zeroHas(a, f, r.Fields, r.Methods)
		return w.fill(a, f, r.Fields, r.Methods)
	}
	return w.fillVariant(a, f, c.(*ir.Variant))
}

// readRec writes position pl's ReadRec: the view of the row a canon_rec holds, trapping past the segment (CS-17).
func (w *walker) readRec(pl place, c ir.Type) error {
	if r, ok := c.(*ir.Record); ok && w.g.viewless(class{r, r.QName(), r.Doc, r.Fields, r.Methods}) {
		return nil
	}
	a := &accessor{ret: voidType, name: w.g.pl.Accessor(pl.name, cruntime.CReadRec), params: fmt.Sprintf(readRecParams, w.vb.container, w.g.plan(c).ViewName(c))}
	rows := w.vb.lv.Segments[pl.seg].Rows
	at := fmt.Sprintf(handleAtFormat, cruntime.CParamRec)
	if pl.row != "" {
		a.body.write(fmt.Sprintf(readRecText, pl.row, recGuard(at, rows), w.g.pl.Accessor(pl.name, cruntime.CRead)))
		w.vb.add(a)
		return nil
	}
	// the root of a record or variant value has no row type (DECISIONS 750 (4)): the view is filled at the handle's row
	a.outOfLine = true
	a.body.text(1, check(at, rows))
	pl.at = at
	if err := w.fillClass(a, pl, c); err != nil {
		return err
	}
	w.vb.add(a)
	return nil
}

// recGuard is ReadRec's trap of a handle past its segment, the trap alone when the segment holds no row (CS-17, §8a.9).
func recGuard(at string, rows int) string {
	if rows == 0 {
		return indent + fmt.Sprintf(trapAlwaysFormat, at) + newline
	}
	return fmt.Sprintf(recGuardFormat, at, rows)
}

// fillVariant fills a variant's view: its kind, then the case that holds, from the case's cells in the same row (CS-13, CS-20).
func (w *walker) fillVariant(a *accessor, f *filling, x *ir.Variant) error {
	kind := f.target + cruntime.CMemberKind
	col, err := w.column(f.pl.site, clayout.RoleKind)
	if err != nil {
		return err
	}
	k, err := w.cell(a, col, f.pl.idx())
	if err != nil {
		return err
	}
	a.body.line(1, assignFormat, kind, fmt.Sprintf(castFormat, w.g.plan(x).KindName(x), paren(k.vals[0])))
	for i, c := range x.Cases {
		cc := class{c, x.QName() + qnameSep + c.Name, c.Doc, c.Fields, c.Methods}
		if len(c.Fields) == 0 || w.g.viewless(cc) {
			continue
		}
		q := place{name: w.g.pl.CasePosition(f.pl.name, c), site: f.pl.to(c.Name), at: f.pl.idx()}
		inner := &accessor{}
		cf := &filling{target: fmt.Sprintf(caseTargetFormat, f.target, cruntime.CMemberAs, w.g.pl.ViewCaseMember(c)), qname: cc.qname, pl: q, fields: c.Fields, depth: nestedDepth}
		w.zeroHas(inner, cf, c.Fields, c.Methods)
		if err := w.fill(inner, cf, c.Fields, c.Methods); err != nil {
			return err
		}
		a.body.write(fmt.Sprintf(readCaseText, kind, i, inner.body.String()))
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

// viewFill is one view member Read fills (CS-20, CS-21): its type, the site of its cells, its lvalue, the position a
// nested class reads, whether it is a cut held as a canon_rec or a field with no member, and its presence bit (-1 when
// required).
type viewFill struct {
	t               *ir.TypeRef
	s               site
	lv, q           string
	cut, memberless bool
	bit             int
}

// fillField fills field fd's member from its cells.
func (w *walker) fillField(a *accessor, f *filling, fd *ir.Field) error {
	m := viewFill{t: &fd.Type, s: f.pl.to(fd.Name), lv: f.target + w.g.pl.ViewMember(fd), bit: -1}
	m.q, m.cut, m.memberless = w.g.pl.FieldPosition(f.pl.name, fd), w.cutClass(f.qname, fd), w.g.memberless(f.qname, fd)
	if fd.Optional {
		m.bit = f.bit
		f.bit++
	}
	if bare(&fd.Type).Kind == types.TypeApp {
		return w.fillDependent(a, f, fd, m)
	}
	if !fd.Optional && m.memberless {
		return nil
	}
	if err := w.fillMember(a, f, m); err != nil || w.find(m.s, clayout.RoleDefine) == nil {
		return err
	}
	return w.fillDefine(a, f.depth, f.target+w.g.pl.ViewValueMember(fd), m.s, f.pl.idx())
}

// fillDefine fills a ref D field's <f>Value member from the column beside its key, 0 when the ref is absent (CS-20;
// DECISIONS 750 (6)).
func (w *walker) fillDefine(a *accessor, depth int, lv string, s site, idx string) error {
	v, err := w.defineValue(a, s, idx)
	if err != nil || v.present == "" {
		a.body.line(depth, assignFormat, lv, v.expr)
		return err
	}
	a.body.line(depth, assignFormat, lv, w.zero(v.ret))
	if v.present != falseText {
		a.body.line(depth, presentIfFormat, v.present)
		a.body.line(depth+1, assignFormat, lv, v.expr)
		a.body.text(depth, blockClose)
	}
	return nil
}

// fillStored fills stored result fn's member: a finite method's cells as a handle (CS-20), else as a field's.
func (w *walker) fillStored(a *accessor, f *filling, fn *ir.ExportFn) error {
	m := viewFill{t: &fn.Result, s: f.pl.to(fn.Name + callMark), lv: f.target + w.g.pl.ViewResultMember(fn), q: w.g.pl.StoredPosition(f.pl.name, fn), bit: -1}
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
	if fn.Result.Kind == types.Optional {
		m.bit = f.bit
		f.bit++
	}
	return w.fillMember(a, f, m)
}

// fillMember fills a member from its cells at the filling's row: a value, a handle, a nested view through its
// position's Read, a cut's handle (CS-17); an optional one written zero first, member by member, then set when present.
func (w *walker) fillMember(a *accessor, f *filling, m viewFill) error {
	v, err := w.slotValue(a, m.t, m.s, f.pl.idx(), m.q)
	if err != nil {
		return err
	}
	depth := f.depth
	if m.bit >= 0 {
		if !m.memberless {
			if err := w.zeroMember(a, depth, m.lv, m.t, m.cut); err != nil {
				return err
			}
		}
		if v.present == falseText {
			return nil
		}
		if v.present != "" {
			a.body.line(depth, presentIfFormat, v.present)
			depth++
		}
		a.body.line(depth, hasSetFormat, f.target+cruntime.CMemberHas, m.bit/bitsPerByte, 1<<(m.bit%bitsPerByte))
	}
	if !m.memberless {
		w.store(a, depth, m, v)
	}
	if m.bit >= 0 && v.present != "" {
		a.body.text(f.depth, blockClose)
	}
	return nil
}

// store writes v into member m: a cut's row as a canon_rec, a nested class through its position's Read, else the value.
func (w *walker) store(a *accessor, depth int, m viewFill, v got) {
	if len(v.setup) > 0 {
		a.body.text(depth, blockOpen)
		a.body.write(lines(v.setup, depth+1))
		defer a.body.text(depth, blockClose)
		depth++
	}
	c := classOf(bare(m.t))
	switch {
	case m.cut && v.ret != recType:
		a.body.line(depth, nullFormat, m.lv)
		a.body.line(depth, recAtFormat, m.lv, v.expr)
	case c != nil && !m.cut:
		a.body.line(depth, readIntoFormat, w.g.pl.Accessor(w.classPosition(c, m.q), cruntime.CRead), v.expr, m.lv)
	default:
		a.body.line(depth, assignFormat, m.lv, v.expr)
	}
}

// fillDependent fills a dependent member: its branch, then the arm that holds; an optional one zero, then the branch of the
// arm whose cell is present (CS-13, CS-20).
func (w *walker) fillDependent(a *accessor, f *filling, fd *ir.Field, m viewFill) error {
	d, ok := bare(&fd.Type).Named.(*ir.Dependent)
	if !ok {
		return fmt.Errorf(fmtWrap, errMalformed, fd.Name)
	}
	branch := m.lv + dot + cruntime.CMemberBranch
	values, err := w.dependentHead(a, f, fd, d, m)
	if err != nil {
		return err
	}
	for i, br := range d.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		v, err := w.slotValue(a, &br.Type, m.s.to(br.Name), f.pl.idx(), "")
		if err != nil {
			return err
		}
		cond := fmt.Sprintf(eqFormat, branch, strconv.Itoa(i))
		if fd.Optional {
			cond = presentAnd(v.present, trueText)
		}
		a.body.line(f.depth, presentIfFormat, cond)
		if fd.Optional {
			a.body.line(f.depth+1, hasSetFormat, f.target+cruntime.CMemberHas, m.bit/bitsPerByte, 1<<(m.bit%bitsPerByte))
			a.body.line(f.depth+1, assignFormat, branch, fmt.Sprintf(castFormat, w.g.plan(d).BranchName(d), strconv.Itoa(i)))
		}
		a.body.write(lines(v.setup, f.depth+1))
		a.body.line(f.depth+1, assignFormat, m.lv+dot+cruntime.CMemberAs+dot+w.g.pl.ViewBranchMember(br), v.expr)
		if err := w.armValue(a, f.depth+1, values[br], slotAt{m.s.to(br.Name), f.pl.idx(), ""}); err != nil {
			return err
		}
		a.body.text(f.depth, blockClose)
	}
	return nil
}

// dependentHead begins a dependent member's fill: an optional one written zero (DECISIONS 751 (2)), a required one's
// branch and its define-ref arms' values zero; it returns those values' lvalues by arm, which the arm that holds sets
// (DECISIONS 747 (3), 750 (6)).
func (w *walker) dependentHead(a *accessor, f *filling, fd *ir.Field, d *ir.Dependent, m viewFill) (map[*ir.Branch]string, error) {
	values := map[*ir.Branch]string{}
	for _, br := range d.Branches {
		if w.find(m.s.to(br.Name), clayout.RoleDefine) != nil {
			values[br] = m.lv + dot + w.g.pl.ViewBranchValueMember(br)
		}
	}
	if fd.Optional {
		return values, w.zeroMember(a, f.depth, m.lv, &fd.Type, false)
	}
	for _, br := range d.Branches {
		if lv, ok := values[br]; ok {
			a.body.line(f.depth, assignFormat, lv, zeroText)
		}
	}
	b, err := w.branch(a, f.pl, bare(&fd.Type), f.fields, m.s)
	if err != nil {
		return nil, err
	}
	a.body.line(f.depth, assignFormat, m.lv+dot+cruntime.CMemberBranch, fmt.Sprintf(castFormat, w.g.plan(d).BranchName(d), paren(b.vals[0])))
	return values, nil
}

// armValue sets lv, the <arm>Value of the define-ref arm that holds, from the column at at; nothing when lv is "".
func (w *walker) armValue(a *accessor, depth int, lv string, at slotAt) error {
	if lv == "" {
		return nil
	}
	v, err := w.defineValue(a, at.s, at.idx)
	a.body.line(depth, assignFormat, lv, v.expr)
	return err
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

// zeroView writes an absent nested view as zero, member by member (CS-21; DECISIONS 751 (2)): a record's presence bytes,
// values, handles, cuts and nested views; a variant's kind 0 and every member of its first case's view; never an aggregate
// store, which a compiler may make a call to memset (CS-34).
func (w *walker) zeroView(a *accessor, depth int, target string, c ir.Type) error {
	if x, ok := c.(*ir.Record); ok {
		return w.zeroFields(a, depth, target, class{x, x.QName(), x.Doc, x.Fields, x.Methods})
	}
	v, ok := c.(*ir.Variant)
	if !ok {
		return fmt.Errorf(fmtWrap, errMalformed, c.QName())
	}
	a.body.line(depth, assignFormat, target+cruntime.CMemberKind, fmt.Sprintf(castFormat, w.g.plan(v).KindName(v), zeroText))
	if len(v.Cases) == 0 || len(v.Cases[0].Fields) == 0 {
		return nil
	}
	first := v.Cases[0]
	cc := class{first, v.QName() + qnameSep + first.Name, first.Doc, first.Fields, first.Methods}
	if w.g.viewless(cc) {
		return nil
	}
	return w.zeroFields(a, depth, fmt.Sprintf(caseTargetFormat, target, cruntime.CMemberAs, w.g.pl.ViewCaseMember(first)), cc)
}

// zeroFields writes the members of a record's or case's view as zero: its presence bytes, each field's member, each
// stored result's.
func (w *walker) zeroFields(a *accessor, depth int, target string, c class) error {
	w.zeroHas(a, &filling{target: target, depth: depth}, c.fields, c.fns)
	for _, fd := range c.fields {
		if fd.Input != nil || fd.Type.Kind == types.Never || w.g.memberless(c.qname, fd) {
			continue
		}
		if err := w.zeroField(a, depth, target, c.qname, fd); err != nil {
			return err
		}
	}
	for _, fn := range c.fns {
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

// zeroField writes field fd's member of class qname's view at target zero, and a ref D field's define value (CS-20).
func (w *walker) zeroField(a *accessor, depth int, target, qname string, fd *ir.Field) error {
	if err := w.zeroMember(a, depth, target+w.g.pl.ViewMember(fd), &fd.Type, w.cutClass(qname, fd)); err != nil {
		return err
	}
	if fd.Type.Kind == types.Ref && ir.DefineTarget(fd.Type) != nil {
		a.body.line(depth, assignFormat, target+w.g.pl.ViewValueMember(fd), zeroText)
	}
	return nil
}

// neverStored reports a stored result of type Never?, which writes nothing (DECISIONS 747 (5), (7)).
func neverStored(fn *ir.ExportFn) bool {
	return fn.Result.Kind == types.Optional && fn.Result.Elem != nil && fn.Result.Elem.Kind == types.Never
}

// zeroDependent writes a dependent view at target (its lvalue's prefix, "x." or "out->") zero: its branch 0, every
// member of branch 0's arm, and each define-ref arm's value (DECISIONS 747 (3), 751 (2)).
func (w *walker) zeroDependent(a *accessor, depth int, target string, d *ir.Dependent) error {
	a.body.line(depth, assignFormat, target+cruntime.CMemberBranch, fmt.Sprintf(castFormat, w.g.plan(d).BranchName(d), zeroText))
	for _, br := range d.Branches {
		if ir.DefinesRef(br.Type) {
			a.body.line(depth, assignFormat, target+w.g.pl.ViewBranchValueMember(br), zeroText)
		}
	}
	if len(d.Branches) == 0 || d.Branches[0].Type.Kind == types.Never {
		return nil
	}
	return w.zeroMember(a, depth, target+cruntime.CMemberAs+dot+w.g.pl.ViewBranchMember(d.Branches[0]), &d.Branches[0].Type, false)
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
		return w.zeroDependent(a, depth, member+dot, d)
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
