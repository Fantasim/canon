package tsgen

import (
	"fmt"
	"unicode"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// posType is the TypeScript type of a fn's parameter or result position t: with big, the fn's @ts(bigint), each integer and Duration it holds is a bigint, a Duration in milliseconds, through optionals, lists and maps; a record, variant or ref keeps its own form (CODEGEN.md §4.1; DECISIONS 540 (D-TSBIGFN), 581).
func (g *gen) posType(t ir.TypeRef, big bool) string {
	if big {
		t = asInts(t)
	}
	return g.tsType(t, big)
}

// posLit is v at the position t of a fn, written as posType holds it: bigint literals with big.
func (g *gen) posLit(t ir.TypeRef, v value.Value, big bool) string {
	if big {
		t, v = asInts(t), intValues(t, v)
	}
	return g.lit(t, v, big)
}

// asInts is t with each Duration it holds through optionals, lists and maps made an Int of its milliseconds, which tsType and lit write as a bigint where big is set; any other type is itself.
func asInts(t ir.TypeRef) ir.TypeRef {
	switch t.Kind {
	case types.Duration:
		return ir.TypeRef{Kind: types.Int, Bits: int64Bits, Signed: true}
	case types.Optional, types.List, types.Map:
	default:
		return t
	}
	if t.Elem != nil {
		e := asInts(*t.Elem)
		t.Elem = &e
	}
	if t.Key != nil {
		k := asInts(*t.Key)
		t.Key = &k
	}
	return t
}

// intValues is v, of type t, with each Duration asInts makes an Int as that Int.
func intValues(t ir.TypeRef, v value.Value) value.Value {
	switch x := v.(type) {
	case *value.Dur:
		return &value.Int{V: x.Ms}
	case *value.List:
		return intList(t, x)
	case *value.Map:
		return intMap(t, x)
	}
	if t.Kind == types.Optional && t.Elem != nil {
		return intValues(*t.Elem, v)
	}
	return v
}

// intList is l with its elements as intValues makes them.
func intList(t ir.TypeRef, l *value.List) value.Value {
	if t.Kind != types.List || t.Elem == nil {
		return l
	}
	elems := make([]value.Value, len(l.Elems))
	for i, e := range l.Elems {
		elems[i] = intValues(*t.Elem, e)
	}
	return &value.List{T: l.T, Elems: elems}
}

// intMap is m with its keys and values as intValues makes them.
func intMap(t ir.TypeRef, m *value.Map) value.Value {
	if t.Kind != types.Map || t.Elem == nil || t.Key == nil {
		return m
	}
	out := &value.Map{T: m.T, Keys: make([]value.Value, len(m.Keys)), Vals: make([]value.Value, len(m.Vals))}
	for i := range m.Keys {
		out.Keys[i], out.Vals[i] = intValues(*t.Key, m.Keys[i]), intValues(*t.Elem, m.Vals[i])
	}
	return out
}

// intish reports a type whose values hold integers or Durations that a @ts(bigint) fn holds otherwise than number code: an integer, a Duration, an optional or a list of one.
func intish(t ir.TypeRef) bool {
	if t.Kind == types.Int || t.Kind == types.Duration {
		return true
	}
	return (t.Kind == types.Optional || t.Kind == types.List) && t.Elem != nil && intish(*t.Elem)
}

// cross is text, a value of type t, converted to bigints (big) or to numbers at a @ts(bigint) fn's edge: a number enters as BigInt(canonInt(x)), an optional through canonBigOf, a list element by element; a bigint leaves through canonNum, E8303 unless safe (CONFORMANCE.md §4; DECISIONS 540, 597).
func (g *gen) cross(text string, t ir.TypeRef, big bool) string {
	switch {
	case t.Kind == types.Optional && big:
		return fmt.Sprintf(callFormat, g.helper(canonBigOfName), text)
	case t.Kind == types.Optional:
		return fmt.Sprintf(optToNumFormat, valueVar, fmt.Sprintf(nullableFormat, tsBigint), fmt.Sprintf(nullableFormat, tsNumber), g.helper(canonNumName), text)
	case t.Kind == types.List && big:
		return fmt.Sprintf(mapFormat, listOperand(text), fmt.Sprintf(listToBigFormat, g.helper(canonIntName)))
	case t.Kind == types.List:
		return fmt.Sprintf(mapFormat, listOperand(text), g.helper(canonNumName))
	case big:
		return fmt.Sprintf(toBigFormat, g.helper(canonIntName), text)
	}
	return fmt.Sprintf(callFormat, g.helper(canonNumName), text)
}

// listOperand is text as the object of `.map`: parenthesized unless it is a name or a property path, so a conditional list stays whole.
func listOperand(text string) string {
	for _, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '$' && r != '.' {
			return lparen + text + rparen
		}
	}
	return text
}

// toNumber is text, the bigint value of input in, as a number without a check: a read of a @ts(bigint) precomputed method a number fn takes, which its pure function's entry checks (E8303, CONFORMANCE.md §2.3). An optional read (in.optional, its type the element's) stays null when none, a list is converted element by element (DECISIONS 597).
func (g *gen) toNumber(text string, in input) string {
	if in.optional {
		return fmt.Sprintf(optToNumFormat, valueVar, fmt.Sprintf(nullableFormat, tsBigint), fmt.Sprintf(nullableFormat, tsNumber), numberFn, text)
	}
	if in.t.Kind == types.List {
		return fmt.Sprintf(mapFormat, text, numberFn)
	}
	return fmt.Sprintf(toNumberFormat, text)
}

// readBig reports a read whose leaf TypeScript holds as bigints: a @ts(bigint) field, or a precomputed method with @ts(bigint) (DECISIONS 540, 595).
func (g *gen) readBig(s fnSite, r *ir.Read) bool {
	sc := scope{fields: s.fieldsOf(), methods: s.methods()}
	if i, rooted := r.Root(); rooted {
		if i < 0 || i >= len(s.fn.Params) {
			return false
		}
		sc, _, _ = scopeOf(s.fn.Params[i].Type)
	}
	big := false
	for _, seg := range r.Path {
		var ok bool
		if sc, big, ok = leafStep(sc, seg); !ok {
			return false
		}
	}
	return big
}

// leafStep is the scope one segment of a read path opens, and whether the segment is a @ts(bigint) field or method; false when the scope has no such segment.
func leafStep(sc scope, seg string) (scope, bool, bool) {
	if sc.variant != nil {
		c := caseNamed(sc.variant, seg)
		if c == nil {
			return sc, false, false
		}
		return scope{fields: c.Fields, methods: c.Methods}, false, true
	}
	if f := ir.FieldNamed(sc.fields, seg); f != nil {
		next, _, _ := scopeOf(f.Type)
		return next, f.BigInt, true
	}
	if m := ir.MethodNamed(sc.methods, seg); m != nil {
		return scope{}, m.BigInt, true
	}
	return sc, false, false
}

// keyBig reports a key read into a keyed list whose key field is @ts(bigint): its helper takes a bigint key (DECISIONS 595).
func (g *gen) keyBig(k *ir.KeyRead) bool {
	t := k.Value.Type
	return t.Kind == types.List && t.KeyedBy != nil && g.keyField(t, g.recordOf(g.elem(t).Named)).BigInt
}

// keyResultBig reports a key read whose path ends on a @ts(bigint) field: its helper returns a bigint.
func keyResultBig(k *ir.KeyRead) bool {
	return k.Form != ir.KeyHas && len(k.Path) > 0 && k.Path[len(k.Path)-1].BigInt
}
