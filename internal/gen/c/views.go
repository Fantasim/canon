package cgen

import (
	_ "embed"
	"fmt"
	"slices"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/struct.txt
	structText string
	//go:embed text/view_get.txt
	viewGetText string
)

// member is one member of a view: its C type and name, its alignment, its doc, and the field it holds when optional, whose presence bit its Get<F> reads (CS-20, CS-21).
type member struct {
	typ, name, doc string
	align          int
	opt            *ir.Field
}

// views writes each record's, variant's and dependent type's view, a type block each with its type stamp object, a view held by value after the views it holds (CODEGEN.md §8a.6 CS-20, CS-21; §8a.3 CS-04 rule 1; §2.7).
func (g *gen) views() error {
	done := map[ir.Type]bool{}
	for _, t := range g.p.Types {
		if err := g.view(t, done); err != nil {
			return fmt.Errorf(fmtWrap, err, t.QName())
		}
	}
	return nil
}

// view writes t's view once, after the views of this package it holds by value.
func (g *gen) view(t ir.Type, done map[ir.Type]bool) error {
	if done[t] || !viewed(t) {
		return nil
	}
	done[t] = true
	for _, dep := range g.heldByValue(t) {
		if err := g.view(dep, done); err != nil {
			return err
		}
	}
	switch x := t.(type) {
	case *ir.Record:
		return g.recordView(x)
	case *ir.Variant:
		return g.variantView(x)
	}
	return g.dependentView(t.(*ir.Dependent))
}

func viewed(t ir.Type) bool {
	switch t.(type) {
	case *ir.Record, *ir.Variant, *ir.Dependent:
		return true
	}
	return false
}

// heldByValue are the classes of this package whose views t's view holds by value: its fields' records, variants and dependent types that are no cut (CL-02), its cases'.
func (g *gen) heldByValue(t ir.Type) []ir.Type {
	var out []ir.Type
	add := func(class string, fields []*ir.Field) {
		for _, f := range fields {
			if n := f.Type.Named; n != nil && viewed(n) && ir.PkgOf(n) == g.p.Name && !g.cut(class, f) && !g.memberless(class, f) {
				out = append(out, n)
			}
		}
	}
	switch x := t.(type) {
	case *ir.Record:
		add(x.QName(), x.Fields)
	case *ir.Variant:
		for _, c := range x.Cases {
			add(x.QName()+qnameSep+c.Name, c.Fields)
		}
	}
	return out
}

// viewless reports a class whose view would hold no member, so it has none (log-2026-12-21): every field an input, a Never? or of such a record, and no stored result; a cut always holds a member, so a cycle ends.
func (g *gen) viewless(c class) bool {
	for _, f := range c.fields {
		if !g.memberless(c.qname, f) {
			return false
		}
	}
	return !slices.ContainsFunc(c.fns, func(fn *ir.ExportFn) bool { return fn.Kind != ir.FnTranslated })
}

// memberless reports a field with no view member: an input, a Never? (DECISIONS 747 (5)), or of a record with no view.
func (g *gen) memberless(qname string, f *ir.Field) bool {
	if f.Input != nil || f.Optional && f.Type.Kind == types.Never {
		return true
	}
	r, ok := f.Type.Named.(*ir.Record)
	return ok && !g.cut(qname, f) && g.viewless(class{r, r.QName(), r.Doc, r.Fields, r.Methods})
}

// cut reports a field of a recursive class held as a canon_rec handle, by the class graph clayout computes (CL-02, CS-17).
func (g *gen) cut(class string, f *ir.Field) bool {
	for _, c := range g.lay.Classes {
		if c.Name == class && slices.Contains(c.Cuts, f.Name) {
			return true
		}
	}
	return false
}

// class is a record or a case with fields as its view reads it: the class, its qualified name in the class graph, its doc, its fields and stored results.
type class struct {
	of     any
	qname  string
	doc    string
	fields []*ir.Field
	fns    []*ir.ExportFn
}

// recordView is a record's view block: the struct and its optional members' readers.
func (g *gen) recordView(r *ir.Record) error {
	if g.viewless(class{r, r.QName(), r.Doc, r.Fields, r.Methods}) {
		return nil // an empty record has no view struct and no Read (log-2026-12-21)
	}
	b := g.open(g.pl.ViewName(r))
	if err := g.classView(b, class{r, r.QName(), r.Doc, r.Fields, r.Methods}); err != nil {
		return err
	}
	g.close(b)
	return nil
}

// classView writes the view of a record or a case with fields into b: one member per field and stored result, of its getter's C type, ordered by alignment (8, 4, 2, 1; declaration order within), the presence bits last, then each optional member's Get<F> (CS-20, CS-21).
func (g *gen) classView(b *block, c class) error {
	ms, err := g.members(c)
	if err != nil {
		return err
	}
	name := g.pl.ViewName(c.of)
	optional := 0
	for _, m := range ms {
		if m.opt != nil {
			optional++
		}
	}
	slices.SortStableFunc(ms, func(a, x member) int { return x.align - a.align })
	if optional > 0 {
		ms = append(ms, member{typ: hasType, name: fmt.Sprintf(hasFormat, cruntime.CMemberHas, (optional+bitsPerByte-1)/bitsPerByte), align: 1})
	}
	if len(ms) == 0 {
		return fmt.Errorf(fmtEmpty, ErrUnbuilt, name) // C has no empty struct: a record of no field is a spec gap
	}
	var body writer
	for _, m := range ms {
		body.doc(1, m.doc)
		body.line(1, memberFormat, m.typ, m.name)
	}
	b.h.doc(0, c.doc)
	b.h.write(fmt.Sprintf(structText, name, body.String()))
	g.viewGetters(b, c, name, ms)
	return nil
}

// viewGetters write each optional member's Get<F>, bit i of has_ the i-th optional member in declaration order (CS-21).
func (g *gen) viewGetters(b *block, c class, view string, ms []member) {
	bit := 0
	for _, f := range c.fields {
		for _, m := range ms {
			if m.opt == f {
				b.h.write(fmt.Sprintf(viewGetText, g.pl.ViewGetter(c.of, f), view, m.typ, m.name, bit/bitsPerByte, 1<<(bit%bitsPerByte), cruntime.CMemberHas))
				bit++
			}
		}
	}
}

// members are a class's view members in declaration order: each field's (a cut a canon_rec, an optional one named <f>_ with a presence bit), a ref into a load.defines table's define value, then each stored result's (CS-17, CS-20, CS-21).
func (g *gen) members(c class) ([]member, error) {
	var out []member
	for _, f := range c.fields {
		if g.memberless(c.qname, f) {
			continue
		}
		ms, err := g.fieldMembers(c.qname, f)
		if err != nil {
			return nil, fmt.Errorf(fmtWrap, err, f.Name)
		}
		out = append(out, ms...)
	}
	for _, fn := range c.fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		m, err := g.resultMember(fn)
		if err != nil {
			return nil, fmt.Errorf(fmtWrap, err, fn.Name)
		}
		out = append(out, m)
	}
	return out, nil
}

// fieldMembers are field f's member, and its define value's for a ref into a load.defines table (CS-20).
func (g *gen) fieldMembers(qname string, f *ir.Field) ([]member, error) {
	m := member{name: g.pl.ViewMember(f), doc: f.Doc, typ: recType, align: alignPointer}
	if !g.cut(qname, f) {
		var err error
		if m.typ, m.align, err = g.cType(f.Type); err != nil {
			return nil, err
		}
	}
	if f.Optional {
		m.opt = f
	}
	out := []member{m}
	if f.Type.Kind == types.Ref && ir.DefineTarget(f.Type) != nil {
		out = append(out, member{typ: intType(bits64, true), name: g.pl.ViewValueMember(f), align: alignPointer})
	}
	return out, nil
}

// resultMember is a stored result's member: its value, or a finite-parameter method's cells as a canon_list (CS-20).
func (g *gen) resultMember(fn *ir.ExportFn) (member, error) {
	m := member{name: g.pl.ViewResultMember(fn), doc: fn.Doc, typ: listType, align: alignPointer}
	if len(fn.Params) > 0 {
		return m, nil
	}
	var err error
	m.typ, m.align, err = g.cType(fn.Result)
	return m, err
}

// variantView is a variant's view block: each case with fields' view, then the variant's union of them, as, beside its kind (CS-20).
func (g *gen) variantView(v *ir.Variant) error {
	b := g.open(g.pl.ViewName(v))
	var union []member
	for _, c := range v.Cases {
		cc := class{c, v.QName() + qnameSep + c.Name, c.Doc, c.Fields, c.Methods}
		if len(c.Fields) == 0 || g.viewless(cc) {
			continue
		}
		if err := g.classView(b, cc); err != nil {
			return err
		}
		union = append(union, member{typ: g.pl.ViewName(c), name: g.pl.ViewCaseMember(c)})
	}
	g.unionView(b, g.pl.ViewName(v), v.Doc, union, []member{{typ: g.pl.KindName(v), name: cruntime.CMemberKind}})
	g.close(b)
	return nil
}

// dependentView is a dependent type's view block: the union of its branches that are not Never, as, beside its branch; a branch that is a ref into a load.defines table carries its define value, <arm>Value, beside its key (CS-20; DECISIONS 747 (3)).
func (g *gen) dependentView(d *ir.Dependent) error {
	b := g.open(g.pl.ViewName(d))
	var union, values []member
	for _, br := range d.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		typ, _, err := g.cType(br.Type)
		if err != nil {
			return fmt.Errorf(fmtWrap, err, br.Name)
		}
		union = append(union, member{typ: typ, name: g.pl.ViewBranchMember(br)})
		if br.Type.Kind == types.Ref && ir.DefineTarget(br.Type) != nil {
			values = append(values, member{typ: intType(bits64, true), name: g.pl.ViewBranchValueMember(br)})
		}
	}
	g.unionView(b, g.pl.ViewName(d), d.Doc, union, append(values, member{typ: g.pl.BranchName(d), name: cruntime.CMemberBranch}))
	g.close(b)
	return nil
}

// unionView writes a view of a union as beside the members that follow it (a define arm's values, then the tag), the union left out when no member is held (CS-20).
func (g *gen) unionView(b *block, name, doc string, union, after []member) {
	var body writer
	if len(union) > 0 {
		body.text(1, unionOpen)
		for _, m := range union {
			body.line(unionDepth, memberFormat, m.typ, m.name)
		}
		body.line(1, unionCloseFormat, cruntime.CMemberAs)
	}
	for _, m := range after {
		body.line(1, memberFormat, m.typ, m.name)
	}
	b.h.doc(0, doc)
	b.h.write(fmt.Sprintf(structText, name, body.String()))
}
