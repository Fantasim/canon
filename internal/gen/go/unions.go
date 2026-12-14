package gogen

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/find_again_format.txt
	findAgainFormat string
	//go:embed text/key_check_format.txt
	keyCheckFormat string
)

// unionExpr is a literal union's value as its string holds it: a literal, or its ref's key as the wire writes it (CODEGEN.md §4.1; DECISIONS 387).
func (g *gen) unionExpr(t ir.TypeRef, v value.Value) string {
	if r, ok := v.(*value.Ref); ok {
		if arm := ir.UnionRef(t); arm != nil {
			return strconv.Quote(ir.KeyWire(*arm, r.Key))
		}
	}
	return strconv.Quote(as[value.Str](g, v).V)
}

// literalGuard is the condition that s is none of union t's literals: a literal is accepted as it is (DECISIONS 387).
func literalGuard(t ir.TypeRef, s string) string {
	conds := make([]string, len(t.Literals))
	for i, w := range t.Literals {
		conds[i] = s + differs + strconv.Quote(w)
	}
	return strings.Join(conds, andSep)
}

// unionIDCheck refuses, in a data loader, a union's string that is none of its literals and no id of its ref arm's table, when that package's go emit gives ids an enum its reader parses; the ref check's own text: `unknown value`, `no entry` in another package's class (CODEGEN.md §5.3, §5.8, §2.8; DECISIONS 387). A types-mode decoder checks no key (§5.13).
func (g *gen) unionIDCheck(b *strings.Builder, l leaf, r ir.TypeRef, s string, loc location) {
	if g.isTypes() || !g.idRef(r) {
		return
	}
	text := unknownValueText
	if l.owned || g.holder() != g.p.Name {
		text = noEntryText
	}
	parse := g.idParse(r.Ref)
	fmt.Fprintf(b, ifOpenFormat, literalGuard(l.t, s))
	fmt.Fprintf(b, keyCheckFormat, g.temp(tempOK), parse, s, g.errAt(loc, text, s))
	b.WriteString(closeBrace)
}

// unionCheck refuses a union's string s that is none of its literals and that find, the Find of the table or keyed list its ref arm resolves into, finds no entry for, failing with fail (CODEGEN.md §5.8; DECISIONS 387); an enum key is read with the enum's Parse first.
func (g *gen) unionCheck(b *strings.Builder, t ir.TypeRef, find, s, fail string) {
	r := ir.UnionRef(t)
	if r == nil {
		return
	}
	found := g.temp(tempOK)
	fmt.Fprintf(b, ifOpenFormat, literalGuard(t, s))
	if parse, ok := g.keyParse(*r); ok {
		k := g.temp(tempKey)
		fmt.Fprintf(b, parsedKeyFormat, k, found, parse, s)
		fmt.Fprintf(b, findAgainFormat, found, find, k)
	} else {
		fmt.Fprintf(b, findKeyFormat, found, find, g.keyOfText(*r, s))
	}
	fmt.Fprintf(b, failUnlessFormat, found, fail)
	b.WriteString(closeBrace)
}

// keyParse is the Parse that reads ref r's key from its string, down a chain of refs to its leaf: an enum's (a closed one), or the id enum of a table whose package gives its ids one (CODEGEN.md §5.3, §5.8; DECISIONS 456); false when the key is read as it is.
func (g *gen) keyParse(r ir.TypeRef) (string, bool) {
	if e, ok := ir.RefKeyEnum(r); ok && !ir.OpenEnum(g.p, g.e, e) {
		return g.qualify(e.Pkg, g.names.ParseName(g.goName(e))), true
	}
	leaf := ir.RefLeaf(r)
	if !g.idRef(leaf) {
		return "", false
	}
	return g.idParse(leaf.Ref), true
}

// keyOfText is string s as the key type of ref r, whose table's rows are found by it: its id type, a string, or an opened enum.
func (g *gen) keyOfText(r ir.TypeRef, s string) string {
	if typ := g.keyType(r); typ != goString {
		return typ + lparen + s + rparen
	}
	return s
}

// ownerFind is the Find of the owner's keyed list ref r targets, the owner's accessor called (CODEGEN.md §5.9).
func (g *gen) ownerFind(r ir.TypeRef) string {
	return g.qualify(r.Ref.Pkg, g.names.OwnerAccessor(r.Ref)) + callSuffix + dot + ir.GoFind
}

// ownerChecked reports a ref a reader of another package's class checks against the owner's keyed list, in a position no getter its hook fills reaches: not one of a slot its owner resolves (l.owned, checked by ownerChecks), nor in a class of this package (CODEGEN.md §2.8 Refs).
func (g *gen) ownerChecked(l leaf, r ir.TypeRef) bool {
	return !l.owned && g.holder() != g.p.Name && g.names.OwnerChecks(r, g.holder())
}

// foreignKeyCheck refuses, in a reader of another package's class, a key x of ref r naming no entry of the owner's keyed list its hook resolves r into, in a map key or value, a nested list or an optional element, with the loader text `no entry <key>` at loc, in any mode (CODEGEN.md §2.8, §5.8).
func (g *gen) foreignKeyCheck(b *strings.Builder, l leaf, r ir.TypeRef, x string, loc location) {
	if g.ownerChecked(l, r) {
		fmt.Fprintf(b, keyCheckFormat, g.temp(tempOK), g.ownerFind(r), x, g.errAt(loc, noEntryText, x))
	}
}

// unionOwnerCheck refuses, in a data loader's reader of another package's class, a union's string that is no literal and names no entry of the owner's keyed list its ref arm targets, as that ref's own check does; a types-mode decoder checks no union key (CODEGEN.md §2.8, §5.13; DECISIONS 387).
func (g *gen) unionOwnerCheck(b *strings.Builder, l leaf, r ir.TypeRef, s string, loc location) {
	if !g.isTypes() && g.ownerChecked(l, r) {
		g.unionCheck(b, l.t, g.ownerFind(r), s, g.errAt(loc, noEntryText, s))
	}
}
