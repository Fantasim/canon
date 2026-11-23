package cppgen

import (
	"fmt"
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// keyZeros are the values a key read yields when a handler returns from E4002: false, 0, 0.0, "", 0 ms, the enum's first member (CONFORMANCE.md §2.4; DECISIONS 531 (D-KEYREAD)).
var keyZeros = map[types.Kind]value.Value{
	types.Bool: &value.Bool{}, types.Int: &value.Int{}, types.Float: &value.Float{},
	types.String: &value.Str{}, types.Duration: &value.Dur{}, types.Enum: &value.Member{},
}

// keyReads are the key reads of the translated bodies, one helper each, in a baked emit; no other emit holds the values (E8013, E8014).
func (g *gen) keyReads() []*ir.KeyRead {
	if !g.baked() {
		return nil
	}
	return ir.KeyHelpers(g.p)
}

// keyHelperDecls declare in detail, before the pure functions calling them, the helper of each key read (CODEGEN.md §5.10).
func (g *gen) keyHelperDecls() {
	for _, k := range g.keyReads() {
		g.h.printf(declFormat, g.keySignature(k))
	}
}

// keyHelperDefs define the key reads' helpers in detail, after the value accessors they read through (CODEGEN.md §5.9, §5.10).
func (g *gen) keyHelperDefs() {
	reads := g.keyReads()
	if len(reads) == 0 {
		return
	}
	g.c.line(detailOpen)
	for _, k := range reads {
		g.c.blank()
		leave := g.enter(ir.KeyHelperName(k))
		g.c.printf(funcOpenFormat, g.keySignature(k))
		for _, l := range g.keyBody(k) {
			g.c.lineAt(1, l)
		}
		g.c.line(closeBrace)
		leave()
	}
	g.c.blank()
	g.c.line(detailClose)
	g.c.blank()
}

// keySignature is a key read's helper: a Bool for a key test, else the pure result of its type, taking the key at the pure type of the value's key type.
func (g *gen) keySignature(k *ir.KeyRead) string {
	ret := cppBool
	if k.Form != ir.KeyHas {
		ret = g.pureResult(k.T)
	}
	return fmt.Sprintf(signatureFormat, ret, ir.KeyHelperName(k), g.pureType(g.keyType(k.Value))+space+g.keyLocals(k).key)
}

// keyNames are a key read's helper's parameter and element local.
type keyNames struct{ key, entry string }

// keyLocals are k and e, each with `_` added until it differs from every name the helper writes unqualified in its accessor, its element type and its key type (any of them a Canon or @cpp(name:) name), which a parameter or local would hide: C++ cannot rename them.
func (g *gen) keyLocals(k *ir.KeyRead) keyNames {
	getter, _ := g.pl.Accessor(k.Value)
	key := g.keyType(k.Value)
	written := bareNames([]string{getter, g.valueElem(k.Value), g.pureType(key), g.storage(key)})
	n := keyNames{key: hookKeyVar, entry: slotElem}
	for written[n.key] {
		n.key += underscore
	}
	for written[n.entry] || n.entry == n.key {
		n.entry += underscore
	}
	return n
}

// keyType is the key type of a value read by key: a table's String id, a keyed list's key field, a map's key.
func (g *gen) keyType(v *ir.Value) ir.TypeRef {
	switch {
	case v == nil:
	case v.Type.Kind == types.Table:
		return ir.TypeRef{Kind: types.String}
	case v.Type.Kind == types.List && v.Type.KeyedBy != nil:
		if kf := g.keyField(v.Type); kf != nil {
			return kf.Type
		}
	case isMap(v.Type.Kind) && v.Type.Key != nil:
		return *v.Type.Key
	}
	g.malformed(keyReadValue, g.at) // ir reads by key only a table, a keyed list or a map (DECISIONS 531)
	return ir.TypeRef{Kind: types.String}
}

// keyBody finds the element (`const T* e = Get<V>().Find(k);`, keyLocals' names), then tests it: a key test returns whether it exists; `c[k]` signals E4002 and yields its type's zero when a handler returns; `c.get(k)` gives none; each then reads the path (CODEGEN.md §5.10; CONFORMANCE.md §2.4).
func (g *gen) keyBody(k *ir.KeyRead) []string {
	if k.Value == nil || k.Value.Type.Elem == nil {
		g.malformed(keyReadValue, g.at)
		return nil
	}
	n := g.keyLocals(k)
	lines := []string{fmt.Sprintf(keyEntryFormat, g.valueElem(k.Value), n.entry, g.keyFind(k, n.key))}
	switch k.Form {
	case ir.KeyHas:
		return append(lines, fmt.Sprintf(returnFormat, fmt.Sprintf(notNullFormat, n.entry)))
	case ir.KeyIndex:
		lines = append(lines, g.keyMissing(k.T, n.entry))
	default:
		lines = append(lines, fmt.Sprintf(noneReturnFormat, n.entry))
	}
	return append(lines, g.keyPath(k, n.entry)...)
}

// keyMissing is `c[k]`'s missing key: E4002, then its type's zero once a handler returns; a type with no zero, an empty enum, aborts there, as a lookup over one does (CONFORMANCE.md §2.4; DECISIONS 296, 531 (D-KEYREAD)).
func (g *gen) keyMissing(t ir.TypeRef, entry string) string {
	if e, isEnum := t.Named.(*ir.Enum); t.Kind == types.Enum && isEnum && len(e.Members) == 0 {
		return fmt.Sprintf(keyAbortFormat, entry)
	}
	zero, ok := keyZeros[t.Kind]
	if !ok {
		g.malformed(kindText(t.Kind), g.at) // a key read ends in a scalar of the portable subset (E9001)
		return cppInvalid
	}
	return fmt.Sprintf(keyMissingFormat, entry, g.literal(t, zero))
}

// keyFind is the element of the value at the key, through the value's accessor; an integer key outside a sized key type matches no element, never narrowed into it (DECISIONS 531 (D-KEYREAD)).
func (g *gen) keyFind(k *ir.KeyRead, arg string) string {
	getter, _ := g.pl.Accessor(k.Value)
	key := g.keyType(k.Value)
	if key.Kind != types.Int || key.Bits == bits64 && key.Signed {
		return fmt.Sprintf(hookFindFormat, getter, arg)
	}
	lo, hi, _ := types.Basic{K: types.Int, Bits: key.Bits, Signed: key.Signed}.Limits()
	find := fmt.Sprintf(hookFindFormat, getter, fmt.Sprintf(staticCastFormat, g.storage(key), arg))
	return fmt.Sprintf(ternaryFormat, outsideSpan(arg, lo, hi, math.MinInt64, math.MaxInt64), cppNullptr, find)
}

// keyPath reads the element's path through its getters, each optional step of `c.get(k)` returning none when absent, and returns the scalar at the end at its pure type, a String owning its bytes.
func (g *gen) keyPath(k *ir.KeyRead, entry string) []string {
	elem := *k.Value.Type.Elem
	w := &walk{g: g, cur: entry, arrow: true, leaf: elem, none: noneReturnFormat}
	w.shape(elem)
	for _, f := range k.Path {
		w.step(f.Name)
	}
	v := w.cur
	switch {
	case len(k.Path) == 0, w.pending:
		if w.pending {
			w.test()
		}
		v = fmt.Sprintf(derefFormat, w.cur)
	}
	v = readToPure(w.leaf, v)
	if w.leaf.Kind == types.String {
		v = fmt.Sprintf(stringOfFormat, unparen(v))
	}
	return append(w.lines, fmt.Sprintf(returnFormat, v))
}

// keyRead calls the helper of a key read with its key (CODEGEN.md §5.10; DECISIONS 531 (D-KEYREAD)).
func (t *tr) keyRead(x *ir.KeyRead, b *block) string {
	if !t.g.baked() || x.Value == nil || x.Key == nil || x.Value.Type.Elem == nil {
		t.g.malformed(keyReadValue, t.g.at) // a data or types emit is E8013 or E8014
		return cppInvalid
	}
	return fmt.Sprintf(helperFormat, detailPrefix+ir.KeyHelperName(x), unparen(t.expr(x.Key, b)))
}
