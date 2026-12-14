package gogen

import (
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binSite is where a value stands, statically (BINARY.md §6.5): its owner, its field and its levels below the field.
type binSite struct {
	owner, field string
	levels       []binwire.Level
}

// text is the site as a refusal names it, from binwire.SiteOf: gen/go never composes one.
func (s binSite) text() string { return binwire.SiteOf(s.owner, s.field, s.levels) }

// below is the site one level further, at l.
func (s binSite) below(l binwire.Level) binSite {
	s.levels = append(slices.Clone(s.levels), l)
	return s
}

// binOwner is a record's or variant's name in a site: bare in the package the reader reads, else qualified (BINARY.md §6.5).
func (g *gen) binOwner(pkg, name string) string {
	if pkg == g.p.Name || pkg == "" {
		return name
	}
	return pkg + dot + name
}

// binTypeText is t's canonical text in a refusal's {typ} (ERRORS.md §1.3 `Type`), as binwire's reference decoder writes it: a basic name, a qualified declaration, a literal union over its base, a dependent type's static view.
func binTypeText(t ir.TypeRef) string {
	switch n := t.Named.(type) {
	case *ir.Enum:
		return binQualified(n.Pkg, n.Name)
	case *ir.Record:
		return binQualified(n.Pkg, n.Name)
	case *ir.Variant:
		return binQualified(n.Pkg, n.Name)
	case *ir.Dependent:
		return binQualified(n.Pkg, n.Name) + binDependentAll
	}
	if t.Kind == types.LitUnion && t.Elem != nil {
		return binUnionText(t)
	}
	if t.Kind == types.Ref && t.Ref != nil {
		return binRefText(t.Ref)
	}
	return types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed}.String()
}

// binUnionText is a literal union's text: its base, its refinement, then each literal quoted (TYPES.md §13.2).
func binUnionText(t ir.TypeRef) string {
	var b strings.Builder
	b.WriteString(binTypeText(*t.Elem))
	if r := ir.RangeText(t.Elem); r != "" {
		b.WriteString(lparen + r + rparen)
	}
	for _, l := range t.Literals {
		b.WriteString(binUnionSep + types.QuoteString(l))
	}
	return b.String()
}

// binRefText is a ref type's text as types.RefType writes it.
func binRefText(r *ir.RefTarget) string {
	c := &types.Collection{Kind: types.CollLet, Pkg: r.Pkg, Name: r.Value, FieldPath: r.Path}
	if r.Value == "" && r.Elem != nil {
		c = &types.Collection{Kind: types.CollLet, Name: r.Elem.QName()}
	}
	return (&types.RefType{Target: c}).String()
}

// binQualified is pkg.name, or name without a package.
func binQualified(pkg, name string) string {
	if pkg == "" {
		return name
	}
	return pkg + dot + name
}

// binIntType is the {typ} of an integer of t's width and sign: Int, Int32, UInt8...
func binIntType(t ir.TypeRef) string {
	return types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.String()
}

// binTemplate is E8154's template of the variant named name, copied from diag verbatim (CODEGEN.md §5.9, D-BINTEXTS): only file, offset and a key are filled at run time.
func (g *gen) binTemplate(name string) string {
	for _, v := range diag.E8154.Def().Variants {
		if v.Name == name {
			return strconv.Quote(v.Template)
		}
	}
	g.failf(ErrMalformed, noVariantFormat, diag.E8154.Def().Code, name)
	return emptyString
}

// binRefuse is the statement refusing the item at at with the variant named name, its site and the further arguments, each a Go expression.
func (g *gen) binRefuse(at, name string, site binSite, args ...string) string {
	all := append([]string{at, g.binTemplate(name), strconv.Quote(site.text())}, args...)
	return g.lc.R + binRefuseCall + strings.Join(all, listSep) + rparen + newline
}
