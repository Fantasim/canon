package edit

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// regionOf is the smallest item enclosing res's value and the fields its type is computed from
// (log-2026-09-29 U-E22-r): the record holding the shallowest field on the way whose type a
// field beside it computes, or that computes one; res's value itself when there is none.
func regionOf(res resolution) string {
	for i, st := range res.Steps {
		rec, ok := res.parent(i).(*value.Record)
		if !ok || st.Seg.Kind != SegField {
			continue
		}
		fields := fieldsOf(rec.T)
		if k := fieldIndex(fields, st.Seg.Name); k >= 0 && (len(fields[k].DependsOn) > 0 || drives(fields, k)) {
			return (&opCtx{res: res}).pathAt(i)
		}
	}
	return res.Canonical
}

// drives reports field k of fields read by the type of another (TYPES.md §11).
func drives(fields []*types.Field, k int) bool {
	return slices.ContainsFunc(fields, func(f *types.Field) bool { return slices.Contains(f.DependsOn, k) })
}

// enclosing is the canonical path of the item holding the value at path, false for a root.
func enclosing(path string) (string, bool) {
	p, err := Parse(path)
	if err != nil || len(p.Segs) == 0 {
		return "", false
	}
	p.Segs = p.Segs[:len(p.Segs)-1]
	return p.String(), true
}

// touchesDependent reports x's path going through a field whose type a value computes, or that computes one, or a record with
// a default reading through a ref, or the value it writes holding one (API.md E6, E15, E22): what a later operation's inverse
// may need typed, or its default computed, after another's.
func (x *opCtx) touchesDependent() bool {
	for i, st := range x.res.Steps {
		rec, ok := x.res.parent(i).(*value.Record)
		if !ok || st.Seg.Kind != SegField {
			continue
		}
		fields := fieldsOf(rec.T)
		if k := fieldIndex(fields, st.Seg.Name); k >= 0 && (computed(fields[k].Type) || drives(fields, k) || derefs(rec.T)) {
			return true
		}
	}
	t, err := x.a.snap.Type(x.res.Resolved)
	if err != nil {
		return true
	}
	return typeHolds(t, func(b types.Type) (holds, decided bool) {
		holds = computed(b) || derefs(b)
		return holds, holds
	}, map[types.Type]bool{})
}

// derefs reports a default of record or case t that may read through a ref what another operation writes (API.md E22): it names
// a field whose type holds one, or reads inside a typed literal, whose own defaults may (TYPES.md 15).
func derefs(t types.Type) bool {
	fields := fieldsOf(t)
	return slices.ContainsFunc(fields, func(f *types.Field) bool {
		return f.Default != nil && (readsLiteral(f.Default) || slices.ContainsFunc(fields, func(g *types.Field) bool {
			return namesField(f.Default, g.Name) && typeHolds(g.Type, isRef, map[types.Type]bool{})
		}))
	})
}

// isRef decides a type whose values are refs, or may hold one a value computes (typeHolds).
func isRef(b types.Type) (holds, decided bool) {
	holds = b.Kind() == types.Ref || computed(b)
	return holds, holds
}

// readsLiteral reports a typed literal inside default d, not d itself.
func readsLiteral(d syntax.Expr) bool {
	d, found := syntax.Unparen(d), false
	syntax.Inspect(d, func(n syntax.Node) bool {
		_, isLit := n.(*syntax.TypedLit)
		found = found || isLit && n != d
		return !found
	})
	return found
}

// drifted reports x writing over a value a spread or a name gives, all of it or a part, that an earlier operation changed or
// may have: x's inverse holds it as it stands, not as before the request (API.md E22). An index or a renamed key of the base
// may name another value there.
func (x *opCtx) drifted() bool {
	if x.j == nil || x.a.step <= 0 {
		return false
	}
	c := x.j.last()
	if c.state != stSpread && (c.state != stTree || c.mode != ModeCanon || x.a.snap.opaqueIn(c.node) == 0) {
		return false
	}
	if x.a.renamed || slices.ContainsFunc(x.res.Steps, Step.counted) {
		return true
	}
	was, err := x.a.base.openText(x.res.Canonical)
	return err != nil || !sameText(was.Target, x.res.Target)
}

// counted reports st naming its item by its place.
func (st Step) counted() bool {
	lt, isList := declaredBase(st.Container, nil).(*types.ListType)
	return st.Seg.Kind == SegPos || isList && lt.KeyedBy == nil
}

// feedsDefault reports x writing what a default may name, a constant or a field of the same record (E3010): the inverse of a
// later operation may give back a value that default equals meanwhile, and leave it out (API.md E6, E22).
func (x *opCtx) feedsDefault() bool {
	if o := x.res.root.obj; o != nil && o.Kind() == check.ObjConst {
		return true
	}
	for i, st := range x.res.Steps {
		rec, isRec := x.res.parent(i).(*value.Record)
		if isRec && slices.ContainsFunc(fieldsOf(rec.T), func(f *types.Field) bool { return f.Default != nil && namesField(f.Default, st.Seg.Name) }) {
			return true
		}
	}
	return false
}

// namesField reports a default naming a field of its record called name.
func namesField(def syntax.Expr, name string) bool {
	found := false
	syntax.Inspect(def, func(n syntax.Node) bool {
		id, isIdent := n.(*syntax.IdentExpr)
		_, isSelf := n.(*syntax.SelfExpr)
		found = found || isSelf || isIdent && id.Name == name
		return !found
	})
	return found
}

// computed reports a type holding an application, a dependent union or map, or an applied
// record (SPEC 5.11), not crossing records.
func computed(t types.Type) bool {
	switch x := baseOf(t).(type) {
	case *types.TypeAppType, *types.DepUnionType, *types.DepMapType, *types.AppliedRecord:
		return true
	case *types.OptionalType:
		return computed(x.Elem)
	case *types.ListType:
		return computed(x.Elem)
	case *types.MapType:
		return computed(x.Key) || computed(x.Value)
	case *types.LitUnionType:
		return computed(x.Of)
	}
	return false
}
