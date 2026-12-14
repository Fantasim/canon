package cppgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binSite is where a value a reader reads stands, statically (BINARY.md §6.5): its owner, its field and the levels below it.
type binSite struct {
	owner, field string
	levels       []binwire.Level
}

// text is the site as binwire.SiteOf writes it.
func (s binSite) text() string { return binwire.SiteOf(s.owner, s.field, s.levels) }

// below is the site one level further down, the levels its own.
func (s binSite) below(l binwire.Level) binSite {
	return binSite{owner: s.owner, field: s.field, levels: append(slices.Clone(s.levels), l)}
}

// siteTemplate is the raw template of E8154's variant named variant, copied from diag, as a C++ literal: never typed, never rendered (ADR-0028 §6.3).
func (g *gen) siteTemplate(variant string) string {
	vs := diag.E8154.Def().Variants
	i := slices.IndexFunc(vs, func(v diag.Variant) bool { return v.Name == variant })
	if i < 0 {
		g.malformed(variant, g.at)
		return cppInvalid
	}
	return quote(vs[i].Template)
}

// binOwner is a record's or variant's name in a site: bare in this package, else qualified (BINARY.md §6.5).
func (g *gen) binOwner(pkg, name string) string {
	if pkg == g.p.Name || pkg == "" {
		return name
	}
	return pkg + qnameSep + name
}

// canonType is t's canonical type text in a refusal (ERRORS.md §1.3 `Type`), as binwire writes it: a basic name, a qualified declaration, a literal union over its base, a dependent type's static view `F(*)`.
func canonType(t ir.TypeRef) string {
	switch n := t.Named.(type) {
	case *ir.Enum:
		return n.Pkg + qnameSep + n.Name
	case *ir.Record:
		return n.Pkg + qnameSep + n.Name
	case *ir.Variant:
		return n.Pkg + qnameSep + n.Name
	case *ir.Dependent:
		return n.Pkg + qnameSep + n.Name + fmt.Sprintf(parenFormat, derefStar)
	}
	if t.Kind == types.LitUnion && t.Elem != nil {
		return canonUnion(t)
	}
	if t.Kind == types.Ref && t.Ref != nil {
		return canonRef(t.Ref)
	}
	return basicOf(t).String()
}

// canonUnion is a literal union's text: its base, its refinement, then each literal quoted (TYPES.md §13.2).
func canonUnion(t ir.TypeRef) string {
	var b strings.Builder
	b.WriteString(canonType(*t.Elem))
	if r := ir.RangeText(t.Elem); r != "" {
		fmt.Fprintf(&b, parenFormat, r)
	}
	for _, l := range t.Literals {
		b.WriteString(binUnionSep + types.QuoteString(l))
	}
	return b.String()
}

// canonRef is a ref type's text as types.RefType writes it.
func canonRef(r *ir.RefTarget) string {
	c := &types.Collection{Kind: types.CollLet, Pkg: r.Pkg, Name: r.Value, FieldPath: r.Path}
	if r.Value == "" && r.Elem != nil {
		c = &types.Collection{Kind: types.CollLet, Name: r.Elem.QName()}
	}
	return (&types.RefType{Target: c}).String()
}

// basicOf is an integer, Duration, Float or String type's basic form.
func basicOf(t ir.TypeRef) types.Basic {
	return types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed}
}

// codeBasic is a coded id's code type.
func codeBasic(set *ir.IDSet) types.Basic {
	return types.Basic{K: types.Int, Bits: set.Bits, Signed: set.Signed}
}
