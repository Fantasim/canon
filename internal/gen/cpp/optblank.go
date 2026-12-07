package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of detail::<P>NoDefaults, the tag a writer builds a class with, skipping opt_t()'s defaults (CODEGEN.md §5.14, §7.2).
var (
	//go:embed text/no_defaults.txt
	noDefaultsText string
)

// ctorDefaults reports optionals among which one starts present through opt_t's constructor (CODEGEN.md §7.2).
func ctorDefaults(ms []optMember) bool {
	return slices.ContainsFunc(ms, func(m optMember) bool { return m.ctor != nil })
}

// optAlign is the alignment of an opt_t holding ms: its widest member's, its presence bytes' at least.
func optAlign(ms []optMember) int {
	align := alignByte
	for _, m := range ms {
		align = max(align, m.align)
	}
	return align
}

// noDefaultsTag is detail::<P>NoDefaults as a class body of this package names it.
func (g *gen) noDefaultsTag() string { return detailPrefix + g.pl.NoDefaultsName(g.p.Name) }

// blankClass reports a class of this package whose default constructor runs an opt_t() record or variant default, its own or one a member it holds by value runs (blankOf): every writer builds it through detail::<P>NoDefaults::New, its private NoDefaults constructor, instead, so a default never re-enters itself through a class holding it (CODEGEN.md §5.14, §7.2).
func (g *gen) blankClass(named any) bool {
	if b, ok := g.blanks[named]; ok {
		return b
	}
	g.blanks[named] = false // a class reached again while computed holds itself through a std::unique_ptr or a container, which builds none
	b := g.blankOf(named)
	g.blanks[named] = b
	return b
}

// blankOf is blankClass computed: a record's or case's NoDefaults initialisers, a variant's first case, which its default constructor builds; a dependent type's branches hold no class (E8017), and another package's classes are built by their own package's hooks, which never reach this one.
func (g *gen) blankOf(named any) bool {
	switch x := named.(type) {
	case *ir.Record:
		return x.Pkg == g.p.Name && len(g.blankInits(class{rec: x})) > 0
	case *ir.Case:
		v := g.caseVariant(x)
		return v != nil && len(g.blankInits(class{variant: v, cs: x})) > 0
	case *ir.Variant:
		return x.Pkg == g.p.Name && len(x.Cases) > 0 && len(x.Cases[0].Fields) > 0 && g.blankClass(x.Cases[0])
	}
	return false
}

// caseVariant is the variant of this package that case cs belongs to, nil for another package's.
func (g *gen) caseVariant(cs *ir.Case) *ir.Variant {
	for _, t := range g.p.Types {
		if v, ok := t.(*ir.Variant); ok && v.Pkg == g.p.Name && slices.Contains(v.Cases, cs) {
			return v
		}
	}
	return nil
}

// blankValue reports t, held by value, a blankClass: a record or a variant.
func (g *gen) blankValue(t ir.TypeRef) bool {
	return (t.Kind == types.Record || t.Kind == types.Variant) && g.blankClass(t.Named)
}

// blankInits are the initialisers of a record's or case's NoDefaults constructor, in its members' order (storageOrder): opt without opt_t()'s defaults when they store one, and every member holding a blankClass by value, a field, a stored result or a lookup's cells, built through New; none for a class its default constructor builds without running a default.
func (g *gen) blankInits(c class) []member {
	var out []member
	if opts := g.optMembers(c); ctorDefaults(opts) {
		out = append(out, member{fmt.Sprintf(helperFormat, ir.CppOptMember, fmt.Sprintf(valueInitFormat, g.noDefaultsTag())), optAlign(opts)})
	}
	fields, fns := c.shape()
	for _, f := range fields {
		if !f.Optional && f.Input == nil {
			out = g.blankMember(out, f.Name, f.Type, 0)
		}
	}
	for _, fn := range fns {
		t, optional := resultType(fn.Result)
		switch {
		case optional:
		case fn.Kind == ir.FnPrecomputed:
			out = g.blankMember(out, fn.Name, t, 0)
		case fn.Kind == ir.FnLookup && g.blankValue(t):
			out = g.blankMember(out, fn.Name, t, cellCount(g.domains(fn)))
		}
	}
	return storageOrder(out)
}

// blankMember appends member canon's NoDefaults initialiser when it holds t, a blankClass, by value: one built through New, or, for a lookup's cells, that many.
func (g *gen) blankMember(out []member, canon string, t ir.TypeRef, cells int) []member {
	if !g.blankValue(t) {
		return out
	}
	m, err := g.member(canon)
	g.fail(err)
	return append(out, member{fmt.Sprintf(helperFormat, m, g.blankValueExpr(g.globalStorage(t, false), t, cells)), g.alignOf(t)})
}

// blankValueExpr is t of storage, held by value, as a writer builds it: through New for a blankClass, cells of them for a lookup's cells; "" for any other.
func (g *gen) blankValueExpr(storage string, t ir.TypeRef, cells int) string {
	switch {
	case !g.blankValue(t):
		return ""
	case cells > 0:
		return fmt.Sprintf(blankCellsFormat, g.own()+g.noDefaultsTag(), ir.CppNoDefaultsNew, storage, cells)
	}
	return g.blankExpr(storage, t.Named)
}

// blankExpr is a value of class storage named as a writer builds it, detail::<P>NoDefaults::New<storage>() for a blankClass; "" for any other, which its default constructor builds.
func (g *gen) blankExpr(storage string, named any) string {
	if !g.blankClass(named) {
		return ""
	}
	return fmt.Sprintf(blankNewFormat, g.own()+g.noDefaultsTag(), ir.CppNoDefaultsNew, storage)
}

// blankInit is the initialiser of a local or member of class storage named: = New<storage>() for a blankClass, init for any other.
func (g *gen) blankInit(storage string, named any, init string) string {
	if e := g.blankExpr(storage, named); e != "" {
		return fmt.Sprintf(initValueFormat, e)
	}
	return init
}

// resizeArgs are a resize's arguments for n elements of class storage named: n, then, for a blankClass, the element it copies in.
func (g *gen) resizeArgs(n int, storage string, named any) string {
	return strconv.Itoa(n) + g.blankArg(storage, named)
}

// blankArg is the argument a sized vector of class storage named takes after its size, the element it copies in: ", " + New<storage>() for a blankClass, "" for any other.
func (g *gen) blankArg(storage string, named any) string {
	if e := g.blankExpr(storage, named); e != "" {
		return listSep + e
	}
	return ""
}

// entriesArgs are the arguments of a map's n entries of values of type vt: n, then, for a blankClass, the entry each copies, its key value-initialised.
func (g *gen) entriesArgs(n int, vt ir.TypeRef) string {
	if e := g.blankExpr(g.storage(vt), vt.Named); e != "" {
		return strconv.Itoa(n) + listSep + openBrace + initBraces + listSep + e + closeBrace
	}
	return strconv.Itoa(n)
}

// noDefaultsDecl defines detail::<P>NoDefaults after the access and make structs' declarations when a class of the package needs it (CODEGEN.md §7.2).
func (g *gen) noDefaultsDecl() {
	for _, c := range g.declared() {
		if (c.rec != nil || c.cs != nil) && ctorDefaults(g.optMembers(c)) {
			g.h.printf(noDefaultsText, g.pl.NoDefaultsName(g.p.Name), ir.CppNoDefaultsNew)
			return
		}
	}
}

// blankDefault declares a blankClass's default constructor, public, which the NoDefaults one would otherwise suppress (CODEGEN.md §5.4).
func (g *gen) blankDefault(name string, named any) {
	if g.blankClass(named) {
		g.h.linef(1, defaultCtorFormat, name)
	}
}

// blankCtor writes a blankClass's private NoDefaults constructor, befriending detail::<P>NoDefaults, whose New calls it: inits built without opt_t()'s defaults, every other member initialised as the default constructor does (CODEGEN.md §5.14, §7.2).
func (g *gen) blankCtor(name string, inits []member) {
	if len(inits) == 0 {
		return
	}
	decls := make([]string, len(inits))
	for i, m := range inits {
		decls[i] = m.decl
	}
	g.h.linef(1, friendAccessFormat, g.pl.NoDefaultsName(g.p.Name))
	g.h.linef(1, noDefaultsCtorFormat, name, g.noDefaultsTag(), strings.Join(decls, listSep))
}

// alternativeInits are a variant's NoDefaults initialiser when its first case, of storage first, is a blankClass: its std::variant holding that case built through New, which its converting constructor stores, the cases being distinct classes.
func (g *gen) alternativeInits(first string, named any) []member {
	e := g.blankExpr(first, named)
	if e == "" {
		return nil
	}
	return []member{{fmt.Sprintf(helperFormat, ir.CppVariantMember, e), alignWord}}
}

// variantBlankCtor writes a variant's NoDefaults constructor when its first case is a blankClass.
func (g *gen) variantBlankCtor(name string, v *ir.Variant) {
	if !g.blankClass(v) {
		return
	}
	var first string
	g.fromGlobal(func() { first = g.caseName(v, v.Cases[0]) })
	g.blankCtor(name, g.alternativeInits(first, v.Cases[0]))
}
