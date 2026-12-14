package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of a key held as a closed id: its wire read, then its member (BINARY.md §4.9, §6.3).
var (
	//go:embed text/bin/held_key.txt
	binHeldKeyText string
	//go:embed text/bin/held_ref.txt
	binHeldRefText string
	//go:embed text/bin/held_later.txt
	binHeldLaterText string
)

// binKey is a ref's, a keyed list's key field's or a literal union's base's key, at its chain's leaf: what a file writes of it and what holds it in memory, which differ for an id (BINARY.md §4.9, §5.5; CODEGEN.md §5.3, §5.8). Every read, lookup, comparison and wire text of a key goes through it.
type binKey struct {
	leaf ir.TypeRef // the chain's leaf
	wire ir.TypeRef // the key a file writes, a coded one's being its code: a String, an integer or an enum
	set  *ir.IDSet  // a coded table's ids, nil for any other
	id   string     // the id enum holding the key, qualified; "" when the wire key itself is held
}

// binKeyOf is the key of a value of type t; false for a ref with no key type or, opened by its owner, one coded (malformed IR of a data emit).
func (g *gen) binKeyOf(t ir.TypeRef) (binKey, bool) {
	k := binKey{leaf: ir.RefLeaf(t)}
	k.wire = k.leaf
	if k.leaf.Kind != types.Ref {
		return k, true
	}
	id, held := g.idEnum(k.leaf)
	switch {
	case k.leaf.Coded != nil:
		k.set, k.id = k.leaf.Coded, id
		k.wire = ir.TypeRef{Kind: types.Int, Bits: k.set.Bits, Signed: k.set.Signed}
		return k, held // an opened coded id is a types-mode emit's (DECISIONS 619)
	case held:
		k.id, k.wire = id, ir.TypeRef{Kind: types.String}
		return k, true
	case k.leaf.Key == nil:
		return k, false
	}
	k.wire = *k.leaf.Key
	k.wire.Range = nil
	return k, true
}

// closed reports a key held as the closed id of a table whose file writes its keys, not codes: a key no member has cannot be held.
func (k binKey) closed() bool { return k.id != "" && k.set == nil }

// binKeyHelpers are the helpers of the id enum holding k, and its package's qualifier.
func (g *gen) binKeyHelpers(k binKey) (ir.CppEnumHelpers, string) {
	q := g.qualifier(k.leaf.Ref.Pkg)
	return g.pl.EnumHelpers(strings.TrimPrefix(k.id, q)), q
}

// binKeyOrder is the key held in x as the key column orders it (BINARY.md §5.5): an integer's or a code's value, an enum's ordinal, a string's or a held id's bytes.
func (g *gen) binKeyOrder(k binKey, x string) string {
	switch {
	case k.wire.Kind == types.Int:
		return fmt.Sprintf(staticCastFormat, cppInt64, x)
	case k.id != "":
		return fmt.Sprintf(helperFormat, ir.CppToWire, x)
	case k.wire.Kind == types.Enum:
		ord, _ := binOrdinal(g, k.wire, x)
		return ord
	}
	return fmt.Sprintf(binViewProj, x)
}

// binKeyDiffers is the test that the key held in x differs from the head's key of row i.
func (g *gen) binKeyDiffers(k binKey, x string) string {
	switch {
	case k.wire.Kind == types.Int:
		return fmt.Sprintf(binIntDiffersFormat, x)
	case k.id != "":
		return fmt.Sprintf(binStringDiffersFormat, fmt.Sprintf(helperFormat, ir.CppToWire, x))
	case k.wire.Kind == types.Enum:
		return fmt.Sprintf(binOrdinalDiffersFormat, g.binKeyOrder(k, x))
	}
	return fmt.Sprintf(binStringDiffersFormat, x)
}

// binKeyRead are the key a reader has just read at nesting n into x, as HasKey takes it and as its wire text (WIRE.md §5.9), from the locals of its read: a held id's member may be unknown yet.
func (g *gen) binKeyRead(k binKey, n int, x string) (column, wire string) {
	switch {
	case k.set != nil:
		return fmt.Sprintf(jsonVarFormat, n), fmt.Sprintf(stringOfFormat, fmt.Sprintf(helperFormat, ir.CppToWire, x))
	case k.id != "":
		text := fmt.Sprintf(entryKeyVarFormat, n)
		return text, text
	case k.wire.Kind == types.Enum:
		return fmt.Sprintf(optVarFormat, n), g.binEnumWire(k.wire, x)
	case k.wire.Kind == types.Int:
		column = fmt.Sprintf(staticCastFormat, cppInt64, x)
		return column, fmt.Sprintf(toStringFormat, column)
	}
	return x, x
}

// binEnumWire is an enum key's wire text as a std::string: its member's wire, or its code under @json(codes) (WIRE.md §5.9).
func (g *gen) binEnumWire(t ir.TypeRef, x string) string {
	if e, ok := t.Named.(*ir.Enum); ok && e.JSONCodes {
		return fmt.Sprintf(toStringFormat, fmt.Sprintf(staticCastFormat, cppInt64, x))
	}
	return fmt.Sprintf(stringOfFormat, fmt.Sprintf(helperFormat, ir.CppToWire, x))
}

// binHeldKey reads a key held as a closed id: its wire text, looked up in the head slot's key column when the reader holds one (`noEntry`), then its member (`unknownValue`). A key of that column no member has leaves a.dst at its first value, which nothing may compare: the row it names, whose key field is held as the same id, is refused when it is read, and until then its wire text, kept in a.wire, stands for it wherever its map, its list or its own head compares it (BINARY.md §6.3).
func (g *gen) binHeldKey(a binAt, k binKey, at string) {
	h, q := g.binKeyHelpers(k)
	from := q + h.FromWire
	site, text := quote(a.site.text()), g.siteTemplate(binVariantUnknownValue)
	g.c.textf(a.depth, binHeldKeyText, a.n)
	if slot := g.binHeadSlot(a.t); slot >= 0 {
		g.binLookup(a, k, at)
		g.c.textf(a.depth, binHeldLaterText, a.n, from, at, text, site, a.dst, slot)
		if a.wire.dst != "" {
			g.c.textf(a.depth, binWireKeyText, a.n, a.wire.guard, a.wire.dst)
		}
		return
	}
	g.c.textf(a.depth, binHeldRefText, a.n, from, at, text, site, a.dst)
}
