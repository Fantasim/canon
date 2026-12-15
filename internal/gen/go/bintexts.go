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

// binTypeText is t's canonical text in a refusal's {typ} (ERRORS.md §1.3 `Type`): binwire's, the reference decoder's.
func binTypeText(t ir.TypeRef) string { return binwire.TypeName(&t) }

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
