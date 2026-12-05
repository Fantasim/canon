package gogen

import (
	_ "embed"
	"fmt"
	"math"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/key_func_format.txt
	keyFuncFormat string
	//go:embed text/key_guard_format.txt
	keyGuardFormat string
	//go:embed text/key_has_format.txt
	keyHasFormat string
)

// keyHelpers writes, in a baked emit, the private helper of each distinct key read of the translated fns, in the order ir lists them: a data or types emit holds none (CONFORMANCE.md §2.2; CODEGEN.md §5.10; DECISIONS 531 (D-KEYREAD)).
func (g *gen) keyHelpers() {
	if g.e.Mode != ir.ModeBaked {
		return
	}
	for _, k := range ir.KeyHelpers(g.p) {
		g.keyHelper(k)
	}
}

// keyHelper writes the helper of k: the key checked into the collection's key type, the entry found through the value's accessor, then the form's result (CODEGEN.md §5.10).
func (g *gen) keyHelper(k *ir.KeyRead) {
	defer g.enter(k.Value.Name)()
	root := g.sub(k.Value.Type.Elem)
	if root.Kind == types.Optional && k.Form != ir.KeyHas { // a has-form reads no value: a key present with a none value is present (CONFORMANCE.md §2.2)
		g.failf(ErrMalformed, keyOptionalElem, g.at)
		return
	}
	names := make([]string, len(k.Path))
	for i, f := range k.Path {
		names[i] = f.Name
	}
	steps := g.getterSteps(root, names)
	var b lines
	g.keyGuard(&b, k)
	switch k.Form {
	case ir.KeyHas:
		b.add(keyHasFormat, g.keyFind(k))
	case ir.KeyIndex:
		b.add(keyFindFormat, keyEntry, keyOK, g.keyFind(k))
		b.add(keyGuardFormat, not+keyOK, g.rtCall(keyNotFound)+newline)
		b.add(returnLineFormat, g.keyValue(root, steps))
	default:
		b.add(keyFindFormat, keyEntry, keyOK, g.keyFind(k))
		g.keyGet(&b, k, root, steps)
	}
	name := ir.KeyHelperName(k)
	res, doc := g.keyResult(k)
	g.body.WriteString(commentLines(fmt.Sprintf(doc, name, g.keyOrigin(k))))
	g.printf(keyFuncFormat, name, keyParam, g.pureType(k.Key.Type()), res, strings.Join(b.l, ""))
}

// keyOrigin is how a helper's comment names the value and the path read: `rates.scale.factor`.
func (g *gen) keyOrigin(k *ir.KeyRead) string {
	parts := []string{k.Value.Name}
	for _, f := range k.Path {
		parts = append(parts, f.Name)
	}
	return strings.Join(parts, dot)
}

// keyResult is the helper's result type, and the sentence its comment is made of.
func (g *gen) keyResult(k *ir.KeyRead) (res, doc string) {
	if k.Form == ir.KeyHas {
		return goBool, keyDocHas
	}
	if k.Form == ir.KeyIndex {
		return g.pureType(k.T), keyDocIndex
	}
	if k.T.Kind != types.Optional || k.T.Elem == nil {
		g.failf(ErrMalformed, keyNotOptional, g.at)
		return goBool, keyDocGet
	}
	return fmt.Sprintf(pairResultFormat, g.pureType(*k.T.Elem)), keyDocGet
}

// keyFind is the lookup of the key in the value: `Get<V>().Find(key)` of a table or a keyed list, `Get<V>().Get(key)` of a map (CODEGEN.md §5.9).
func (g *gen) keyFind(k *ir.KeyRead) string {
	arg := keyParam
	if kt := g.collectionKey(k.Value.Type); sized(kt) {
		arg = fmt.Sprintf(keyConvertCall, g.goType(kt), keyParam)
	}
	recv := g.names.AccessorName(k.Value) + callSuffix + dot
	if k.Value.Type.Kind == types.Map {
		return recv + ir.GoGet + lparen + arg + rparen
	}
	return recv + ir.GoFind + lparen + arg + rparen
}

// collectionKey is the type of the keys of a table (its ids, as strings), a keyed list (its key field) or a map.
func (g *gen) collectionKey(t ir.TypeRef) ir.TypeRef {
	if t.Kind == types.Map {
		return g.sub(t.Key)
	}
	if t.Kind == types.Table {
		return ir.TypeRef{Kind: types.String}
	}
	return g.keyField(t).Type
}

// keyGuard stops a key no element of a sized integer key type can have: an Int is never narrowed, so a key outside the type matches nothing (CONFORMANCE.md §2.2; DECISIONS 531 (D-KEYREAD)).
func (g *gen) keyGuard(b *lines, k *ir.KeyRead) {
	kt := g.collectionKey(k.Value.Type)
	if !sized(kt) {
		return
	}
	lo, hi := sizedLimits(kt)
	var out []string
	if lo > math.MinInt64 {
		out = append(out, fmt.Sprintf(keyCompareLo, keyParam, intText(lo)))
	}
	if hi < math.MaxInt64 {
		out = append(out, fmt.Sprintf(keyCompareHi, keyParam, intText(hi)))
	}
	if len(out) > 0 {
		b.add(keyGuardFormat, strings.Join(out, orSep), g.keyAbsent(k))
	}
}

// keyAbsent is the statement of a key no element has: E4002 for `c[k]` (the helper then stops), false for a key test, none for a get.
func (g *gen) keyAbsent(k *ir.KeyRead) string {
	if k.Form == ir.KeyIndex {
		return g.rtCall(keyNotFound) + newline
	}
	if k.Form == ir.KeyHas {
		return fmt.Sprintf(returnLineFormat, falseText())
	}
	return fmt.Sprintf(keyAbsentFormat, g.zeroPure(*k.T.Elem))
}

// keyValue is the value of a `c[k]` read: the entry, or what its plain steps read.
func (g *gen) keyValue(root ir.TypeRef, steps []getStep) string {
	if len(steps) == 0 {
		return g.toPure(root, keyEntry)
	}
	var sb strings.Builder
	sb.WriteString(keyEntry)
	for _, st := range steps {
		if st.kind != stepPlain {
			g.failf(ErrMalformed, keyStepFormat, g.at)
		}
		sb.WriteString(st.call)
	}
	return g.fromGetter(steps[len(steps)-1], sb.String())
}

// keyGet writes the rest of a `get` helper after the entry was looked up: none when it is absent or an optional step is none, else the value and true (CODEGEN.md §5.10).
func (g *gen) keyGet(b *lines, k *ir.KeyRead, root ir.TypeRef, steps []getStep) {
	absent := g.keyAbsent(k)
	b.add(keyGuardFormat, not+keyOK, absent)
	if len(steps) == 0 {
		b.add(keyPresentLine, g.toPure(root, keyEntry))
		return
	}
	cur := keyEntry
	for i, st := range steps[:len(steps)-1] {
		switch st.kind {
		case stepPlain:
			cur += st.call
		case stepNilable:
			next := fmt.Sprintf(keyStepName, keyStep, i+1)
			b.add(defineFormat, next, cur+st.call)
			b.add(keyGuardFormat, next+nilEqual, absent)
			cur = next
		default:
			g.failf(ErrMalformed, keyStepFormat, g.at)
		}
	}
	g.keyLast(b, cur, steps[len(steps)-1])
}

// keyLast returns the last step of a `get` from cur: a plain field, or an optional scalar's value with its own presence.
func (g *gen) keyLast(b *lines, cur string, last getStep) {
	switch last.kind {
	case stepPlain:
		b.add(keyPresentLine, g.fromGetter(last, cur+last.call))
	case stepPair:
		b.add(definePairFormat, keyStepValue, keyStepOK, cur+last.call)
		b.add(keyPairLine, g.fromGetter(last, keyStepValue), keyStepOK)
	default:
		g.failf(ErrMalformed, keyStepFormat, g.at)
	}
}

// keyRead is the call of the helper of a `c[k]` read or a key test; a `get` is read as an optional (keyGetCall).
func (t *tr) keyRead(x *ir.KeyRead, b *lines) string {
	if x.Form == ir.KeyGet {
		t.g.failf(ErrMalformed, keyNotGetForm, t.g.at)
		return nilLit
	}
	return ir.KeyHelperName(x) + lparen + t.expr(x.Key, b) + rparen
}

// keyGetCall is the call of the helper of a `get` read: its value and presence bound to locals, like a call of a translated fn returning an optional scalar.
func (t *tr) keyGetCall(x *ir.KeyRead, b *lines) optVal {
	call := ir.KeyHelperName(x) + lparen + t.expr(x.Key, b) + rparen
	v, ok := t.p.temp(t.g, tempLocal), t.p.temp(t.g, tempLocal)
	b.add(definePairFormat, v, ok, call)
	return optVal{v, ok}
}
