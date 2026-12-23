package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The checks of a view against the getters (CODEGEN.md §8a.11 CT-03).
var (
	//go:embed text/driver/read_check.txt
	readCheckFormat string
	//go:embed text/driver/read_at.txt
	readAtFormat string
	//go:embed text/driver/kind_check.txt
	kindCheckFormat string
	//go:embed text/driver/case_check.txt
	caseCheckFormat string
	//go:embed text/driver/case_check_end.txt
	caseCheckEnd string
	//go:embed text/driver/branch_check.txt
	branchCheckFormat string
	//go:embed text/driver/cut_check.txt
	cutCheckFormat string
	//go:embed text/driver/value_check.txt
	valueCheckFormat string
	//go:embed text/driver/opt_value_check.txt
	optValueCheckFormat string
	//go:embed text/driver/opt_branch_check.txt
	optBranchCheckFormat string
	//go:embed text/driver/arm_check.txt
	armCheckFormat string
	//go:embed text/driver/define_check.txt
	defineCheckFormat string
	//go:embed text/driver/opt_define_check.txt
	optDefineCheckFormat string
	//go:embed text/driver/opt_cut_check.txt
	optCutCheckFormat string
	//go:embed text/driver/nested_check.txt
	nestedCheckFormat string
	//go:embed text/driver/opt_nested_check.txt
	optNestedCheckFormat string
	//go:embed text/driver/opt_none_check.txt
	optNoneCheckFormat string
	//go:embed text/driver/opt_read_at.txt
	optReadAtFormat string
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
	pos := d.classPos(c, q)
	w, r := d.fresh(viewVar), d.fresh(rowVar)
	return fmt.Sprintf(readAtFormat, d.viewName(c), w, d.g.pl.Row(pos), r, row, d.g.pl.Accessor(q, word), args, d.classChecks(pos, handleArgs(r), w, c))
}

// optReadAt reads an optional record or variant element through word, whose presence its accessor at gives too, and compares the view with the getters at the row at gives when present; a value's own class, whose element is a canon_rec, by its presence alone (CS-14, CT-03; DECISIONS 780 (3)).
func (d *driver) optReadAt(q string, e *ir.TypeRef, at, word, args string) string {
	c := classOf(bare(e))
	if c == nil || word == "" || d.viewless(c) {
		return ""
	}
	pos := d.classPos(c, q)
	r, w, a, p := d.fresh(rowVar), d.fresh(viewVar), d.fresh(presentVar), d.fresh(presentVar)
	row, checks := recType, ""
	if c != d.rootClass {
		row, checks = d.g.pl.Row(pos), d.classChecks(pos, handleArgs(r), w, c)
	}
	return fmt.Sprintf(optReadAtFormat, row, r, d.viewName(c), w, a, at, d.g.pl.Accessor(q, word), args, p, checks)
}

// checked is a record or case whose view members a check compares: the class, its name in the class graph (a case's
// is its variant's and its own), its fields and stored results.
type checked struct {
	of     any
	qname  string
	fields []*ir.Field
	fns    []*ir.ExportFn
}

// nested is a nested view member and the getter giving its row: its position q, getter and arguments, the member; an
// optional one's view Get<F>, the view it reads and the name a mismatch prints.
type nested struct {
	q, get, args, member, viewGet, view, name string
	opt                                       bool
}

// armRead is a dependent value's arms to compare: the getter of each arm (a field's Get<F>As<B>, an element's At<B>)
// and its arguments, the dependent view, the condition it is present, the name a mismatch prints, whether define arms'
// values are compared through the getter's Value form.
type armRead struct {
	get                       func(*ir.Branch) string
	args, view, present, name string
	dep                       *ir.Dependent
	values                    bool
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
		if f.Input != nil || t.Kind == types.Never {
			continue
		}
		b.WriteString(d.memberCheck(pos, args, view, c, f))
	}
	for _, fn := range c.fns {
		b.WriteString(d.resultCheck(pos, args, view, c, fn))
	}
	return b.String()
}

// memberCheck compares one field's member: a value, a Float bit for bit, a bits field's handle; an optional one's
// presence and value through the view's Get<F>; a cut's row; a dependent value's branch and arms; a nested record's or
// variant's members with the getters at the row its getter gives; a define ref's value.
func (d *driver) memberCheck(pos, args, view string, k checked, f *ir.Field) string {
	t := bare(&f.Type)
	get, member := d.g.pl.Getter(pos, f, ""), view+dot+d.g.pl.ViewMember(f)
	c := classOf(t)
	cut := c != nil && d.recursive[c.QName()] && d.cutOf(k.qname, f)
	switch {
	case t.Kind == types.TypeApp:
		return d.dependentCheck(pos, args, view, k, f)
	case cut && f.Optional:
		return d.optionalCut(get, args, view, k, f)
	case cut && c == d.rootClass:
		return fmt.Sprintf(cutCheckFormat, member, get, args, handleAt, f.Name)
	case cut:
		return fmt.Sprintf(cutCheckFormat, member, get, args, cruntime.CMemberRow, f.Name)
	case c != nil:
		return d.nestedCheck(nested{d.g.pl.FieldPosition(pos, f), get, args, member, d.viewGetter(k.of, f), view, f.Name, f.Optional}, c)
	case f.Enc == types.EncBits:
		return valueCheck(valueRead{listType, get, args, member, d.viewGetter(k.of, f), view, f.Name, f.Optional})
	}
	typ, _ := d.typed(t, d.g.pl.FieldPosition(pos, f))
	return valueCheck(valueRead{typ, get, args, member, d.viewGetter(k.of, f), view, f.Name, f.Optional}) + d.defineCheck(pos, args, view, f)
}

// defineCheck compares a ref D field's <f>Value member with its Get<F>Value, 0 in the view when the ref is absent (CS-20).
func (d *driver) defineCheck(pos, args, view string, f *ir.Field) string {
	if f.Type.Kind != types.Ref || ir.DefineTarget(f.Type) == nil {
		return ""
	}
	name := d.g.pl.ViewValueMember(f)
	get, member := d.g.pl.Getter(pos, f, cruntime.CValue), view+dot+name
	if !f.Optional {
		return fmt.Sprintf(defineCheckFormat, get, args, member, name)
	}
	return fmt.Sprintf(optDefineCheckFormat, d.fresh(elemVar), d.fresh(presentVar), get, args, member, name)
}

// valueCheck compares a scalar member with its getter; an optional one's presence too, through the view's Get<F>.
func valueCheck(r valueRead) string {
	if !r.opt {
		return fmt.Sprintf(valueCheckFormat, r.typ, r.get, r.args, eqText(r.typ, r.member, checkX), r.name)
	}
	return fmt.Sprintf(optValueCheckFormat, r.typ, r.get, r.args, r.viewGet, r.view, eqText(r.typ, checkX, checkY), r.name)
}

// dependentCheck compares a dependent member: its branch with Get<F>Branch, an optional one's presence through the
// view's Get<F>, then each arm through Get<F>As<B> and a define arm's value through Get<F>As<B>Value (CS-13, CS-20).
func (d *driver) dependentCheck(pos, args, view string, k checked, f *ir.Field) string {
	dep, ok := f.Type.Named.(*ir.Dependent)
	if !ok {
		d.malformed(f.Name)
		return ""
	}
	branch, member := d.g.pl.Getter(pos, f, cruntime.CBranch), view+dot+d.g.pl.ViewMember(f)
	arms := armRead{get: func(br *ir.Branch) string { return d.g.pl.Getter(pos, f, ir.BranchAs(br)) }, args: args, view: member, present: oneText, name: f.Name, dep: dep, values: true}
	if !f.Optional {
		return fmt.Sprintf(branchCheckFormat, member, branch, args, f.Name) + d.armChecks(arms)
	}
	x, y, a, c := d.fresh(elemVar), d.fresh(viewVar), d.fresh(presentVar), d.fresh(presentVar)
	arms.view, arms.present = y, a
	return fmt.Sprintf(optBranchCheckFormat, d.branchName(dep), x, d.viewName(dep), y, a, branch, args, c, d.viewGetter(k.of, f), view, f.Name, d.armChecks(arms))
}

// armChecks compare each arm of a dependent view with its getter: present exactly when the branch holds, and equal; a
// define arm's value too when r.values (CS-13, CS-20). Every arm is a leaf kind (E8017), so the leaf arms are all of them.
func (d *driver) armChecks(r armRead) string {
	var b strings.Builder
	for i, br := range r.dep.Branches {
		if _, leaf := leafPrints[br.Type.Kind]; !leaf {
			continue
		}
		holds, typ, x, a := fmt.Sprintf(armHoldsFormat, r.present, r.view, i), d.leafType(&br.Type), d.fresh(elemVar), d.fresh(presentVar)
		arm := r.view + caseMemberSep + d.g.pl.ViewBranchMember(br)
		fmt.Fprintf(&b, armCheckFormat, typ, x, a, r.get(br), r.args, holds, eqText(typ, x, arm), r.name+dot+d.g.pl.ViewBranchMember(br))
		if r.values && br.Type.Kind == types.Ref && ir.DefineTarget(br.Type) != nil {
			x, a, typ = d.fresh(elemVar), d.fresh(presentVar), intType(bits64, true)
			value := r.view + dot + d.g.pl.ViewBranchValueMember(br)
			fmt.Fprintf(&b, armCheckFormat, typ, x, a, r.get(br)+cruntime.CValue, r.args, holds, eqText(typ, x, value), r.name+dot+d.g.pl.ViewBranchValueMember(br))
		}
	}
	return b.String()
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
	switch {
	case d.viewless(c) && !n.opt: // no member (DECISIONS 780 (1))
		return ""
	case d.viewless(c): // its presence alone, by a reader without an out
		return fmt.Sprintf(optNoneCheckFormat, d.g.pl.Row(q), r, d.fresh(presentVar), n.get, n.args, n.viewGet, n.view, n.name)
	case !n.opt:
		return fmt.Sprintf(nestedCheckFormat, d.g.pl.Row(q), r, n.get, n.args, d.classChecks(q, handleArgs(r), n.member, c))
	}
	y, a, p := d.fresh(viewVar), d.fresh(presentVar), d.fresh(presentVar)
	checks := d.classChecks(q, handleArgs(r), y, c)
	return fmt.Sprintf(optNestedCheckFormat, d.g.pl.Row(q), r, d.viewName(c), y, a, n.get, n.args, p, n.viewGet, n.view, n.name, checks)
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
		return d.nestedCheck(nested{q, get, args, member, d.viewResultGetter(k.of, fn), view, fn.Name, opt}, c)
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
