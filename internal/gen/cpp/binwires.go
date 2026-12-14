package cppgen

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A key into a value whose head the reader holds, kept as a closed id, may name a row whose id no member has: the ref's own value is then unset, and the file is refused when that row is read (binHeldKey). Every comparison of such a key made before, with the other keys of its map or list (`keyRepeat`) and with its head's (`keyField`), is made on its wire text, which its read hands over here (BINARY.md §6.3, §7).
var (
	//go:embed text/bin/wires_open.txt
	binWiresOpenText string
	//go:embed text/bin/wires_push.txt
	binWiresPushText string
	//go:embed text/bin/wire_key.txt
	binWireKeyText string
)

// binWireTo is where the read of a key that may be left unset puts its wire text: the lvalue dst, behind guard; "" for a key nothing compares.
type binWireTo struct{ guard, dst string }

// binUnset reports a key of type t that its read may leave unset: a closed id of another package's table, looked up in a head this reader holds.
func (g *gen) binUnset(t ir.TypeRef) bool {
	k, ok := g.binKeyOf(t)
	return ok && k.closed() && g.binHeadSlot(t) >= 0
}

// binWireFields are the fields of rec a keyed list of the emit is keyed by and a read may leave unset, in declaration order: its reader hands the wire text of each to a caller that compares it, in keys[i], i its place here.
func (g *gen) binWireFields(rec *ir.Record) []*ir.Field {
	if g.binKeyed == nil {
		g.binKeyed = g.keyedFields()
	}
	return g.binKeyed[rec]
}

// binWireField is the place of field f of rec in binWireFields, -1 for none.
func (g *gen) binWireField(rec *ir.Record, f *ir.Field) int {
	return slices.Index(g.binWireFields(rec), f)
}

// binFieldWire is where the read of field f of the record being read puts its wire text: the reader's keys, when its caller gives them.
func (g *gen) binFieldWire(f *ir.Field) binWireTo {
	if g.bin.rec == nil {
		return binWireTo{}
	}
	i := g.binWireField(g.bin.rec, f)
	if i < 0 {
		return binWireTo{}
	}
	return binWireTo{guard: binWiresGuard, dst: fmt.Sprintf(indexFormat, binWiresVar, fmt.Sprint(i))}
}

// keyedFields are, per record of this package, the key fields a read may leave unset of the keyed lists the emit's values and classes hold; another package's record refs no list of this one.
func (g *gen) keyedFields() map[*ir.Record][]*ir.Field {
	view := g.view
	g.view = ""
	defer func() { g.view = view }()
	keys := map[*ir.Record]map[*ir.Field]bool{}
	note := func(t ir.TypeRef) {
		if rec, kf := g.binUnsetKeyOf(t); rec != nil {
			if keys[rec] == nil {
				keys[rec] = map[*ir.Field]bool{}
			}
			keys[rec][kf] = true
		}
	}
	for _, v := range g.values {
		note(v.Type)
	}
	seen := map[any]bool{}
	for _, c := range g.classes {
		fields, fns := c.shape()
		for _, f := range fields {
			g.binEach(f.Type, seen, note)
		}
		for _, fn := range fns {
			g.binEach(fn.Result, seen, note)
		}
	}
	return inFieldOrder(keys)
}

// binUnsetKeyOf is the record and the key field of t, a keyed list of a record of this package whose key a read may leave unset; nil, nil for any other type.
func (g *gen) binUnsetKeyOf(t ir.TypeRef) (*ir.Record, *ir.Field) {
	if t.Kind != types.List || t.KeyedBy == nil || t.Elem == nil {
		return nil, nil
	}
	rec, ok := t.Elem.Named.(*ir.Record)
	kf := g.keyField(t)
	if !ok || kf == nil || rec.Pkg != g.p.Name || !g.binUnset(kf.Type) {
		return nil, nil
	}
	return rec, kf
}

// inFieldOrder are the fields keys holds of each record, in the record's declaration order.
func inFieldOrder(keys map[*ir.Record]map[*ir.Field]bool) map[*ir.Record][]*ir.Field {
	out := map[*ir.Record][]*ir.Field{}
	for rec, set := range keys { //canon:unordered each record alone
		for _, f := range rec.Fields {
			if set[f] {
				out[rec] = append(out[rec], f)
			}
		}
	}
	return out
}

// binEach calls visit on t and on every type a value of t holds by value, the classes it names once.
func (g *gen) binEach(t ir.TypeRef, seen map[any]bool, visit func(ir.TypeRef)) {
	visit(t)
	if t.Kind != types.Ref && t.Key != nil {
		g.binEach(*t.Key, seen, visit)
	}
	if t.Elem != nil {
		g.binEach(*t.Elem, seen, visit)
	}
	if t.Named == nil || seen[t.Named] {
		return
	}
	seen[t.Named] = true
	for _, sub := range g.binHeld(t) {
		g.binEach(sub, seen, visit)
	}
}

// binWires is how the read of element n of a map or a keyed list keeps the wire texts of its keys: decl, the element's locals; arg, what its record's reader is given to fill them; key, the text of its key; all "" for a key that is never unset, whose own value is compared.
type binWires struct{ decl, arg, key string }

// binMapWires are those of a map's key of type kt, read by itself.
func (g *gen) binMapWires(a binAt, kt ir.TypeRef) binWires {
	if !g.binUnset(kt) {
		return binWires{}
	}
	text := fmt.Sprintf(binWireFormat, a.n)
	return binWires{decl: fmt.Sprintf(binWireDeclFormat, text), key: text}
}

// binElemWires are those of a keyed list's element of record rec, keyed by kf.
func (g *gen) binElemWires(a binAt, rec *ir.Record, kf *ir.Field) binWires {
	i := g.binWireField(rec, kf)
	if i < 0 {
		return binWires{}
	}
	text := fmt.Sprintf(binWireFormat, a.n)
	array := fmt.Sprintf(binWireArrayFormat, text, len(g.binWireFields(rec)))
	return binWires{decl: fmt.Sprintf(binWireDeclFormat, array), arg: listSep + text, key: fmt.Sprintf(indexFormat, text, fmt.Sprint(i))}
}

// open declares, before the elements' loop, the texts judged in place of their keys.
func (w binWires) open(g *gen, a binAt, n string) {
	if w.key != "" {
		g.c.textf(a.depth, binWiresOpenText, a.n, n)
	}
}

// judged is the vector judged for repeats: the wire texts, else the keys.
func (w binWires) judged(a binAt) string {
	if w.key != "" {
		return fmt.Sprintf(binWiresFormat, a.n)
	}
	return fmt.Sprintf(entryKeyVarFormat, a.n)
}

// pushed is the line that keeps an element's text once it is read whole.
func (w binWires) pushed(a binAt) string {
	if w.key == "" {
		return ""
	}
	return fmt.Sprintf(binWiresPushText, a.n, w.key)
}

// binTakesWires reports a reader, and its parts, that take where to put the texts of binWireFields.
func (g *gen) binTakesWires(c class) bool { return c.rec != nil && len(g.binWireFields(c.rec)) > 0 }

// binWiresParam is that parameter of c's reader or of a part of it, behind the attribute attr and with the default def a reader called for its value alone takes; "" for a reader that takes none.
func (g *gen) binWiresParam(c class, attr, def string) string {
	if !g.binTakesWires(c) {
		return ""
	}
	return listSep + attr + binWiresParamText + def
}
