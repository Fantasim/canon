package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// cRefType is what a ref is in C: cRefID, cRefString or cRefOther.
type cRefType int

// checkCStructuredConstants is E8019 `CStructuredConstant` at each list or map constant of u whose elements, keys or values are not scalars, Strings, enums or ids: CS-08 stores a list or map constant beside its macros, each element a C scalar, and a structured one has no such form; a let does (CODEGEN.md §8a.4 CS-08, §8a.9, DECISIONS 759 (3)). It depends on no mode, as the other c refusals.
func (s *stage) checkCStructuredConstants(u *unit, es *emitSite) {
	for _, c := range u.consts {
		t := &c.c.Type
		if (t.Kind == types.List || t.Kind == types.Map) && !cScalarElems(t) && onlyConstantKind(es, c.c) {
			u.reportGenConstruct(es, c.span(), diag.KindCStructuredConstant)
		}
	}
}

// cScalarElems reports a list or map type whose elements, keys and values, an optional one by what it holds, are all of cScalarKinds (CODEGEN.md §8a.9, DECISIONS 385, 761 (2)).
func cScalarElems(t *TypeRef) bool {
	return t.Elem != nil && cScalarKinds[cResultOf(t.Elem).Kind] && (t.Key == nil || cScalarKinds[cResultOf(t.Key).Kind])
}

// checkCRefNoIDs is E8019 `CRefNoId` at each list or map constant of u holding a ref with no id, and, but in types mode, whose functions E8014 refuses alone, and at a function a data emit's E8013 refuses (dataRefused), at each ref parameter of a lookup of u and each precomputed ref result, whose C type gen/c cannot write: a parameter is read through its id enum, a result is an id or a pool String key, so a key of any other type has no C form (CODEGEN.md §8a.6 CS-15, §8a.7 CS-24, CS-25, §8a.9, DECISIONS 759 (3)). A ref into another package's table without an id enum is `ForeignTableLookupParam`'s alone (checkForeignTableLookups).
func (s *stage) checkCRefNoIDs(u *unit, es *emitSite) {
	view := s.view(u, es)
	for _, c := range u.consts {
		if cConstRefNoID(view, es, c.c) {
			u.reportGenConstruct(es, c.span(), diag.KindCRefNoId)
		}
	}
	if es.e.Mode == ModeTypes { // a types-mode emit writes no function: E8014's alone (DECISIONS 738)
		return
	}
	for _, site := range s.ownFns(u) {
		if es.e.Mode == ModeData && dataRefused(site) {
			continue
		}
		for _, bad := range cBadRefs(view, es.e, site.fn) {
			u.reportGenConstruct(es, s.itemSpan(bad, site.span()), diag.KindCRefNoId)
		}
	}
}

// dataRefused reports a stored fn data files cannot hold, E8013's: a package fn, or a method with a ref parameter (checkDataFns).
func dataRefused(site *fnSite) bool { return site.recv == nil || refKeyedLookup(site.fn) }

// cConstRefNoID reports a list or map constant of scalar elements, one a ref whose C type is no id (a load.defines ref is DefineKey's), when no other constant refusal judges it.
func cConstRefNoID(view *Package, es *emitSite, c *Const) bool {
	t := &c.Type
	if (t.Kind != types.List && t.Kind != types.Map) || !cScalarElems(t) || !onlyConstantKind(es, c) {
		return false
	}
	return slices.ContainsFunc([]*TypeRef{t.Elem, t.Key}, func(x *TypeRef) bool {
		return x != nil && cNoID(view, es.e, *cResultOf(x))
	})
}

// cNoID reports a ref, not into a load.defines table, whose C type is no id and no String key.
func cNoID(view *Package, e *Emit, t TypeRef) bool {
	return t.Kind == types.Ref && !DefinesRef(t) && !cRefIsID(view, e, t)
}

// cRefIsID, to be exported when gen/c adopts it (DECISIONS 761 (4), owed 59; the audit refuses an export only its package uses), reports whether ref t, held by a package whose view is p and written by emit e, has an id enum as its C type: gen/c's refCType and foreignRefCType, from the IR alone, so the generator and stage E cannot drift (CODEGEN.md §8a.6 CS-15, §8a.9; DECISIONS 761 (4)).
func cRefIsID(p *Package, e *Emit, t TypeRef) bool { return cRefOf(p, e, t) == cRefID }

// cBadRefs are the items of fn that checkCRefNoIDs refuses: its ref parameters when a lookup, its own fn when a precomputed ref result.
func cBadRefs(view *Package, e *Emit, fn *ExportFn) []any {
	var bad []any
	if fn.Kind == FnPrecomputed {
		if t := cResultOf(&fn.Result); t.Kind == types.Ref && !DefinesRef(*t) && cRefOf(view, e, *t) == cRefOther {
			bad = append(bad, fn)
		}
	}
	if fn.Kind != FnLookup {
		return bad
	}
	for _, p := range fn.Params {
		if cNoID(view, e, p.Type) && !noIDEnum(view, TargetC, p.Type) {
			bad = append(bad, p)
		}
	}
	return bad
}

// cResultOf is a precomputed result's type, its present type when optional (gen/c's resultLiteral).
func cResultOf(t *TypeRef) *TypeRef {
	if t.Kind == types.Optional && t.Elem != nil {
		return t.Elem
	}
	return t
}

// cRefOf is ref t's C type as gen/c's refCType chooses it (CS-15), from the IR alone: p is the judged emit's view and e the emit.
func cRefOf(p *Package, e *Emit, t TypeRef) cRefType {
	if t.Ref == nil {
		return cRefOther
	}
	if t.Ref.Pkg == p.Name {
		return cOwnRef(p, e, t)
	}
	return cForeignRef(p, e, t)
}

// cIsStringKey reports a key type C writes as a pool String.
func cIsStringKey(k types.Kind) bool { return k == types.String || k == types.LitUnion }

// cOwnRef is a ref into a let of p: its table's id enum when coded or baked, else the key, a String, or a keyed list's key field's type.
func cOwnRef(p *Package, e *Emit, t TypeRef) cRefType {
	r := t.Ref
	i := slices.IndexFunc(p.Values, func(v *Value) bool { return v.Name == r.Value })
	if r.Coll != types.CollLet || len(r.Path) > 0 || i < 0 || p.Values[i].Type.Elem == nil {
		return cRefString
	}
	v := p.Values[i]
	rec, _ := v.Type.Elem.Named.(*Record)
	switch {
	case rec == nil:
	case v.Type.Kind == types.Table && (v.Type.Coded != nil || namedMode(e) == ModeBaked):
		return cRefID
	case v.Type.KeyedBy != nil:
		if k := slices.IndexFunc(rec.Fields, func(f *Field) bool { return f.Name == v.Type.KeyedBy.Name }); k >= 0 {
			return cKeyRef(p, e, rec.Fields[k].Type)
		}
	}
	return cRefString
}

// cForeignRef is a ref into another package: a coded table's id, or a table's of an owner whose emit c is baked, else its key's type.
func cForeignRef(p *Package, e *Emit, t TypeRef) cRefType {
	r := t.Ref
	rec, _ := r.Elem.(*Record)
	table := rec != nil && r.Coll == types.CollLet && !r.Keyed && !r.Local && len(r.Path) == 0
	owner := ownerEmit(p, r.Pkg, TargetC)
	switch {
	case DefinesRef(t):
	case table && RefLeaf(t).Coded != nil, table && owner != nil && namedMode(owner) == ModeBaked:
		return cRefID
	case t.Key != nil:
		return cKeyRef(p, e, *t.Key)
	}
	return cRefString
}

// cKeyRef is a ref's C type when its key has type k: a String's, another ref's own (an id when its table has one), else no id and no String.
func cKeyRef(p *Package, e *Emit, k TypeRef) cRefType {
	switch {
	case cIsStringKey(k.Kind):
		return cRefString
	case k.Kind == types.Ref:
		return cRefOf(p, e, k)
	}
	return cRefOther
}
