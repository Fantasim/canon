package tsgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binSite is where a value is read, statically (BINARY.md §6.5): its owner and field, the levels below them, whether TypeScript holds its integers as bigints and its Durations too (CODEGEN.md §4.1), the record or case whose end judges what it reads there, or, inside a dependent value's arm, the numbering of what its record judges.
type binSite struct {
	owner, field string
	levels       []binwire.Level
	big, dur     bool
	class        *binClass
	nest         *binNest
}

// text is the site's text, from binwire.SiteOf: written by the generator, never built at run time.
func (s binSite) text() string { return binwire.SiteOf(s.owner, s.field, s.levels) }

// down is the site one level into a collection.
func (s binSite) down(l binwire.Level) binSite {
	s.levels = append(slices.Clone(s.levels), l)
	return s
}

// binTemplate is variant's E8154 template, quoted, as diag holds it (ERRORS.md; D-BINTEXTS); a variant E8154 lacks is malformed.
func (g *gen) binTemplate(variant string) string {
	def := diag.E8154.Def()
	i := slices.IndexFunc(def.Variants, func(v diag.Variant) bool { return v.Name == variant })
	if i < 0 {
		g.failf(ErrMalformed, malformedBinVariant, variant, g.at)
		return emptyString
	}
	return quote(def.Variants[i].Template)
}

// binFail is the statement refusing, when cond holds, with variant's template at the byte at, the site and args.
func (g *gen) binFail(cond, at, variant string, s binSite, args ...string) string {
	all := append([]string{binFile, at, g.binTemplate(variant), s.expr()}, args...)
	return fmt.Sprintf(binIfFailFormat, cond, joinArgs(all))
}

// binOwnerName is a record's, variant's or case's owner in a site: bare in the file's package, else qualified (BINARY.md §6.5).
func (g *gen) binOwnerName(pkg, name string) string {
	if pkg == g.p.Name || pkg == "" {
		return name
	}
	return pkg + dot + name
}

// binTypeName is a type's text in a refusal (ERRORS.md §1.3 `Type`), as binwire writes it: a qualified declaration, a dependent type's static view `F(*)`, a literal union over its base, a ref's `ref <let>`, else a basic name.
func binTypeName(t ir.TypeRef) string {
	switch n := t.Named.(type) {
	case *ir.Enum:
		return n.Pkg + dot + n.Name
	case *ir.Record:
		return n.Pkg + dot + n.Name
	case *ir.Variant:
		return n.Pkg + dot + n.Name
	case *ir.Dependent:
		return n.Pkg + dot + n.Name + binDepAll
	}
	switch {
	case t.Kind == types.LitUnion && t.Elem != nil:
		return binUnionName(t)
	case t.Kind == types.Ref && t.Ref != nil:
		c := &types.Collection{Kind: types.CollLet, Pkg: t.Ref.Pkg, Name: t.Ref.Value, FieldPath: t.Ref.Path}
		if t.Ref.Value == "" && t.Ref.Elem != nil {
			c = &types.Collection{Kind: types.CollLet, Name: t.Ref.Elem.QName()}
		}
		return (&types.RefType{Target: c}).String()
	}
	return binBasic(t)
}

// binUnionName is a literal union's text: its base, its refinement, then each literal quoted (TYPES.md §13.2).
func binUnionName(t ir.TypeRef) string {
	var b strings.Builder
	b.WriteString(binTypeName(*t.Elem))
	if r := ir.RangeText(t.Elem); r != "" {
		b.WriteString(lparen + r + rparen)
	}
	for _, l := range t.Literals {
		b.WriteString(unionSep + types.QuoteString(l))
	}
	return b.String()
}

// binBasic is an integer's or Duration's basic type name, an intRange's `typ`.
func binBasic(t ir.TypeRef) string {
	if t.Kind == types.Duration {
		return types.DurationType.String()
	}
	return types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed}.String()
}

// expr is the site's text as a TypeScript expression: a literal, or a dependent reader's site parameter followed by its levels.
func (s binSite) expr() string {
	if s.owner == binSiteParam {
		suffix := binwire.SiteOf("", "", s.levels)
		if suffix == "" {
			return binSiteParam
		}
		return binSiteParam + plusSep + quote(suffix)
	}
	return quote(s.text())
}
