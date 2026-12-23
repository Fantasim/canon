package cgen

import (
	_ "embed"
	"fmt"
	"slices"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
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

// member is one member of a view: its C type and name, its alignment, its doc, and when optional its presence bit and the Get<F> that reads it (CS-20, CS-21).
type member struct {
	typ, name, doc string
	align          int
	bit            int
	getter         string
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

// heldByValue are the classes of this package whose views t's view holds by value: its fields' records, variants and dependent types that are no cut (CL-02), its stored results' and its cases'.
func (g *gen) heldByValue(t ir.Type) []ir.Type {
	var held []ir.Type
	switch x := t.(type) {
	case *ir.Record:
		held = g.memberTypes(x.QName(), x.Fields, x.Methods)
	case *ir.Variant:
		for _, c := range x.Cases {
			held = append(held, g.memberTypes(x.QName()+qnameSep+c.Name, c.Fields, c.Methods)...)
		}
	}
	return slices.DeleteFunc(held, func(n ir.Type) bool { return n == nil || !viewed(n) || ir.PkgOf(n) != g.p.Name })
}

// memberTypes are the declared types, nil for one of none, of the members the view of class holds by value: its fields' and its stored results'.
func (g *gen) memberTypes(class string, fields []*ir.Field, fns []*ir.ExportFn) []ir.Type {
	var out []ir.Type
	for _, f := range fields {
		if !g.cut(class, f) && !g.memberless(class, f) {
			out = append(out, f.Type.Named)
		}
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated && len(fn.Params) == 0 {
			out = append(out, bare(&fn.Result).Named)
		}
	}
	return out
}

// viewless reports a class whose view would hold nothing, so it has none (log-2026-12-21): no field holds a member or a presence bit (every one an input, a Never?, or a required field of such a record) and no stored result writes one; a cut always holds a member, so a cycle ends.
func (g *gen) viewless(c class) bool {
	for _, f := range c.fields {
		if f.Input == nil && (!f.Optional || f.Type.Kind != types.Never) && (f.Optional || !g.memberless(c.qname, f)) {
			return false
		}
	}
	return !slices.ContainsFunc(c.fns, func(fn *ir.ExportFn) bool { return fn.Kind != ir.FnTranslated && !neverResult(fn) })
}

// neverResult reports a stored result of type Never?, which writes nothing (DECISIONS 747 (5), (7)).
func neverResult(fn *ir.ExportFn) bool {
	return fn.Result.Kind == types.Optional && (fn.Result.Elem == nil || fn.Result.Elem.Kind == types.Never)
}

// memberless reports a field with no view member: an input, a Never? (DECISIONS 747 (5)), or of a record with no view.
func (g *gen) memberless(qname string, f *ir.Field) bool {
	if f.Input != nil || f.Optional && f.Type.Kind == types.Never {
		return true
	}
	r, ok := f.Type.Named.(*ir.Record)
	return ok && !g.cut(qname, f) && g.viewless(class{r, r.QName(), r.Doc, r.Fields, r.Methods})
}

// cut reports a field of a recursive class held as a canon_rec handle, by the class graph clayout computes (CL-02, CS-17):
// this package's, or the graph of the owner's classes this package reaches (CS-16), a cut being a rule of the type.
func (g *gen) cut(class string, f *ir.Field) bool {
	if cutIn(g.lay, class, f) {
		return true
	}
	for _, fp := range g.foreign { //canon:unordered a class is one package's, so at most one layout holds it
		if fp != nil && cutIn(fp.lay, class, f) {
			return true
		}
	}
	return false
}

// cutIn reports a cut field f of class in layout lay.
func cutIn(lay *clayout.Package, class string, f *ir.Field) bool {
	if lay == nil {
		return false
	}
	return slices.ContainsFunc(lay.Classes, func(c *clayout.Class) bool { return c.Name == class && slices.Contains(c.Cuts, f.Name) })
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
	ms, err := g.sortedMembers(c)
	if err != nil {
		return err
	}
	name := g.pl.ViewName(c.of)
	var body writer
	for _, m := range ms {
		body.doc(1, m.doc)
		body.line(1, memberFormat, m.typ, m.name)
	}
	b.h.doc(0, c.doc)
	b.h.write(fmt.Sprintf(structText, name, body.String()))
	for _, m := range ms {
		if m.getter != "" {
			b.h.write(fmt.Sprintf(viewGetText, m.getter, name, m.typ, m.name, m.bit/bitsPerByte, 1<<(m.bit%bitsPerByte), cruntime.CMemberHas))
		}
	}
	return nil
}

// sortedMembers are a class's view members in their order: by alignment (8, 4, 2, 1; declaration order within), then has_ when a presence bit is held (CS-20, CS-21).
func (g *gen) sortedMembers(c class) ([]member, error) {
	ms, bits, err := g.members(c)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(ms, func(a, x member) int { return x.align - a.align })
	if bits > 0 {
		ms = append(ms, member{typ: hasType, name: fmt.Sprintf(hasFormat, cruntime.CMemberHas, (bits+bitsPerByte-1)/bitsPerByte), align: 1, bit: -1})
	}
	return ms, nil
}

// members are a class's view members in declaration order and the presence bits it holds: each field's (a cut a canon_rec, an optional one named <f>_ with the next bit; an optional field of an empty record its bit alone, DECISIONS 748 (3)), a ref into a load.defines table's define value, then each stored result's (an optional one's with the next bit, a Never? one nothing; DECISIONS 747 (7)) (CS-17, CS-20, CS-21).
func (g *gen) members(c class) ([]member, int, error) {
	out, bits, err := g.fieldsMembers(c)
	if err != nil {
		return nil, 0, err
	}
	for _, fn := range c.fns {
		if fn.Kind == ir.FnTranslated || neverResult(fn) {
			continue
		}
		m, err := g.resultMember(c, fn, &bits)
		if err != nil {
			return nil, 0, fmt.Errorf(fmtWrap, err, fn.Name)
		}
		out = append(out, m)
	}
	return out, bits, nil
}

// fieldMembers are field f's member, its presence bit and reader when optional, and its define value's for a ref into a load.defines table (CS-20, CS-21).
func (g *gen) fieldMembers(c class, f *ir.Field, bit int) ([]member, error) {
	m := member{name: g.pl.ViewMember(f), doc: f.Doc, typ: recType, align: alignPointer, bit: bit}
	if !g.cut(c.qname, f) || classOf(bare(&f.Type)) == nil { // a collection of the class is its handle (CS-17)
		var err error
		if m.typ, m.align, err = g.cType(f.Type); err != nil {
			return nil, err
		}
	}
	if bit >= 0 {
		m.getter = g.pl.ViewGetter(c.of, f)
	}
	out := []member{m}
	if f.Type.Kind == types.Ref && ir.DefineTarget(f.Type) != nil {
		out = append(out, member{typ: intType(bits64, true), name: g.pl.ViewValueMember(f), align: alignPointer, bit: -1})
	}
	return out, nil
}

// resultMember is a stored result's member: a finite-parameter method's cells as a canon_list, else its value, an optional one's unwrapped with the next presence bit and its reader (CS-20, CS-21; DECISIONS 747 (7)).
func (g *gen) resultMember(c class, fn *ir.ExportFn, bits *int) (member, error) {
	m := member{name: g.pl.ViewResultMember(fn), doc: fn.Doc, typ: listType, align: alignPointer, bit: -1}
	if len(fn.Params) > 0 {
		return m, nil
	}
	res := fn.Result
	if res.Kind == types.Optional {
		res, m.bit, m.getter = *res.Elem, *bits, g.pl.ViewResultGetter(c.of, fn)
		*bits++
	}
	var err error
	m.typ, m.align, err = g.cType(res)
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

// fieldsMembers are the members of a class's fields in declaration order and the presence bits they hold.
func (g *gen) fieldsMembers(c class) ([]member, int, error) {
	var out []member
	bits := 0
	for _, f := range c.fields {
		if f.Input != nil || f.Optional && f.Type.Kind == types.Never {
			continue
		}
		bit := -1
		if f.Optional {
			bit, bits = bits, bits+1
		}
		if g.memberless(c.qname, f) {
			continue
		}
		ms, err := g.fieldMembers(c, f, bit)
		if err != nil {
			return nil, 0, fmt.Errorf(fmtWrap, err, f.Name)
		}
		out = append(out, ms...)
	}
	return out, bits, nil
}
