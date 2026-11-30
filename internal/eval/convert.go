package eval

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// convert applies the conversion the checker recorded at e (TYPES.md §6.2).
func (r *run) convert(v value.Value, c *check.Conversion, e syntax.Expr, at *vpath) value.Value {
	if c == nil || v == nil {
		return v
	}
	switch c.Kind {
	case check.ConvWrap:
		return r.convert(v, c.Inner, e, at)
	case check.ConvPresent:
		if isNone(v) {
			return v
		}
		return r.convert(v, c.Inner, e, at)
	case check.ConvDeref:
		return r.deref(v, e)
	case check.ConvEntryToRef:
		return r.entryToRef(v, c.To, at, e)
	case check.ConvIntLitToFloat, check.ConvFloatWiden, check.ConvFloatRound:
		return r.widthConv(v, c, e, at)
	case check.ConvToList:
		return r.ev.carry(v, &value.List{T: c.To, Elems: std.Elems(v), P: v.Prov()})
	case check.ConvElements:
		return r.convertElements(v, c, e, at)
	default:
	}
	return v
}

// entryToRef is `T ≤ ref T`, read at n; anything but an entry of the target is E3503 (TYPES.md §6.2, §10.3).
func (r *run) entryToRef(v value.Value, to types.Type, at *vpath, n syntax.Node) value.Value {
	rt, isRef := to.Base().(*types.RefType)
	rec, isRec := v.(*value.Record)
	if !isRef || !isRec {
		return v
	}
	in := rec.Ident != nil
	if in {
		yes, ok := r.inColl(rec.Ident, rt.Target, n, located(v, r.span(n)))
		if !ok {
			return nil
		}
		in = yes
	}
	if !in {
		b := diag.E3503.At(located(v, source.Span{}), rec.T, r.collName(rt.Target))
		r.soft(b, rec, at)
		return rec
	}
	var owner *value.Record
	if rt.Target.Kind == types.CollField { // a let path names an instance, holding none (DECISIONS 315)
		owner = rec.Ident.Owner
	}
	return r.ev.mark(rec, &value.Ref{T: to, Key: rec.Ident.Key, Owner: owner, P: rec.P})
}

// convertElements converts each element of a list, each key and value of a map, or the two
// halves of a pair; a list converted to a keyed list takes identities and unique keys.
func (r *run) convertElements(v value.Value, c *check.Conversion, e syntax.Expr, at *vpath) value.Value {
	switch x := v.(type) {
	case *value.List:
		return r.convertList(x, c, e, at)
	case *value.Map:
		out := &value.Map{T: c.To, Keys: make([]value.Value, len(x.Keys)), Vals: make([]value.Value, len(x.Vals)), P: x.P}
		for i, k := range x.Keys {
			out.Keys[i] = r.convert(k, c.Key, e, at)
			out.Vals[i] = r.convert(x.Vals[i], c.Inner, e, at.mapKey(k, mapKeyType(c.To)))
			if out.Keys[i] == nil || out.Vals[i] == nil {
				return nil
			}
		}
		return r.ev.carry(v, out)
	case *value.Pair:
		a, b := r.convert(x.A, c.Key, e, at), r.convert(x.B, c.Inner, e, at)
		if a == nil || b == nil {
			return nil
		}
		return r.ev.carry(v, &value.Pair{T: c.To, A: a, B: b, P: x.P})
	}
	return v
}

// convertList converts each element; a list converted to a keyed list takes its identities.
func (r *run) convertList(x *value.List, c *check.Conversion, e syntax.Expr, at *vpath) value.Value {
	elems := make([]value.Value, len(x.Elems))
	lt, _ := c.To.Base().(*types.ListType)
	for i, el := range x.Elems {
		eat := at.element(lt, i)
		eat.learnFrom(el)
		if elems[i] = r.convert(el, c.Inner, e, eat); elems[i] == nil {
			return nil
		}
	}
	if lt != nil && lt.KeyedBy != nil { // its elements are another value's: none is fresh
		if elems = r.keyedElems(elems, lt, keySource{whole: e}, at); elems == nil {
			return nil
		}
	}
	return r.ev.carry(x, &value.List{T: c.To, Elems: elems, P: x.P})
}

// keySource is where a keyed list's elements come from: fresh ones, the let's collection, their sites (DECISIONS 557).
type keySource struct {
	fresh []bool
	coll  *types.Collection
	items []syntax.Expr
	whole syntax.Expr
}

// site is where element i lies.
func (s keySource) site(i int) syntax.Node {
	if i < len(s.items) {
		return s.items[i]
	}
	return s.whole
}

// keyedElems keys lt's records by key field, an entry keeping its own identity or E4004 (EVALUATION.md §4.2).
func (r *run) keyedElems(elems []value.Value, lt *types.ListType, src keySource, at *vpath) []value.Value {
	coll := src.coll
	if coll == nil {
		coll = &types.Collection{Kind: types.CollLet, Elem: lt.Elem, KeyedBy: lt.KeyedBy}
	}
	keys, keyed := r.elemKeys(elems, lt, at)
	out := make([]value.Value, len(elems))
	for i, el := range elems {
		out[i] = el
		rec, ok := el.(*value.Record)
		switch {
		case !ok || !keyed[i]:
		case rec.Ident == nil:
			out[i] = r.ev.withIdentity(rec, &value.Identity{Coll: coll, Key: keys[i]}, i < len(src.fresh) && src.fresh[i])
		case rec.Ident.Key != keys[i]: // it would answer to two keys
			r.fail(diag.E4004.AtLiteral(r.span(src.site(i)), value.KeyArg{Key: keys[i], Coll: coll}, value.KeyArg{Key: rec.Ident.Key, Coll: coll}))
			return nil
		}
	}
	return out
}

// elemKeys are each record's key in keyed list type lt and whether it has one, E3102 on a repeat (TYPES.md §9.1).
func (r *run) elemKeys(elems []value.Value, lt *types.ListType, at *vpath) ([]value.Key, []bool) {
	first := map[value.Key]value.Value{}
	keys, keyed := make([]value.Key, len(elems)), make([]bool, len(elems))
	for i, el := range elems {
		if rec, ok := el.(*value.Record); ok {
			keys[i], keyed[i] = r.repeatedKey(first, rec, lt, at)
		}
	}
	return keys, keyed
}

// repeatedKey is the key of rec, an element of keyed list type lt at at, E3102 when first holds it already; false: rec has none.
func (r *run) repeatedKey(first map[value.Key]value.Value, rec *value.Record, lt *types.ListType, at *vpath) (value.Key, bool) {
	if lt.KeyedBy.Index >= len(rec.Fields) || rec.Fields[lt.KeyedBy.Index] == nil {
		return value.Key{}, false
	}
	kv := rec.Fields[lt.KeyedBy.Index]
	k, _ := std.KeyOf(kv)
	if prev, dup := first[k]; dup {
		b := diag.E3102.AtKey(located(kv, source.Span{}), kv, located(prev, source.Span{}))
		r.soft(b, kv, at.key(k).field(lt.KeyedBy.Name))
	} else {
		first[k] = kv
	}
	return k, true
}

func isNone(v value.Value) bool {
	_, ok := v.(*value.None)
	return ok
}

// coerce converts a value a built-in or a function value passes on as a storage point would (TYPES.md §6.2).
func (r *run) coerce(v value.Value, t types.Type, at syntax.Node) value.Value {
	if v == nil || t == nil || isNone(v) {
		return v
	}
	if s, ok := v.(*value.Symbol); ok {
		return r.valueAs(s, t)
	}
	switch b := unwrapOptional(t).Base().(type) {
	case *types.RefType:
		if _, isRec := v.(*value.Record); isRec {
			return r.entryToRef(v, b, nil, at)
		}
	case *types.RecordType, *types.CaseType, *types.AppliedRecord:
		if _, isRef := v.(*value.Ref); isRef {
			return r.deref(v, at)
		}
	}
	return v
}
