package gogen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binForeign writes this package's binary reader of each class of another package its values hold, in first-reach order (CODEGEN.md §2.8; D14): it reads the class's bytes into locals as this package's own readers read its classes, then builds the value with the owner's make hook. It is not cut, as decode_<pkg>_<T> is not (DECISIONS 435).
func (g *gen) binForeign() {
	for _, class := range g.names.Foreign().Read {
		switch x := class.(type) {
		case *ir.Record:
			g.binForeignClass(g.bodyOf(x), g.qualify(x.Pkg, g.names.RecordHook(x).Name))
		case *ir.Variant:
			g.binForeignVariant(x)
		case *ir.Case:
			v := g.variantOf[x]
			if v == nil {
				g.failf(ErrMalformed, caseNoVariantFormat, x.Name)
				continue
			}
			g.binForeignClass(g.caseBody(v, x), g.qualify(v.Pkg, g.names.CaseHook(v, x).CaseType))
		}
	}
}

// binForeignClass writes bin_<gopkg>_<T> of a record or case of another package: its fields read into a local struct of its hook's parameters, then *dst built by the hook.
func (g *gen) binForeignClass(b *body, hook string) {
	defer g.enter(b.owner)()
	defer g.withRT(b.pkg)()
	g.temps = 0
	name := g.names.BinReaderName(b.key)
	g.printf(binFuncOpenFormat, name, g.binForeignParams(b.goName), "")
	g.binForeignBody(b, hook, g.lc.Dst)
	g.body.WriteString(closeBrace + newline)
}

// binForeignParams are a foreign reader's parameters: the reader and the value it builds.
func (g *gen) binForeignParams(typ string) string {
	return g.lc.R + space + pointer + g.ownRT() + binReaderType + listSep + g.lc.Dst + space + pointer + typ
}

// binForeignBody reads b's fields and stored fns into a local struct of its hook's parameters, then sets *dst to the hook's value, judging its record-end values on the way.
func (g *gen) binForeignBody(b *body, hook, dst string) {
	params := g.hookParams(b)
	rec := &binRec{b: b, recv: g.lc.Out, later: g.local(localLater), areaAt: g.local(localAreaAt)}
	view := readerView{L: g.lc}
	for _, p := range params {
		view.Members = append(view.Members, readerField{p.name, p.typ})
	}
	if len(params) > 0 {
		g.exec(tmplReaderOut, view)
	}
	plan := binwire.PlanOf(b.fields, b.methods)
	units, areaUsed := g.binForeignUnits(b, plan, rec)
	if areaUsed {
		g.printf(binOffsetFormat, rec.areaAt, g.lc.R)
	}
	if plan.Bits > 0 {
		g.printf(binAreaFormat, g.local(localArea), g.lc.R, plan.Bits, binPairs(plan))
	}
	if rec.used {
		g.printf(varFormat, rec.later, binLaterType)
	}
	g.body.WriteString(strings.Join(units, ""))
	if rec.used {
		g.printf(binLaterCallFormat, rec.later)
	}
	args := make([]string, len(params))
	for i, p := range params {
		args[i] = g.lc.Out + dot + p.name
	}
	g.printf(cellStoreFormat, pointer+dst, hook+callArgs(args))
}

// binForeignUnits are a foreign class's reads in encoding order: its plan's slots, in the order of the class's own fields and fns, stored as its hook takes them.
func (g *gen) binForeignUnits(b *body, plan *binwire.Plan, rec *binRec) ([]string, bool) {
	own := &body{key: b.key, owner: b.owner, fields: binOwnFields(b), methods: binOwnFns(b), slots: b.slots, finite: b.finite, foreign: true, pkg: b.pkg, variant: b.variant}
	return g.binUnits(own, plan, rec)
}

// binOwnFields are the fields of b's class, in declaration order.
func binOwnFields(b *body) []*ir.Field {
	if b.fields != nil {
		return b.fields
	}
	switch x := b.key.(type) {
	case *ir.Record:
		return x.Fields
	case *ir.Case:
		return x.Fields
	}
	return nil
}

// binOwnFns are the export fns of b's class, in declaration order.
func binOwnFns(b *body) []*ir.ExportFn {
	if b.methods != nil {
		return b.methods
	}
	switch x := b.key.(type) {
	case *ir.Record:
		return x.Methods
	case *ir.Case:
		return x.Methods
	}
	return nil
}

// binForeignVariant writes bin_<gopkg>_<V> of another package's variant: the case's ordinal, then the case's fields read into the case's make hook.
func (g *gen) binForeignVariant(v *ir.Variant) {
	defer g.enter(v.QName())()
	defer g.withRT(v.Pkg)()
	g.temps = 0
	g.printf(binFuncOpenFormat, g.names.BinReaderName(v), g.binForeignParams(g.typeName(v)), "")
	var sb strings.Builder
	c := g.binOrdinal(&sb, len(v.Cases), binCaseKind, ir.TypeRef{Kind: types.Variant, Named: v}, nil)
	g.body.WriteString(sb.String())
	g.printf(switchTagFormat, c)
	for i, cs := range v.Cases {
		g.printf(caseFormat, strconv.Itoa(i))
		h := g.qualify(v.Pkg, g.names.CaseHook(v, cs).Name)
		if len(cs.Fields) == 0 {
			g.printf(cellStoreFormat, pointer+g.lc.Dst, h+callSuffix)
			continue
		}
		g.printf(binBlockOpen)
		g.binForeignBody(g.caseBody(v, cs), h, g.lc.Dst)
		g.printf(closeBrace)
	}
	g.body.WriteString(closeBrace + closeBrace + newline)
}

// binMembersTables writes members<Pkg><E> of each enum of another package a reader builds from an ordinal: that package's <E>Members(), collected once, in declaration order, retired members included (ADR-0028 D11).
func (g *gen) binMembersTables() {
	for _, e := range g.names.ForeignEnums() {
		name := g.names.MembersVar(e)
		if name == "" {
			continue
		}
		typ := g.typeName(e)
		members := g.qualify(e.Pkg, g.names.MembersName(g.names.TypeName(e)))
		fmt.Fprintf(&g.body, binMembersFormat, name, g.use(syncPkg, syncPkg), typ, g.use(slicesPkg, slicesPkg), members)
	}
}
