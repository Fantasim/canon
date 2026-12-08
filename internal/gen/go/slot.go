package gogen

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/if_nil_format_text.txt
	ifNilFormatText string
)

// slot is how a field, value or precomputed result is stored and read (CODEGEN.md §4.3, §5.8): the plan's layout and names, and what writing it needs.
type slot struct {
	ir.GoSlot
	origin string    // Canon name, for messages
	field  string    // the Canon field a field's slot reads; "" for any other slot
	src    *ir.Field // that field, whose wire form data mode reads
	doc    string
	fn     *ir.ExportFn // the export fn of a precomputed result
	rec    *ir.Record   // the owning record of an input field's slot (CODEGEN.md §5.12); nil otherwise
	owned  bool         // another package's ref its make hook resolves: a reader refuses a key naming no entry (CODEGEN.md §2.8)
	bit    int          // its bit in its record's present_bits (numberBits), -1 for none (CODEGEN.md §6.1)
}

// member is one storage field: a struct field or a member of the baked data.
type member struct {
	name, typ string
}

// pair is one member of a composite literal, or one assignment of the baked data.
type pair struct {
	name, expr string
}

// getter is a generated read method or accessor; body is a statement list.
type getter struct {
	name, result, body, doc string
}

func (g *gen) newSlot(origin string, layout ir.GoSlot) *slot {
	return &slot{GoSlot: layout, origin: origin, bit: noBit}
}

// refType is the ref TypeRef itself: T, or the element of `[ref T]`.
func (s *slot) refType() ir.TypeRef {
	if s.List {
		return *s.T.Elem
	}
	return s.T
}

// isInput reports a field slot backed by a runtime input (CODEGEN.md §5.12).
func (s *slot) isInput() bool { return s.src != nil && s.src.Input != nil }

func (s *slot) hasMain() bool { return s.Main }

func (s *slot) hasKey() bool { return s.Key }

// needsOK reports an optional slot that nil cannot mark: a pointer main alone can.
func (s *slot) needsOK() bool { return s.OK }

// mainOK reports a main getter that also returns ok: a resolved single ref is a pointer, nil for none (CODEGEN.md §5.8).
func (s *slot) mainOK() bool { return s.OK && (s.Ref == nil || s.List) }

// mainType is what the main getter returns: resolved refs are entries, never keys.
func (g *gen) mainType(s *slot) string {
	defer g.enter(s.origin)()
	switch {
	case s.Ref == nil:
		return g.goType(s.T)
	case s.List:
		return g.rt() + listType + lbracket + pointer + g.entryType(s.Ref) + rbracket
	}
	return pointer + g.entryType(s.Ref)
}

func (g *gen) slotKeyType(s *slot) string {
	defer g.enter(s.origin)()
	key := g.goType(s.refType())
	if s.List {
		return g.rt() + listType + lbracket + key + rbracket
	}
	return key
}

// members are the slot's members in its record's struct: its storage but the presence flag a bit replaces (CODEGEN.md §6.1).
func (g *gen) members(s *slot) []member {
	ms := g.storage(s)
	if presenceBit(s) < 0 {
		return ms
	}
	return slices.DeleteFunc(ms, func(m member) bool { return m.name == s.OKStore })
}

// storage is the slot's values as a make hook takes them and a reader holds them: main, key, the presence flag, a define's value.
func (g *gen) storage(s *slot) []member {
	if s.isInput() {
		return nil
	}
	var out []member
	if s.hasMain() {
		out = append(out, member{s.Store, g.mainType(s)})
	}
	if s.hasKey() {
		out = append(out, member{s.KeyStore, g.slotKeyType(s)})
	}
	if s.needsOK() {
		out = append(out, member{s.OKStore, goBool})
	}
	if s.Define {
		out = append(out, member{s.ValueStore, g.defineType(s)})
	}
	return out
}

// getters is the main getter, then the key getter of a ref; recv reads the storage.
func (g *gen) getters(s *slot, recv string) []getter {
	if s.isInput() {
		return []getter{g.inputGetter(s)}
	}
	var out []getter
	ok := s.needsOK()
	if s.hasMain() {
		out = append(out, getter{
			name: s.Getter, result: results(g.mainType(s), s.mainOK()),
			body: returns(recv+dot+s.Store, s.mainOK(), presentRead(s, recv)), doc: s.doc,
		})
	}
	if s.Ref == nil {
		return out
	}
	key := getter{name: s.KeyGetter, result: results(g.slotKeyType(s), ok)}
	if !s.hasMain() {
		key.doc = s.doc
	}
	if s.hasKey() {
		key.body = returns(recv+dot+s.KeyStore, ok, presentRead(s, recv))
	} else {
		key.body = g.derivedKey(s, recv)
		key.result = results(g.slotKeyType(s), s.Optional)
	}
	out = append(out, key)
	if s.Define { // CODEGEN.md §5.8: the define's value, beside its key
		out = append(out, getter{name: s.ValueGetter, result: results(g.defineType(s), ok), body: returns(recv+dot+s.ValueStore, ok, presentRead(s, recv)), doc: s.doc})
	}
	return out
}

// derivedKey reads a resolved ref's key off its entry, as GetInitialStatusID does (§6.2).
func (g *gen) derivedKey(s *slot, recv string) string {
	entry := recv + dot + s.Store
	key := entry + dot + g.targetKey(s.Ref)
	if !s.Optional {
		return returnKw + key
	}
	return ifNilFormat(entry, g.zeroKeyOf(s.refType())) + returnKw + key + listSep + trueLit
}

// targetKey is the storage of the key on a resolved entry: id, or the keyed list's key field; a key field that is itself a ref is read at its chain's leaf, through the key it stores or, resolved, the entry it points at (CODEGEN.md §5.8, §5.9; DECISIONS 456).
func (g *gen) targetKey(r *ir.RefTarget) string {
	if !r.Keyed {
		return ir.GoIDStore
	}
	t := g.byValue[r.Value].v.Type
	if t.KeyedBy == nil {
		g.failf(ErrMalformed, "a keyed ref into %s, which is not a keyed list", r.Value)
		return ir.GoIDStore
	}
	key := g.names.Slot(g.keyField(t))
	switch {
	case key.Ref == nil:
		return key.Store
	case key.Key:
		return key.KeyStore
	}
	return key.Store + dot + g.targetKey(key.Ref)
}

func ifNilFormat(entry, zero string) string { return fmt.Sprintf(ifNilFormatText, entry, zero) }

// assign is the storage of v, member by member; none leaves every member zero.
func (g *gen) assign(s *slot, v value.Value) []pair {
	return g.assignWith(s, v, g.mainExpr)
}

// assignWith is assign with main writing the main member's expression.
func (g *gen) assignWith(s *slot, v value.Value, main func(*slot, value.Value) string) []pair {
	defer g.enter(s.origin)()
	if s.isInput() {
		return nil
	}
	if _, none := v.(*value.None); none || v == nil {
		if !s.Optional {
			g.failf(ErrMalformed, "%s has no value", s.origin)
		}
		return nil
	}
	var out []pair
	if s.hasMain() {
		out = append(out, pair{s.Store, main(s, v)})
	}
	if s.hasKey() {
		out = append(out, pair{s.KeyStore, g.keyExpr(s, v)})
	}
	if s.needsOK() {
		out = append(out, pair{s.OKStore, trueLit})
	}
	if s.Define {
		out = append(out, pair{s.ValueStore, g.defineValue(s, v)})
	}
	return out
}

func (g *gen) mainExpr(s *slot, v value.Value) string {
	switch {
	case s.Ref == nil:
		return g.expr(s.T, v)
	case !s.List:
		return g.resolvedExpr(s.Ref, as[value.Ref](g, v).Key)
	}
	elems := as[value.List](g, v).Elems
	elem := pointer + g.entryType(s.Ref)
	if len(elems) == 0 {
		return g.rt() + listType + lbracket + elem + rbracket + emptyBraces
	}
	items := make([]string, len(elems))
	for i, x := range elems {
		items[i] = g.resolvedExpr(s.Ref, as[value.Ref](g, x).Key)
	}
	return g.rt() + makeList + sliceOf + elem + braced(items) + rparen
}

func (g *gen) keyExpr(s *slot, v value.Value) string {
	if !s.List {
		return g.keyLit(s.T, as[value.Ref](g, v).Key)
	}
	return g.expr(s.T, v)
}

// results is a getter's result list: T, or (T, bool) for an optional one.
func results(t string, ok bool) string {
	if ok {
		return lparen + t + listSep + goBool + rparen
	}
	return t
}

func returns(x string, ok bool, okExpr string) string {
	if ok {
		return returnKw + x + listSep + okExpr
	}
	return returnKw + x
}
