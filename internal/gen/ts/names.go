package tsgen

import (
	"regexp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// typeName is a record's, enum's, variant's or dependent type's TypeScript name: its first letter upper-cased, or the override (CODEGEN.md §3.3).
func typeName(t ir.Type) string {
	name, over := declared(t)
	if over.Name != "" {
		return over.Name
	}
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// declared is a named type's Canon name and its @ts override.
func declared(t ir.Type) (string, ir.NameOptions) {
	switch x := t.(type) {
	case *ir.Record:
		return x.Name, x.TS
	case *ir.Enum:
		return x.Name, x.TS
	case *ir.Variant:
		return x.Name, x.TS
	case *ir.Dependent:
		return x.Name, x.TS
	}
	return "", ir.NameOptions{}
}

// pkgOf is the Canon package declaring a named type.
func pkgOf(t ir.Type) string {
	switch x := t.(type) {
	case *ir.Record:
		return x.Pkg
	case *ir.Enum:
		return x.Pkg
	case *ir.Variant:
		return x.Pkg
	case *ir.Dependent:
		return x.Pkg
	}
	return ""
}

// kindName is a variant's kind enum, TKind (CODEGEN.md §3.3).
func kindName(v *ir.Variant) string { return typeName(v) + kindSuffix }

// branchName is a dependent type's branch enum, TBranch.
func branchName(d *ir.Dependent) string { return typeName(d) + branchSuffix }

// caseName is a case's type, T + UpperCamel(c), or its override.
func caseName(v *ir.Variant, c *ir.Case) string {
	return ir.TSEffective(c.TS, typeName(v)+ir.UpperCamel(c.Name))
}

// idName is the id type of the table of elem: <Element>Id (CODEGEN.md §3.3).
func idName(elem ir.Type) string { return typeName(elem) + idSuffix }

// reserved reports a name a top-level binding or parameter may not take (CODEGEN.md §3.4).
func reserved(name string) bool { return slices.Contains(reservedWords, name) }

// bind is a parameter's or local's name: `$`-suffixed when reserved, or when it equals the namespace alias of a package the file imports, which it would shadow; a Canon name holds no `$`, so the escaped name meets no other parameter or local (`p` beside `p_`) (CODEGEN.md §3.4; log-2026-10-06 "U1 rounds 3-5" (2), "U4 re-review PASS" (1)).
func (g *gen) bind(name string) string {
	if g.aliases[name] || reserved(name) {
		return name + escapeMark
	}
	return name
}

// escape suffixes `_` to a reserved name.
func escape(name string) string {
	if reserved(name) {
		return name + underscore
	}
	return name
}

var identifier = regexp.MustCompile(identPattern)

// property is a name as an object key: bare when it is an identifier, else a quoted string.
func property(name string) string {
	if identifier.MatchString(name) {
		return name
	}
	return quote(name)
}
