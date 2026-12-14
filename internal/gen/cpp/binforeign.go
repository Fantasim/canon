package cppgen

import (
	_ "embed"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of this package's readers of another package's classes (CODEGEN.md §2.8, §7.6; ADR-0028 §6.6).
var (
	//go:embed text/bin/foreign_open.txt
	binForeignOpenText string
	//go:embed text/bin/foreign_case.txt
	binForeignCaseText string
	//go:embed text/bin/foreign_empty_case.txt
	binForeignEmptyCaseText string
	//go:embed text/bin/foreign_decl.txt
	binForeignDeclText string
)

// binForeign reports a class of another package: its reader is this package's Read_<Pkg>_<T>, which builds it through its owner's make hook.
func (g *gen) binForeign(key any) bool {
	switch x := key.(type) {
	case *ir.Record:
		return x.Pkg != g.p.Name
	case *ir.Variant:
		return x.Pkg != g.p.Name
	case *ir.Case:
		return g.caseVariant(x) == nil
	}
	return false
}

// binForeignReaders writes, in an unnamed namespace, this package's reader of each class of another package its readers read, declared first, then defined in first-reach order: the class's bytes read as its own readers would into locals named after its members, then the value built through its owner's make hook (CODEGEN.md §2.8, §5.14). A dependent value is read where it stands.
func (g *gen) binForeignReaders() {
	var read []any
	for _, c := range g.pl.Foreign().Read {
		if _, dep := c.(*ir.Dependent); !dep {
			read = append(read, c)
		}
	}
	if len(read) == 0 {
		return
	}
	g.c.line(anonOpen)
	for _, c := range read {
		g.c.write(maybeUnused)
		g.c.textf(0, binForeignDeclText, g.pl.ReaderName(c), g.readClassName(c))
	}
	g.c.blank()
	for _, c := range read {
		prev := g.view
		leave := g.enter(g.readClassName(c))
		g.binForeignReader(c)
		leave()
		g.view = prev
	}
	g.c.line(anonClose)
	g.c.blank()
}

// binForeignReader writes the reader of one class of another package, whole (DECISIONS 435: a foreign reader is not cut).
func (g *gen) binForeignReader(c any) {
	u := g.pl.Foreign()
	g.c.printf(binForeignOpenText, g.pl.ReaderName(c), g.readClassName(c))
	switch x := c.(type) {
	case *ir.Record:
		g.view = x.Pkg
		h := g.written(g.pl.RecordHook(x))
		g.binForeignFields(class{rec: x}, x.Pkg, h.Name, h.Members)
	case *ir.Case:
		v := u.VariantOf(x)
		g.view = v.Pkg
		h := g.written(g.pl.CaseHook(v, x))
		g.binForeignFields(class{variant: v, cs: x}, v.Pkg, h.CaseType, h.Members)
	case *ir.Variant:
		g.view = x.Pkg
		g.binForeignVariant(x)
	}
	g.c.line(closeBrace)
	g.c.blank()
}

// binForeignFields reads a record's or case's bytes into locals, then sets out through the hook of package pkg named hook.
func (g *gen) binForeignFields(c class, pkg, hook string, members []ir.CppHookMember) {
	g.c.base-- // a free function's body: one level less than the access struct's members
	defer func() { g.c.base++ }()
	b := g.binClassParts(c, binRecv{})
	state := g.pl.ReadStateName(c.key())
	b.declare(g, state, false)
	g.hookLocals(depthTwo, members, "")
	b.open(g, state, false)
	g.c.write(strings.Join(b.units, ""))
	g.c.write(b.judge)
	g.c.linef(depthTwo, assignFormat, outVar, g.makeCall(pkg, hook, movedLocals(members, "")))
	g.c.linef(depthTwo, returnTrue)
}

// binForeignVariant reads a variant's case ordinal (`case`), then the case's fields into locals, and sets out through the case's hook (BINARY.md §4.6, CODEGEN.md §5.14).
func (g *gen) binForeignVariant(v *ir.Variant) {
	typ := quote(canonType(ir.TypeRef{Kind: types.Variant, Named: v}))
	g.c.textf(1, binVariantOpenText, len(v.Cases), typ)
	for i, cs := range v.Cases {
		h := g.written(g.pl.CaseHook(v, cs))
		if len(cs.Fields) == 0 {
			g.c.textf(1, binForeignEmptyCaseText, i, outVar, g.makeCall(v.Pkg, h.Name, nil))
			continue
		}
		g.c.textf(1, binForeignCaseText, i)
		g.c.base++
		g.binForeignFields(class{variant: v, cs: cs}, v.Pkg, h.Name, h.Members)
		g.c.base--
		g.c.linef(1, closeBrace)
	}
	g.c.textf(1, binVariantCloseText, typ)
}
