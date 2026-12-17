package edit

import (
	"errors"
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// statedRefs are the refs and keyed elements a Rename of key in x's root, a table tt with no value, rewrites, as
// refsOf lists them but the root's own, read from its .canon items (statesAll); cause when listing one needs a
// value: computed, in JSON, or in another let with none (API.md R7, E12, E19; DECISIONS 697).
func (x *opCtx) statedRefs(key string, tt *types.TableType, items []item, cause error) ([]Ref, []resolution, error) {
	s, root, res := x.a.snap, x.res.root, x.res
	res.Steps = []Step{{Seg: entrySeg(value.Key{S: key}), Container: root.obj.Type()}} // the entry's step, its value none
	tg := &target{ident: &value.Identity{Coll: s.letCollOf(root, tt), Key: value.Key{S: key}}, s: s, paths: map[*types.Collection]bool{}, res: res}
	tg.objects = s.entryObjects(tg.ident)
	if tg.mayHold(root.obj.Type()) && !s.statesAll(tg, tt, items) {
		return nil, nil, cause
	}
	sc := s.newScan(tg)
	sc.w.strict = func(r rootRef, err error) error {
		if r.obj == root.obj {
			return nil // its items, which the names below read
		}
		return tg.missing(r, err)
	}
	switch err := sc.lets(x.a.ctx); {
	case errors.Is(err, ErrNoValue):
		return nil, nil, cause // another let holding a ref has no value: listing it needs one
	case err != nil:
		return nil, nil, err
	}
	l, covers := sc.listed()
	names, shared := s.nameRefs(tg, covers, sc.uses)
	l.refs, l.shared = append(l.refs, names...), shared
	slices.SortFunc(l.refs, s.refOrder)
	return x.judgedRefs(l)
}

// letCollOf is the collection of r's let, a table of type tt, as the checker interned it, which
// every ref type and key naming it shares; one of its own when none names it, which no value
// then refers to.
func (s *Snapshot) letCollOf(r rootRef, tt *types.TableType) *types.Collection {
	is := func(c *types.Collection) bool {
		return c != nil && c.Kind != types.CollField && len(c.FieldPath) == 0 && c.Pkg == r.obj.Pkg() && c.Name == r.obj.Name()
	}
	seen := map[types.Type]bool{}
	if c := collIn(tt.Elem, is, seen); c != nil {
		return c
	}
	for _, t := range s.info.TypeExprs { //canon:unordered every match is the one interned collection
		if c := collIn(t, is, seen); c != nil {
			return c
		}
	}
	for _, c := range s.info.Keys { //canon:unordered every match is the one interned collection
		if is(c) {
			return c
		}
	}
	for _, c := range s.info.NameKeys { //canon:unordered every match is the one interned collection
		if is(c) {
			return c
		}
	}
	for _, t := range s.info.Types { //canon:unordered every match is the one interned collection
		if c := collIn(t, is, seen); c != nil {
			return c
		}
	}
	return &types.Collection{Kind: types.CollLet, Pkg: r.obj.Pkg(), Name: r.obj.Name(), Elem: tt.Elem}
}

// collIn is the collection a ref type t is made of names when is accepts it, nil for none; seen
// holds the types already walked.
func collIn(t types.Type, is func(*types.Collection) bool, seen map[types.Type]bool) *types.Collection {
	var found *types.Collection
	typeHolds(t, func(b types.Type) (holds, decided bool) {
		if rt, isRef := b.(*types.RefType); isRef && is(rt.Target) {
			found = rt.Target
			return true, true
		}
		return false, false
	}, seen)
	return found
}

// statesAll reports every value that could hold tg, in items, the entries of a table of type tt,
// and in the defaults its entries take, stated by a key token or a literal of them (API.md R7):
// none computed. A JSON source (nil items) states none the checker read.
func (s *Snapshot) statesAll(tg *target, tt *types.TableType, items []item) bool {
	if items == nil {
		return false
	}
	for _, it := range items {
		if b := braceOf(it.node); b != nil && !s.statesIn(tg, b) {
			return false
		}
	}
	return !slices.ContainsFunc(defaultsOf(tt.Elem), func(f *types.Field) bool {
		return tg.mayHold(f.Type) && !s.statesIn(tg, f.Default)
	})
}

// statesIn reports every expression of n whose type could hold tg a key token or a literal holding
// only such expressions (statedForm).
func (s *Snapshot) statesIn(tg *target, n syntax.Node) bool {
	all := true
	syntax.Inspect(n, func(c syntax.Node) bool {
		e, isExpr := c.(syntax.Expr)
		switch {
		case c == nil || !all:
			return false
		case !isExpr || !tg.mayHold(s.info.Types[e]):
			return true
		}
		descend, stated := s.statedForm(e)
		all = stated
		return descend
	})
	return all
}

// statedForm is how e states a value: a literal whose parts state it (descend), a token stating it
// (a bare key no scope resolves, typed `ref`; a constant literal), or neither: code computes it.
func (s *Snapshot) statedForm(e syntax.Expr) (descend, stated bool) {
	switch x := e.(type) {
	case *syntax.BraceLit:
		return true, len(x.Clauses) == 0
	case *syntax.ListLit, *syntax.ParenExpr, *syntax.TypedLit:
		return true, true
	case *syntax.IdentExpr:
		_, isRef := baseOf(s.info.Types[x]).(*types.RefType)
		return false, isRef && s.scopeName(x) == nil
	case *syntax.StringLit:
		_, constant := constString(x)
		return false, constant
	case *syntax.RawStringLit, *syntax.IntLit, *syntax.FloatLit, *syntax.DurationLit, *syntax.BoolLit, *syntax.NoneLit:
		return false, true
	}
	return false, false
}

// defaultsOf are the fields with a default of the records a value of t is made of, each once.
func defaultsOf(t types.Type) []*types.Field {
	var out []*types.Field
	typeHolds(t, func(b types.Type) (holds, decided bool) {
		for _, f := range fieldsOf(b) {
			if f.Default != nil {
				out = append(out, f)
			}
		}
		return false, false
	}, map[types.Type]bool{})
	return out
}
