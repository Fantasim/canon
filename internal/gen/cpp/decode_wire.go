package cppgen

import (
	"cmp"
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text a `bits` list's mask is read with, a class's and an enum's, and the loop over a pairs field's slots.
var (
	//go:embed text/bits_mask.txt
	bitsMaskText string
	//go:embed text/open_bits_mask.txt
	openBitsMaskText string
	//go:embed text/pairs_slots.txt
	pairsSlotsText string
)

// pairsParents lists the decoders filling a record from `pairs:` slots: it befriends them.
func (g *gen) pairsParents() {
	for _, c := range g.declared() {
		fields, _ := c.shape()
		for _, f := range fields {
			if rec := pairsElem(f); rec != nil && rec.Pkg == g.p.Name {
				g.pairsFriends[rec] = append(g.pairsFriends[rec], g.className(c))
			}
		}
	}
}

// pairsElem is the two-field record of a `pairs:` field, or nil.
func pairsElem(f *ir.Field) *ir.Record {
	if f.Pairs == nil || f.Type.Kind != types.List || f.Type.Elem == nil {
		return nil
	}
	rec, _ := f.Type.Elem.Named.(*ir.Record)
	return rec
}

// decodePairs reads slots up to the first empty one: fields at k(i), v(i) (WIRE.md §5.14).
func (g *gen) decodePairs(f *ir.Field, dst string) {
	rec := pairsElem(f)
	if rec == nil || len(rec.Fields) != pairFields || f.Pairs.Slots <= 0 {
		g.fail(fmt.Errorf("%w: pairs field %s without a two-field record or slots", ErrMalformed, f.Name))
		return
	}
	g.c.linef(1, openBrace)
	for k, tmpl := range f.Pairs.Keys {
		keys := make([]string, f.Pairs.Slots)
		for i := range keys {
			keys[i] = quote(g.slotKey(tmpl, i))
		}
		g.c.linef(depthTwo, keysArrayFormat, fmt.Sprintf(wireKeysFormat, k), strings.Join(keys, listSep))
	}
	g.c.textf(depthTwo, pairsSlotsText, f.Pairs.Slots, sourceVar, fmt.Sprintf(wireKeysFormat, 0), fmt.Sprintf(wireKeysFormat, 1))
	if rec.Pkg != g.p.Name {
		g.foreignSlot(rec, dst)
	} else {
		g.c.linef(depthThree, localFormat, g.storage(*f.Type.Elem), slotElem, g.blankInit(g.storage(*f.Type.Elem), f.Type.Elem.Named, ""))
		g.slotFields(rec, slotElem+memberAccess)
		g.c.linef(depthThree, pushBackFormat, dst, slotElem)
	}
	g.c.linef(depthTwo, closeBrace)
	g.c.linef(1, closeBrace)
}

// slotFields read a slot's two fields into recv's members, each at its slot key, and return those keys (WIRE.md §5.14).
func (g *gen) slotFields(rec *ir.Record, recv string) map[*ir.Field]string {
	keys := map[*ir.Field]string{}
	for k, ef := range rec.Fields {
		m, err := g.member(ef.Name)
		g.fail(err)
		key := fmt.Sprintf(indexFormat, fmt.Sprintf(wireKeysFormat, k), slotVar)
		keys[ef] = key
		g.decodeKey(depthThree, sourceVar, key, leaf{t: ef.Type, unit: ef.Unit, enc: ef.Enc, dst: recv + m})
		g.defineLookup(depthThree, ef, recv, recv+m, key)
	}
	return keys
}

// foreignSlot reads a slot of another package's record into locals, refuses a key naming no entry, then builds it through its owner's hook (CODEGEN.md §2.8, §5.14).
func (g *gen) foreignSlot(rec *ir.Record, dst string) {
	prev := g.view
	g.view = rec.Pkg
	defer func() { g.view = prev }()
	h := g.written(g.pl.RecordHook(rec))
	g.hookLocals(depthThree, h.Members, slotPrefix)
	keys := g.slotFields(rec, slotPrefix)
	g.foreignEntryChecks(entrySite{depth: depthThree, pkg: rec.Pkg, prefix: slotPrefix, wires: keys}, h.Members)
	g.c.linef(depthThree, pushValueFormat, dst, g.makeCall(rec.Pkg, h.Name, movedLocals(h.Members, slotPrefix)))
}

// slotKey is a template with its `{i}` replaced by slot i in decimal (WIRE.md §5.14).
func (g *gen) slotKey(tmpl string, i int) string {
	before, after, found := strings.Cut(tmpl, openBrace)
	mark, rest, closed := strings.Cut(after, closeBrace)
	if !found || !closed || mark != slotLetter {
		g.fail(fmt.Errorf("%w: pairs template %s at %s", ErrMalformed, tmpl, g.at))
	}
	return before + strconv.Itoa(i) + rest
}

// decodeBits reads a `bits` list: the members whose code is set, in ascending code order (WIRE.md §5.3).
func (g *gen) decodeBits(depth int, src, key string, l leaf) {
	e, ok := l.t.Elem.Named.(*ir.Enum)
	if !ok || e.Codes == nil {
		g.fail(fmt.Errorf("%w: bits on a list of no @codes enum at %s", ErrMalformed, g.at))
		return
	}
	members := slices.Clone(e.Members)
	slices.SortStableFunc(members, func(a, b *ir.EnumMember) int { return cmp.Compare(a.Code, b.Code) })
	names := make([]string, len(members))
	for i, m := range members {
		names[i] = g.typeName(e) + scopeSep + g.pl.Enumerator(m)
	}
	enum := g.typeName(e)
	g.c.linef(depth, bitsTempLine)
	g.c.linef(depth, bitsOpenFormat, src, key, g.bitsMask(e))
	if g.open(e) { // a class is no constant, nor a mask: its code is ToCode's
		g.c.textf(depth+1, openBitsMaskText, enum, strings.Join(names, listSep), l.dst, ir.CppToCode)
	} else {
		g.c.textf(depth+1, bitsMaskText, enum, strings.Join(names, listSep), l.dst)
	}
	g.c.linef(depth+1, closeBrace)
	g.c.linef(depth, closeBrace)
}
