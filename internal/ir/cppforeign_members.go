package ir

import (
	"cmp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// memberLocal is a local or parameter gen/cpp builds on a member's storage name, the Canon name of a field or stored fn: the prefix and the member, numbered when a block depth follows the prefix, for the member's origin (CODEGEN.md §7.9 (TIDY fixed locals)): foreignDerived, a Canon rename of the source clears it.
type memberLocal struct {
	prefix, member, origin string
	numbered               bool
	item                   any
}

// spells reports name spelled as l: prefix and member, or, numbered, prefix, a decimal number, `_` and the member.
func (l memberLocal) spells(name string) bool {
	if !l.numbered {
		return name == l.prefix+l.member
	}
	rest, ok := strings.CutSuffix(name, underscore+l.member)
	return ok && numbered(rest, l.prefix)
}

// memberLocals are the locals and parameters pl's generator names after a member outside a translated body: a reader's locals, a pairs slot's of another package's record, a types-mode built default's static, a baked literal block's of another package's class.
func (pl *CppNamePlan) memberLocals() []memberLocal {
	var out []memberLocal
	if !pl.baked() {
		for _, c := range readClasses(pl.foreign) {
			out = append(out, pl.hookLocals(c, "", false)...)
		}
	}
	if pl.decodes() { // a binary file writes no pairs slot
		out = append(out, pl.slotLocals()...)
	}
	for _, c := range pl.blockRoots() {
		v, _ := c.(*Variant)
		for _, cc := range classAndCases(c) {
			out = append(out, pl.ownedLocals(cc, v, cppBlockPrefix, true)...)
		}
	}
	return append(out, pl.keptLocals()...)
}

// hookLocals are the locals named prefix + each member of class's make hook, the hook's own package laying it out.
func (pl *CppNamePlan) hookLocals(class any, prefix string, numbered bool) []memberLocal {
	return pl.ownedLocals(class, nil, prefix, numbered)
}

// ownedLocals are hookLocals of class, owner the variant of a case the emit's foreign use does not name (nil otherwise).
func (pl *CppNamePlan) ownedLocals(class any, owner *Variant, prefix string, numbered bool) []memberLocal {
	variantOf := func(c *Case) *Variant { return cmp.Or(owner, pl.caseVariant(c)) }
	pkg := pl.classPackage(class)
	if c, ok := class.(*Case); ok && variantOf(c) != nil {
		pkg = variantOf(c).Pkg
	}
	var out []memberLocal
	for _, m := range pl.hookMembers(class, pkg) {
		var name string
		if m.Field != nil {
			name = m.Field.Name
		} else {
			name = m.Fn.Name
		}
		l := memberLocal{prefix: prefix, member: m.Member, origin: classQName(class, variantOf) + qnameSep + name, numbered: numbered}
		out = append(out, l)
		if m.DefineMember != "" {
			l.member = m.DefineMember
			out = append(out, l)
		}
	}
	return out
}

// classPackage is the package of a class, a case's its variant's.
func (pl *CppNamePlan) classPackage(class any) string {
	if c, ok := class.(*Case); ok {
		if v := pl.caseVariant(c); v != nil {
			return v.Pkg
		}
		return pl.p.Name
	}
	return pl.foreign.classPkg(class)
}

// caseVariant is a case's variant, of this package or of another the emit reads or writes.
func (pl *CppNamePlan) caseVariant(c *Case) *Variant {
	return cmp.Or(ownVariants(pl.p)[c], pl.foreign.VariantOf(c))
}

// memberOrigin is the qualified Canon name of class's member name.
func (pl *CppNamePlan) memberOrigin(class any, name string) string {
	return classQName(class, pl.caseVariant) + qnameSep + name
}

// slotLocals are the e_<member> locals of a pairs slot holding another package's record, in a decoder of the emit.
func (pl *CppNamePlan) slotLocals() []memberLocal {
	var out []memberLocal
	for _, c := range append(pl.classes(), readClasses(pl.foreign)...) {
		fields, _ := classBody(c)
		for _, f := range fields {
			if rec := pairsRecord(f); rec != nil && rec.Pkg != pl.p.Name {
				out = append(out, pl.hookLocals(rec, cppSlotPrefix, false)...)
			}
		}
	}
	return out
}

// pairsRecord is the record a pairs field's slots hold, nil for another field.
func pairsRecord(f *Field) *Record {
	if f.Pairs == nil || f.Type.Elem == nil || f.Type.Elem.Kind != types.Record {
		return nil
	}
	rec, _ := f.Type.Elem.Named.(*Record)
	return rec
}

// keptDefault reports a field whose types-mode decoder builds its default, holding a record, into a static once (CODEGEN.md §5.13; DECISIONS 386).
func keptDefault(f *Field) bool {
	_, none := f.Default.(*value.None)
	return f.Input == nil && f.Default != nil && !none && HoldsRecordValue(f.Default)
}

// keptField is a field whose types-mode decoder builds its default into a static, with the class the decoder reads.
type keptField struct {
	class any
	f     *Field
}

// keptFields are the fields of the emit's decoded classes, this package's and those its readers read, whose default a types-mode decoder builds.
func (pl *CppNamePlan) keptFields() []keptField {
	if pl.e.Mode != ModeTypes {
		return nil
	}
	var out []keptField
	for _, c := range append(pl.classes(), readClasses(pl.foreign)...) {
		fields, _ := classBody(c)
		for _, f := range fields {
			if keptDefault(f) {
				out = append(out, keptField{c, f})
			}
		}
	}
	return out
}

// keptLocals are the dk_<member> statics of a types-mode decoder's default holding a record (CODEGEN.md §5.13; DECISIONS 386), at the field when it is this package's.
func (pl *CppNamePlan) keptLocals() []memberLocal {
	var out []memberLocal
	for _, k := range pl.keptFields() {
		l := memberLocal{prefix: cppKeptPrefix, member: pl.Member(k.f.Name), origin: pl.memberOrigin(k.class, k.f.Name)}
		if slices.Contains(pl.classes(), k.class) {
			l.item = k.f
		}
		out = append(out, l)
	}
	return out
}

// blockRoots are the classes of another package a baked literal or a built default fills through its make hook, each once: the emit's written classes and every class of another package a kept default's type reaches (baked_foreign.go fillForeign).
func (pl *CppNamePlan) blockRoots() []any {
	out := slices.Clone(pl.foreign.Written)
	seen := map[any]bool{}
	for _, k := range pl.keptFields() {
		out = pl.reachedClasses(k.f.Type, seen, out)
	}
	return out
}

// reachedClasses adds to out every class of another package t holds, a variant whole, through elements, keys, optionals and the fields of the classes it reaches.
func (pl *CppNamePlan) reachedClasses(t TypeRef, seen map[any]bool, out []any) []any {
	var classes []any
	walkTypeRef(t, func(x TypeRef) { classes = cppClassesOf(x, classes) })
	for _, c := range classes {
		if seen[c] {
			continue
		}
		seen[c] = true
		if PkgOf(c.(Type)) != pl.p.Name && !slices.Contains(out, c) {
			out = append(out, c)
		}
		for _, cc := range classAndCases(c) {
			fields, _ := classBody(cc)
			for _, f := range fields {
				out = pl.reachedClasses(f.Type, seen, out)
			}
		}
	}
	return out
}

// memberDeclared are the project's #define names that spell a memberLocal of pl, in name order: foreignDerived names pl declares for the member's origin (CODEGEN.md §7.9 (TIDY fixed locals)).
func (s *stage) memberDeclared(pl *CppNamePlan) []declaredName {
	if len(s.projectDefines()) == 0 {
		return nil
	}
	locals := pl.memberLocals()
	var out []declaredName
	for _, name := range s.sortedDefines() {
		for _, l := range locals {
			if l.spells(name) {
				out = append(out, declaredName{name: name, origin: l.origin, item: l.item, note: foreignNote{derived: true}})
			}
		}
	}
	return out
}
