package cgen

import (
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// readCheck fills the position's view with Read and compares it with the getters at args (CS-20-CS-22, CT-03).
func (d *driver) readCheck(pos string, c ir.Type, args string) string {
	if d.viewless(c) {
		return ""
	}
	w := d.fresh(viewVar)
	return fmt.Sprintf(readCheckFormat, d.viewName(c), w, d.g.pl.Accessor(pos, cruntime.CRead), args, d.classChecks(pos, args, w, c))
}

// readAt reads a record or variant element through word, ReadAt or ReadValueAt, and compares the view with the getters
// at row, the row the element's accessor gives (CS-14, CT-03); a root's elements have no ReadAt (word ""), and a
// recursive value's own class is read through ReadRec (recView).
func (d *driver) readAt(q string, e *ir.TypeRef, row, word, args string) string {
	c := classOf(e)
	if c == nil || c == d.rootClass || word == "" || d.viewless(c) {
		return ""
	}
	pos := q
	if d.recursive[c.QName()] {
		pos = d.g.pl.SegmentPosition(d.root, &d.value.Type, c)
	}
	w, r := d.fresh(viewVar), d.fresh(rowVar)
	return fmt.Sprintf(readAtFormat, d.viewName(c), w, d.g.pl.Row(pos), r, row, d.g.pl.Accessor(q, word), args, d.classChecks(pos, handleArgs(r), w, c))
}

// checked is a record or case whose view members a check compares: the class, its name in the class graph (a case's
// is its variant's and its own), its fields and stored results.
type checked struct {
	of     any
	qname  string
	fields []*ir.Field
	fns    []*ir.ExportFn
}

// nested is a nested view member and the getter giving its row: its position q, getter, the getter's arguments.
type nested struct {
	q, get, args, member string
	opt                  bool
}

// valueRead is a scalar member and its getter: the C type, the getter and its arguments, the member, the view's
// Get<F> and the view it reads (an optional member), and the name a mismatch prints.
type valueRead struct {
	typ, get, args, member, viewGet, view, name string
	opt                                         bool
}

// classChecks compare view of a record or variant at pos with its getters at args: a record's members; a variant's
// kind and the members of the case that holds.
func (d *driver) classChecks(pos, args, view string, c ir.Type) string {
	switch x := c.(type) {
	case *ir.Record:
		return d.memberChecks(pos, args, view, checked{x, x.QName(), x.Fields, x.Methods})
	case *ir.Variant:
		var b strings.Builder
		fmt.Fprintf(&b, kindCheckFormat, view, d.g.pl.Accessor(pos, cruntime.CGetKind), args)
		for _, cs := range x.Cases {
			if len(cs.Fields) == 0 {
				continue
			}
			q, r := d.g.pl.CasePosition(pos, cs), d.fresh(caseVar)
			fmt.Fprintf(&b, caseCheckFormat, d.g.pl.Row(q), r, d.g.pl.CaseAs(pos, cs), args)
			member := view + caseMemberSep + d.g.pl.ViewCaseMember(cs)
			b.WriteString(d.memberChecks(q, handleArgs(r), member, checked{cs, x.QName() + qnameSep + cs.Name, cs.Fields, cs.Methods}))
			b.WriteString(caseCheckEnd)
		}
		return b.String()
	}
	return ""
}

// memberChecks compare a record's or case's view members with its getters (CS-20-CS-22): each field's, then each
// stored result's.
func (d *driver) memberChecks(pos, args, view string, c checked) string {
	var b strings.Builder
	for _, f := range c.fields {
		t := bare(&f.Type)
		if f.Input != nil || t.Kind == types.Never || f.Enc == types.EncBits {
			continue
		}
		b.WriteString(d.memberCheck(pos, args, view, c, f))
	}
	for _, fn := range c.fns {
		b.WriteString(d.resultCheck(pos, args, view, c, fn))
	}
	return b.String()
}

// memberCheck compares one field's member: a value, a Float bit for bit; an optional one's presence and value through
// the view's Get<F>; a cut's row; a dependent value's branch; a nested record's or variant's members with the getters
// at the row its getter gives.
func (d *driver) memberCheck(pos, args, view string, k checked, f *ir.Field) string {
	t := bare(&f.Type)
	get, member := d.g.pl.Getter(pos, f, ""), view+dot+d.g.pl.ViewMember(f)
	c := classOf(t)
	cut := c != nil && d.recursive[c.QName()] && d.cutOf(k.qname, f)
	switch {
	case t.Kind == types.TypeApp && !f.Optional:
		return fmt.Sprintf(branchCheckFormat, member, d.g.pl.Getter(pos, f, cruntime.CBranch), args, f.Name)
	case t.Kind == types.TypeApp:
		return d.optionalDependent(pos, args, view, k, f)
	case cut && f.Optional:
		return d.optionalCut(get, args, view, k, f)
	case cut && c == d.rootClass:
		return fmt.Sprintf(cutCheckFormat, member, get, args, handleAt, f.Name)
	case cut:
		return fmt.Sprintf(cutCheckFormat, member, get, args, cruntime.CMemberRow, f.Name)
	case c != nil:
		return d.nestedCheck(nested{d.g.pl.FieldPosition(pos, f), get, args, member, f.Optional}, c)
	}
	typ, _ := d.typed(t, d.g.pl.FieldPosition(pos, f))
	return valueCheck(valueRead{typ, get, args, member, d.viewGetter(k.of, f), view, f.Name, f.Optional})
}

// valueCheck compares a scalar member with its getter; an optional one's presence too, through the view's Get<F>.
func valueCheck(r valueRead) string {
	if !r.opt {
		return fmt.Sprintf(valueCheckFormat, r.typ, r.get, r.args, eqText(r.typ, r.member, checkX), r.name)
	}
	return fmt.Sprintf(optValueCheckFormat, r.typ, r.get, r.args, r.viewGet, r.view, eqText(r.typ, checkX, checkY), r.name)
}

// optionalDependent compares an optional dependent member through the view's Get<F> with the field's Get<F>Branch:
// the same presence and, when present, the same branch.
func (d *driver) optionalDependent(pos, args, view string, k checked, f *ir.Field) string {
	dep, ok := f.Type.Named.(*ir.Dependent)
	if !ok {
		d.malformed(f.Name)
		return ""
	}
	return fmt.Sprintf(optBranchCheckFormat, d.branchName(dep), d.viewName(dep), d.g.pl.Getter(pos, f, cruntime.CBranch), args, d.viewGetter(k.of, f), view, f.Name)
}

// optionalCut compares an optional cut through the view's Get<F> with the field's getter: the same presence and, when
// present, the same row (CS-17).
func (d *driver) optionalCut(get, args, view string, k checked, f *ir.Field) string {
	c := classOf(bare(&f.Type))
	typ, row := d.g.pl.Row(d.g.pl.SegmentPosition(d.root, &d.value.Type, c)), cruntime.CMemberRow
	if c == d.rootClass {
		typ, row = recType, handleAt
	}
	return fmt.Sprintf(optCutCheckFormat, typ, get, args, d.viewGetter(k.of, f), view, row, f.Name)
}

// nestedCheck compares a nested view member with the getters at the row its getter gives (CS-12, CS-17, CS-21): a
// recursive class's row in its segment, another's at its own position; an optional one when present.
func (d *driver) nestedCheck(n nested, c ir.Type) string {
	q := n.q
	if d.recursive[c.QName()] {
		q = d.g.pl.SegmentPosition(d.root, &d.value.Type, c)
	}
	r := d.fresh(nestedVar)
	if !n.opt {
		return fmt.Sprintf(nestedCheckFormat, d.g.pl.Row(q), r, n.get, n.args, d.classChecks(q, handleArgs(r), n.member, c))
	}
	return fmt.Sprintf(optNestedCheckFormat, d.g.pl.Row(q), r, n.get, n.args, d.classChecks(q, handleArgs(r), n.member, c))
}

// resultCheck compares a stored result's member with its getter, as a field's; a finite method's cells have no getter
// of the whole and are left out.
func (d *driver) resultCheck(pos, args, view string, k checked, fn *ir.ExportFn) string {
	t := bare(&fn.Result)
	if fn.Kind == ir.FnTranslated || len(fn.Params) > 0 || t.Kind == types.Never {
		return ""
	}
	opt := fn.Result.Kind == types.Optional
	get, member, q := d.g.pl.Stored(pos, fn), view+dot+d.g.pl.ViewResultMember(fn), d.g.pl.StoredPosition(pos, fn)
	if c := classOf(t); c != nil {
		return d.nestedCheck(nested{q, get, args, member, opt}, c)
	}
	typ, _ := d.typed(t, q)
	return valueCheck(valueRead{typ, get, args, member, d.viewResultGetter(k.of, fn), view, fn.Name, opt})
}

// cutOf reports a field of class qname on a cycle of the class graph: its class's component holds the field's class (CL-02).
func (d *driver) cutOf(qname string, f *ir.Field) bool {
	return slices.Contains(d.cuts[qname], f.Name)
}

// eqText compares two values of C type typ: a string by its bytes, a handle by its row and count, a float bit for bit.
func eqText(typ, a, b string) string {
	switch typ {
	case strType:
		return fmt.Sprintf(strEqFormat, a, b)
	case listType, mapType:
		return fmt.Sprintf(handleEqFormat, a, b)
	case floatType, doubleType:
		return fmt.Sprintf(sameFloatFormat, typ, a, b)
	}
	return fmt.Sprintf(eqFormat, a, b)
}

// recView prints a canon_rec h of class c, the value's own class or another recursive one, through ReadRec and its view (DECISIONS 750 (4)).
func (d *driver) recView(c ir.Type, h string) string {
	pos := d.root
	if c != d.rootClass {
		pos = d.g.pl.SegmentPosition(d.root, &d.value.Type, c)
	}
	y := d.fresh(viewVar)
	return fmt.Sprintf(recViewFormat, d.viewName(c), y, d.g.pl.Accessor(pos, cruntime.CReadRec), h, d.viewFn(c))
}

// viewFn is the function printing a view of record c: its values, optional ones through the view's Get<F>, its cuts
// through recView; a class whose view it cannot print fails.
func (d *driver) viewFn(c ir.Type) string {
	view := d.viewName(c)
	name := fmt.Sprintf(viewFnFormatName, view, d.container)
	if d.done[name] {
		return name
	}
	d.done[name] = true
	fmt.Fprintf(&d.fns, viewProtoFormat, name, d.container, view)
	var b strings.Builder
	r, ok := c.(*ir.Record)
	if !ok || slices.ContainsFunc(r.Methods, func(fn *ir.ExportFn) bool { return fn.Kind != ir.FnTranslated }) {
		b.WriteString(failViewText)
	} else {
		b.WriteString(putOpenBrace)
		for _, f := range r.Fields {
			b.WriteString(d.viewMember(r, f))
			b.WriteString(putSpace)
		}
		b.WriteString(putCloseBrace)
	}
	fmt.Fprintf(&d.fns, viewFnFormat, name, d.container, view, b.String())
	return name
}

// viewMember prints one member of a view.
func (d *driver) viewMember(r *ir.Record, f *ir.Field) string {
	t := bare(&f.Type)
	member := viewPointer + d.g.pl.ViewMember(f)
	var ctype string
	var show func(string) string
	switch {
	case d.cutOf(r.QName(), f) && classOf(t) != nil:
		ctype, show = recType, func(x string) string { return d.recView(t.Named, x) }
	case containedKinds[t.Kind] || t.Kind == types.TypeApp:
		return failViewText
	default:
		ctype, show = d.leafType(t), func(x string) string { return d.leaf(t, x) }
	}
	if !f.Optional {
		return show(member)
	}
	x := d.fresh(optVar)
	return fmt.Sprintf(viewOptFormat, ctype, x, d.viewGetter(r, f), show(x))
}
