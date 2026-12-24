package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A view as the driver prints it (CS-20-CS-22).
var (
	//go:embed text/driver/put_open_brace.txt
	putOpenBrace string
	//go:embed text/driver/put_close_brace.txt
	putCloseBrace string
	//go:embed text/driver/put_bar.txt
	putBar string
	//go:embed text/driver/put_none.txt
	putNone string
	//go:embed text/driver/kind_switch.txt
	kindSwitchFormat string
	//go:embed text/driver/empty_case.txt
	emptyCaseText string
	//go:embed text/driver/case_end.txt
	caseEndText string
	//go:embed text/driver/kind_default.txt
	kindDefaultText string
	//go:embed text/driver/opt_slot.txt
	optSlotFormat string
	//go:embed text/driver/opt_fields.txt
	optFieldsFormat string
	//go:embed text/driver/branch.txt
	branchFormat string
	//go:embed text/driver/branch_default.txt
	branchDefaultText string
	//go:embed text/driver/rec_view.txt
	recViewFormat string
	//go:embed text/driver/view_call.txt
	viewCallFormat string
	//go:embed text/driver/view_arm.txt
	viewArmFormat string
	//go:embed text/driver/view_proto.txt
	viewProtoFormat string
	//go:embed text/driver/view_fn.txt
	viewFnFormat string
)

// viewBody is a record's or case's view being printed: its position, the lvalue prefix of its members, the argument its
// Get<F> take, and its class.
type viewBody struct {
	pos, prefix, arg string
	class            checked
}

// viewRead is one member of a view: its type, position and lvalue, whether it is a cut, and an optional one's Get<F>
// with its argument.
type viewRead struct {
	t              *ir.TypeRef
	q, member      string
	cut, opt       bool
	getter, getArg string
}

// recView prints a canon_rec h of class c, the value's own class or another recursive one, through ReadRec and its view (DECISIONS 750 (4)).
func (d *driver) recView(c ir.Type, h string) string {
	pos, y := d.classPos(c, ""), d.fresh(viewVar)
	return fmt.Sprintf(recViewFormat, d.viewName(c), y, d.g.pl.Accessor(pos, cruntime.CReadRec), h, d.viewFn(pos, c))
}

// classPos is where an instance of class c met at position q is read: a recursive class's segment, the root for the
// value's own, else q (CS-17).
func (d *driver) classPos(c ir.Type, q string) string {
	switch {
	case c == d.rootClass:
		return d.root
	case d.recursive[c.QName()]:
		return d.g.pl.SegmentPosition(d.root, &d.value.Type, c)
	}
	return q
}

// viewFn is the function printing a view of class c read at position pos: a nested node of the value's own class has
// no other form, its root's view being compared with the getters by readCheck.
func (d *driver) viewFn(pos string, c ir.Type) string {
	name := viewFnPrefix + pos
	if d.done[name] {
		return name
	}
	d.done[name] = true
	fmt.Fprintf(&d.fns, viewProtoFormat, name, d.container, d.viewName(c))
	body := ""
	switch x := c.(type) {
	case *ir.Record:
		body = d.viewFields(viewBody{pos, viewPointer, viewPointerName, checked{x, x.QName(), x.Fields, x.Methods}})
	case *ir.Variant:
		body = d.viewCases(pos, x)
	}
	fmt.Fprintf(&d.fns, viewFnFormat, name, d.container, d.viewName(c), body)
	return name
}

// viewCases prints a variant's view: the case its kind names, then that case's members in the union (CS-20).
func (d *driver) viewCases(pos string, x *ir.Variant) string {
	var b strings.Builder
	fmt.Fprintf(&b, kindSwitchFormat, d.kindName(x), d.fresh(kindVar), "", viewPointer+cruntime.CMemberKind)
	for i, cs := range x.Cases {
		fmt.Fprintf(&b, kindCaseFormat, d.kindMember(x, cs), i)
		if len(cs.Fields) == 0 {
			b.WriteString(emptyCaseText)
			continue
		}
		member := viewPointer + cruntime.CMemberAs + dot + d.classPlan(x).ViewCaseMember(cs)
		class := checked{cs, x.QName() + qnameSep + cs.Name, cs.Fields, cs.Methods}
		b.WriteString(blockOpenLine + d.viewFields(viewBody{d.g.pl.CasePosition(pos, cs), member + dot, addressMark + member, class}) + caseEndText)
	}
	return b.String() + kindDefaultText
}

// viewFields prints a record's or case's view as record prints its getters: its fields, then | and its stored results.
func (d *driver) viewFields(v viewBody) string {
	pl := d.g.pl
	var b strings.Builder
	b.WriteString(putOpenBrace)
	for _, f := range v.class.fields {
		if f.Input != nil {
			continue
		}
		b.WriteString(d.viewField(v, f) + putSpace)
	}
	bar := putBar
	for _, fn := range v.class.fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		b.WriteString(bar)
		bar = ""
		member := v.prefix + pl.ViewResultMember(fn)
		if len(fn.Params) > 0 {
			b.WriteString(d.captureCells(pl.CellFn(v.pos, fn), fn, member))
			b.WriteString(d.cells(fn, pl.CellFn(v.pos, fn), handleArgs(member), pl.CellPosition(v.pos, fn)))
		} else {
			r := viewRead{t: bare(&fn.Result), q: pl.StoredPosition(v.pos, fn), member: member, opt: fn.Result.Kind == types.Optional}
			r.getter, r.getArg = d.viewResultGetter(v.class.of, fn), v.arg
			b.WriteString(d.viewMember(r))
		}
		b.WriteString(putSpace)
	}
	return b.String() + putCloseBrace
}

// viewField prints one field's member: a bits field's handle in code order, any other as viewMember does.
func (d *driver) viewField(v viewBody, f *ir.Field) string {
	r := viewRead{t: bare(&f.Type), q: d.g.pl.FieldPosition(v.pos, f), member: v.prefix + d.g.pl.ViewMember(f), opt: f.Optional}
	r.cut, r.getter, r.getArg = d.cutOf(v.class.qname, f), d.viewGetter(v.class.of, f), v.arg
	switch {
	case f.Enc == types.EncBits && f.Optional:
		return d.bits(r.q, r.getter, r.getArg, r.t, true)
	case f.Enc == types.EncBits:
		return d.bits(r.q, "", r.member, r.t, false)
	}
	return d.viewMember(r)
}

// viewMember prints one member of a view, an optional one through the view's Get<F>.
func (d *driver) viewMember(r viewRead) string {
	if r.t.Kind == types.Never {
		return putNone
	}
	if rec, ok := classOf(r.t).(*ir.Record); ok && d.viewless(rec) { // no member to read, an optional one's presence alone (DECISIONS 780 (1))
		fields := d.viewFields(viewBody{pos: r.q, class: checked{rec, rec.QName(), rec.Fields, rec.Methods}})
		if r.opt {
			return fmt.Sprintf(optFieldsFormat, r.getter, r.getArg, fields)
		}
		return fields
	}
	ctype, show := d.viewTyped(r)
	if !r.opt {
		return show(r.member)
	}
	x := d.fresh(optVar)
	return fmt.Sprintf(optSlotFormat, ctype, x, r.getter, r.getArg, show(x))
}

// viewTyped is a member's C type and the statements printing it: a cut through ReadRec, a nested class by value, a
// collection through its handle, a dependent view by its branch, a leaf (CS-17, CS-20).
func (d *driver) viewTyped(r viewRead) (string, func(string) string) {
	c := classOf(r.t)
	switch {
	case c != nil && r.cut:
		return recType, func(x string) string { return d.recView(c, x) }
	case c != nil:
		return d.viewName(c), func(x string) string { return fmt.Sprintf(viewCallFormat, d.viewFn(d.classPos(c, r.q), c), x) }
	case containedKinds[r.t.Kind]:
		return handleType(r.t), func(x string) string { return d.coll(r.q, r.t, x) }
	case r.t.Kind == types.TypeApp:
		return d.viewName(r.t.Named), func(x string) string { return d.viewArms(r.t, x) }
	}
	return d.leafType(r.t), func(x string) string { return d.leaf(r.t, x) }
}

// viewArms prints a dependent view x: D, its branch and that branch's arm.
func (d *driver) viewArms(t *ir.TypeRef, x string) string {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		d.malformed(x)
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, branchFormat, d.branchName(dep), d.fresh(branchVar), "", x+dot+cruntime.CMemberBranch)
	for i, br := range dep.Branches {
		if br.Type.Kind != types.Never {
			fmt.Fprintf(&b, viewArmFormat, i, d.leaf(&br.Type, x+caseMemberSep+d.g.pl.ViewBranchMember(br)))
		}
	}
	return b.String() + branchDefaultText
}
