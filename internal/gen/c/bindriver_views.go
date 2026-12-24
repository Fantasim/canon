package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A view read member by member (CODEGEN.md §8a.6 CS-20-CS-23, §8a.12 CBS-02-CBS-05).
var (
	//go:embed text/bindriver/check.txt
	bdCheckText string
	//go:embed text/bindriver/whole.txt
	bdWholeText string
	//go:embed text/bindriver/optional.txt
	bdOptionalText string
	//go:embed text/bindriver/optional_empty.txt
	bdOptionalEmptyText string
	//go:embed text/bindriver/rec.txt
	bdRecText string
)

// binSlot is a member of a view: its type, whether it is a canon_rec, a value of its own class's cycle (CS-17), its name, and for an optional one its Get<F> up to its out and its bit of has_.
type binSlot struct {
	t      *ir.TypeRef
	rec    bool
	x      string
	getter string
	has    string
}

// binClass is a record or a case being read: what the names of its view's members follow and the view its Get<F> take, its fields and its stored results.
type binClass struct {
	of          any
	prefix, arg string
	fields      []*ir.Field
	fns         []*ir.ExportFn
}

// named is the name of a function written once for the dump and once for the walk.
func named(name string) string { return fmt.Sprintf(bdNamedFormat, name) }

// dumpOnly is what a dump alone runs, "" for nothing.
func dumpOnly(text string) string {
	if text == "" {
		return ""
	}
	return fmt.Sprintf(bdCheckText, text)
}

// segment is recursive class c's position in the value being read (CN-04).
func (d *binDriver) segment(c ir.Type) string {
	return d.g.pl.SegmentPosition(d.g.pl.RootPosition(d.v), &d.v.Type, c)
}

// cut reports field f of class held as a canon_rec.
func (d *binDriver) cut(class any, f *ir.Field) bool {
	name := d.cases[class]
	if rec, ok := class.(*ir.Record); ok {
		name = rec.QName()
	}
	return d.g.cutClass(name, f)
}

// view is the function reading a view of class c, written once: a recursive one's at its segment's position (CL-02, CN-04).
func (d *binDriver) view(c ir.Type) string {
	outer := d.pos
	defer func() { d.pos = outer }()
	recursive := d.cycles.Recursive(c)
	if recursive {
		d.pos = d.segment(c)
	}
	name := named(d.pos + underscore + d.viewName(c))
	if d.done[name] {
		return name
	}
	d.done[name] = true
	if recursive {
		fmt.Fprintf(&d.fns, viewProtoFormat, name, d.typ, d.viewName(c))
	}
	body := ""
	switch x := c.(type) {
	case *ir.Record:
		body = d.members(binClass{x, viewPointer, viewPointerName, x.Fields, x.Methods})
	case *ir.Variant:
		body = d.kinds(x)
	}
	fmt.Fprintf(&d.fns, viewFnFormat, name, d.typ, d.viewName(c), body)
	return name
}

// kinds prints a variant's view: the case its kind names, then that case's members (CS-20).
func (d *binDriver) kinds(x *ir.Variant) string {
	at := d.pos
	defer func() { d.pos = at }()
	var b strings.Builder
	fmt.Fprintf(&b, kindSwitchFormat, d.kindName(x), d.fresh(kindVar), "", viewPointer+cruntime.CMemberKind)
	for i, cs := range x.Cases {
		fmt.Fprintf(&b, kindCaseFormat, d.kindMember(x, cs), i)
		member := viewPointer + cruntime.CMemberAs + dot + d.classPlan(x).ViewCaseMember(cs)
		d.pos, d.cases[cs] = d.g.pl.CasePosition(at, cs), x.QName()+qnameSep+cs.Name
		b.WriteString(blockOpenLine + d.members(binClass{cs, member + dot, addressMark + member, cs.Fields, cs.Methods}) + caseEndText)
	}
	return b.String() + kindDefaultText
}

// empty prints a record that holds nothing, which has no view (DECISIONS 780 (1)).
func (d *binDriver) empty(rec *ir.Record) string {
	return d.members(binClass{of: rec, fields: rec.Fields, fns: rec.Methods})
}

// holdsNothing reports a type whose values are such records.
func (d *binDriver) holdsNothing(t *ir.TypeRef) bool {
	rec, ok := t.Named.(*ir.Record)
	return ok && t.Kind == types.Record && d.viewless(rec)
}

// members prints a class's fields, then | and its stored results.
func (d *binDriver) members(c binClass) string {
	pl, p, bit := d.classPlan(c.of), d.pos, 0
	defer func() { d.pos = p }()
	getter := func(optional bool, fn string) (get, has string) {
		if !optional {
			return "", ""
		}
		bit++
		return fn + bdCallOpen + c.arg, fmt.Sprintf(bdHasFormat, c.prefix, (bit-1)/bitsPerByte, 1<<((bit-1)%bitsPerByte))
	}
	var b strings.Builder
	b.WriteString(putOpenBrace)
	for _, f := range c.fields {
		if f.Input != nil {
			continue
		}
		d.pos, d.mask = d.g.pl.FieldPosition(p, f), f.Enc == types.EncBits
		s := binSlot{t: &f.Type, rec: d.cut(c.of, f), x: c.prefix + pl.ViewMember(f)}
		if f.Type.Kind != types.Never {
			s.getter, s.has = getter(f.Optional, pl.ViewGetter(c.of, f))
		}
		b.WriteString(d.member(s) + putSpace + d.defined(&f.Type, s.x, c.prefix+pl.ViewValueMember(f), s.x+bdNoText))
	}
	d.mask = false
	bar := putBar
	for _, fn := range c.fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		b.WriteString(bar)
		bar, d.pos = "", p
		s := binSlot{t: bare(&fn.Result), x: c.prefix + pl.ViewResultMember(fn)}
		if len(fn.Params) > 0 {
			b.WriteString(d.cellsOf(fn, s.x) + putSpace)
			continue
		}
		d.pos = d.g.pl.StoredPosition(p, fn)
		if s.t.Kind != types.Never {
			s.getter, s.has = getter(fn.Result.Kind == types.Optional, pl.ViewResultGetter(c.of, fn))
		}
		b.WriteString(d.member(s) + putSpace)
	}
	return b.String() + putCloseBrace
}

// member prints one member: a required one, or what an optional one's Get<F> gives, agreeing with its has_ bit, an absent one's out and member zero (CS-20-CS-22).
func (d *binDriver) member(s binSlot) string {
	switch {
	case s.t.Kind == types.Never:
		return putNone
	case s.getter == "":
		return d.held(s, s.x)
	case d.holdsNothing(s.t):
		return fmt.Sprintf(bdOptionalEmptyText, s.getter, s.has, d.value(s.t, ""))
	}
	typ := d.memberType(s.t)
	if s.rec {
		typ = recType
	}
	y := d.fresh(checkY)
	return fmt.Sprintf(bdOptionalText, typ, y, d.fresh(outVar), s.getter, s.has, d.held(s, y), d.absent(s, y)+d.absent(s, s.x))
}

// held prints a present member x: a canon_rec's value through its class's ReadRec (CS-17).
func (d *binDriver) held(s binSlot, x string) string {
	if !s.rec {
		return d.value(s.t, x)
	}
	c := classOf(bare(s.t))
	return fmt.Sprintf(bdRecText, d.viewName(c), d.fresh(checkY), d.g.pl.Accessor(d.segment(c), cruntime.CReadRec), x, d.view(c))
}

// memberType is a member's C type.
func (d *binDriver) memberType(t *ir.TypeRef) string {
	if classOf(t) != nil || t.Kind == types.TypeApp {
		return d.viewName(t.Named)
	}
	if fixed, ok := fixedCTypes[t.Kind]; ok {
		return fixed.typ
	}
	return d.leafType(t)
}

// value prints a present value x of type t.
func (d *binDriver) value(t *ir.TypeRef, x string) string {
	switch {
	case d.holdsNothing(t):
		return d.empty(t.Named.(*ir.Record))
	case classOf(t) != nil:
		return fmt.Sprintf(viewCallFormat, d.view(t.Named), x)
	case t.Kind == types.TypeApp:
		return d.arms(t, x)
	case containedKinds[t.Kind]:
		return fmt.Sprintf(rowCallFormat, d.sequence(t), x)
	}
	return d.read(t, x) + d.across(t, x)
}

// read prints a leaf x, which a walk folds as its member holds it: a Bool, a literal union, an enum's or an id's number.
func (d *binDriver) read(t *ir.TypeRef, x string) string {
	folded := putIntFormat
	switch {
	case t.Kind == types.LitUnion:
		folded = putStrFormat
	case t.Kind == types.Ref && d.refKey(t) != nil:
		return putAt + d.read(d.refKey(t), x)
	case t.Kind != types.Bool && t.Kind != types.Enum && (t.Kind != types.Ref || d.refID(t) == ""):
		return d.leaf(t, x)
	}
	return fmt.Sprintf(bdWholeText, d.leaf(t, x), fmt.Sprintf(folded, x))
}

// arms prints a dependent value, and checks each arm's define value.
func (d *binDriver) arms(t *ir.TypeRef, x string) string {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		d.malformed(x)
		return ""
	}
	pl, branch := d.classPlan(dep), x+dot+cruntime.CMemberBranch
	var b, checks strings.Builder
	fmt.Fprintf(&b, branchFormat, d.branchName(dep), d.fresh(branchVar), "", branch)
	for i, br := range dep.Branches {
		if br.Type.Kind != types.Never {
			fmt.Fprintf(&b, viewArmFormat, i, d.read(&br.Type, x+caseMemberSep+pl.ViewBranchMember(br)))
		}
		checks.WriteString(d.defined(&br.Type, x+caseMemberSep+pl.ViewBranchMember(br), x+dot+pl.ViewBranchValueMember(br), fmt.Sprintf(bdOtherArmFormat, branch, i)))
	}
	return b.String() + branchDefaultText + checks.String()
}
