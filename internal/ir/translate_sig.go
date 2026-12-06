package ir

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// e9006At is one E9006 variant's constructor (ERRORS.md E9006).
type e9006At func(span source.Span, param, fn string, typ diag.TypeArg) *diag.Builder

// checkTranslatedParams is E9006 on a parameter of a kind CONFORMANCE.md §2.1 refuses, its variant naming the way out, and E9007 on a refinement not checkable at run time; false when one is refused (DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM), 526 (D-LISTPARAM), 531 (D-KEYREAD)). refused names the parameters E9006 refuses, whose uses report nothing more (DECISIONS 645).
func (s *stage) checkTranslatedParams(u *unit, site *fnSite) (refused map[string]bool, ok bool) {
	ok, refused = true, map[string]bool{}
	file := site.obj.File()
	for i, p := range site.sig.Params {
		if i >= len(site.decl.Params) || i >= len(site.fn.Params) {
			return refused, false
		}
		dp, name := site.decl.Params[i], site.fn.Params[i].Name
		at := file.Span(dp.Name)
		if refuse := paramRefusal(p); refuse != nil {
			u.report(refuse(at, name, site.label, p))
			ok, refused[name] = false, true
			continue
		}
		if r := uncheckableParam(p); r != nil {
			u.report(diag.E9007.AtParam(at, s.refinementSpan(file, dp.Type, r), name, site.label))
			ok = false
		}
	}
	return refused, ok
}

// paramRefusal is the E9006 variant refusing a parameter of type t, nil for an admitted one: a scalar, `T?` and `[T]` of a scalar, a record, `R?`, a variant (CONFORMANCE.md §2.1). A map is `map`, a list of anything else or `[T]?` is `list`, a ref (optional or not) is `ref`; `V?`, an asset, a table, a define record and a dependent type are `param`.
func paramRefusal(t types.Type) e9006At {
	inner, optional := unwrapOptional(t)
	switch b := inner.Base().(type) {
	case *types.MapType, *types.DepMapType:
		return diag.E9006.AtMap
	case *types.RefType:
		return diag.E9006.AtRef
	case *types.ListType:
		return listRefusal(b, optional)
	case *types.VariantType:
		if optional {
			return diag.E9006.AtParam
		}
		return nil
	}
	if structuredRecord(inner) != nil || portableScalar(inner) {
		return nil
	}
	return diag.E9006.AtParam
}

// listRefusal is `[T]`'s: `[T]?` and a list of anything but scalars, a keyed list of records included, are `list` (DECISIONS 526 (D-LISTPARAM)).
func listRefusal(l *types.ListType, optional bool) e9006At {
	if optional || !portableScalar(l.Elem) {
		return diag.E9006.AtList
	}
	return nil
}

// uncheckableParam is the first refinement of an admitted parameter that generated code cannot check: on the value, on an optional's value, on a list's elements; a list parameter's own element count is checked (CONFORMANCE.md §2.1, §2.3), a list local's is not (§2.2).
func uncheckableParam(t types.Type) *types.Refined {
	inner, _ := unwrapOptional(t)
	l, isList := inner.Base().(*types.ListType)
	if !isList {
		return uncheckable(inner)
	}
	if r := refinement(inner, func(r *types.Refined) bool { return r.Where != nil || r.Pattern != nil }); r != nil {
		return r
	}
	return uncheckable(l.Elem)
}

// unwrapOptional is T for `T?`, with true; t itself otherwise.
func unwrapOptional(t types.Type) (types.Type, bool) {
	if o, ok := t.Base().(*types.OptionalType); ok {
		return o.Elem, true
	}
	return t, false
}

// portableScalar reports a scalar of CONFORMANCE.md §2.1: Bool, an integer, Float, Float32, String but an asset, Duration, an enum.
func portableScalar(t types.Type) bool {
	return scalarKinds[t.Base().Kind()] && !isAsset(t)
}

// structuredRecord is t's declared record, nil for any other type: a define record and a record applied to arguments are no plain record (CONFORMANCE.md §2.1, §2.6).
func structuredRecord(t types.Type) *types.RecordType {
	r, ok := t.Base().(*types.RecordType)
	if !ok || r.Kind() != types.Record {
		return nil
	}
	return r
}

// checkTranslatedResult is E9004 and E9007 on a translated fn's result: a scalar or a ref, a buildable record, or an optional of these (CONFORMANCE.md §2.1, §2.6; DECISIONS 525 (D-OPTPARAM), 527 (D-RECRESULT)).
func (s *stage) checkTranslatedResult(u *unit, site *fnSite) bool {
	file, res := site.obj.File(), site.sig.Result
	var at source.Span
	if site.decl.Result != nil {
		at = file.Span(site.decl.Result)
	} else {
		at = site.span()
	}
	inner, _ := unwrapOptional(res)
	rec := structuredRecord(inner)
	if rec == nil && (!resultKinds[inner.Base().Kind()] || isAsset(inner)) {
		u.report(diag.E9004.AtType(at, site.label, res))
		return false
	}
	if r := uncheckable(inner); r != nil {
		u.report(diag.E9007.AtResult(at, s.refinementSpan(file, site.decl.Result, r), site.label))
		return false
	}
	if rec == nil {
		return true
	}
	w := &buildWalk{s: s, u: u, site: site, at: at, res: res, open: map[*types.RecordType]bool{}, done: map[*types.RecordType]bool{}, ok: true}
	w.record(rec, nil)
	return w.ok
}

// isAsset reports an asset type, a String refined by asset(…) (TYPES.md §13.4).
func isAsset(t types.Type) bool {
	return refinement(t, func(r *types.Refined) bool { return r.Asset != nil }) != nil
}

// uncheckable is the first refinement generated code cannot check: `where`, a regex, a length (a list parameter's own count is uncheckableParam's).
func uncheckable(t types.Type) *types.Refined {
	return refinement(t, func(r *types.Refined) bool {
		return r.Where != nil || r.Pattern != nil || r.Range != nil && !checkedRanges[r.Of.Base().Kind()]
	})
}

// refinement is the first refinement of t, through aliases, that bad holds for.
func refinement(t types.Type, bad func(*types.Refined) bool) *types.Refined {
	for t != nil {
		switch x := t.(type) {
		case *types.Refined:
			if bad(x) {
				return x
			}
			t = x.Of
		case *types.Alias:
			t = x.Def
		default:
			return nil
		}
	}
	return nil
}

// refinementSpan is where the written type states r: its `where` predicate or its argument
// list; the whole written type when r comes from an alias it names.
func (s *stage) refinementSpan(file *syntax.File, written syntax.Type, r *types.Refined) source.Span {
	if written == nil {
		return file.Span(written)
	}
	var found syntax.Node
	syntax.Inspect(written, func(n syntax.Node) bool {
		if st, ok := n.(syntax.Type); ok && found == nil && s.info.TypeExprs[st] == types.Type(r) {
			found = n
		}
		return found == nil
	})
	switch x := found.(type) {
	case *syntax.WhereType:
		return file.Span(x.Pred)
	case *syntax.NamedType:
		if x.Args != nil {
			return file.Span(x.Args)
		}
	}
	return file.Span(written)
}

// buildWalk judges the record a translated fn returns, and every record its fields hold, by CONFORMANCE.md §2.6 (DECISIONS 527 (D-RECRESULT)): each record once, open while its fields are walked, so a field reaching an open record is the cycle's E9004 `field`. Each finding names the declared result type res, a field by its dotted path from the returned record, and a check or stored fn by the record declaring it.
type buildWalk struct {
	s          *stage
	u          *unit
	site       *fnSite
	at         source.Span
	res        types.Type
	open, done map[*types.RecordType]bool
	ok         bool
}

// record is E9004 `check` for a declared check (a `warn` builds), `stored` for each stored export fn the make hook would take, then each field's findings; path leads from the returned record to r.
func (w *buildWalk) record(r *types.RecordType, path []string) {
	if w.done[r] {
		return
	}
	w.done[r], w.open[r] = true, true
	if slices.ContainsFunc(r.Checks, func(c *syntax.CheckDecl) bool { return c.Keyword == syntax.KwCheck }) {
		w.refuse(diag.E9004.AtCheck(w.at, w.site.label, w.res, r))
	}
	for _, m := range r.Methods {
		if m.Export && kindOf(m.Type, true) != FnTranslated {
			w.refuse(diag.E9004.AtStored(w.at, w.site.label, w.res, r, m.Name))
		}
	}
	for _, f := range r.Fields {
		w.field(r, f, append(slices.Clone(path), f.Name))
	}
	delete(w.open, r)
}

// field is E9004 `input` for a runtime input, `field` for a type other than a scalar, an optional scalar or a buildable record (one reaching an open record included), and E9007 `field` for a refinement other than a range or a sized type.
func (w *buildWalk) field(r *types.RecordType, f *types.Field, path []string) {
	dotted := strings.Join(path, qnameSep)
	if f.Input != nil {
		w.refuse(diag.E9004.AtInput(w.at, w.site.label, w.res, dotted))
		return
	}
	inner, _ := unwrapOptional(f.Type)
	if sub := structuredRecord(inner); sub != nil && !w.open[sub] {
		w.record(sub, path)
		return
	}
	if !portableScalar(inner) {
		w.refuse(diag.E9004.AtField(w.at, w.site.label, w.res, dotted, f.Type))
		return
	}
	if ref := uncheckable(inner); ref != nil {
		w.refuse(diag.E9007.AtField(w.at, w.s.fieldRefinement(r, f.Name, ref, w.at), dotted, w.res, w.site.label))
	}
}

func (w *buildWalk) refuse(b *diag.Builder) {
	w.ok = false
	w.u.report(b)
}

// fieldRefinement is where r's field name states ref (refinementSpan), or, when r has no body declaring it, at.
func (s *stage) fieldRefinement(r *types.RecordType, name string, ref *types.Refined, at source.Span) source.Span {
	if r.Decl == nil || r.Decl.Body == nil {
		return at
	}
	o := s.info.Defs[r.Decl.Name]
	d := fieldDecl(r.Decl.Body.Items, name)
	if o == nil || d == nil {
		return at
	}
	return s.refinementSpan(o.File(), d.Type, ref)
}
