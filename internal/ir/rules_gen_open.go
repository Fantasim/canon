package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// checkForeignOpenEnums is E8019 `OpenEnum` once per enum or coded table of another package that its types-mode emit of a target opens and that an emit of u of that target in another mode references, at the first site holding it, through the types it reaches at any depth: only a types-mode decoder reads an opened enum's unknown members or an opened id's unknown keys (DECISIONS 339, 362, 619).
func (s *stage) checkForeignOpenEnums(u *unit, es *emitSite) {
	reported, view := map[any]bool{}, s.view(u, es)
	for _, site := range s.openSites(u, es) {
		w := openWalk{p: view, e: es.e, seen: map[any]bool{}}
		w.typ(site.t)
		for _, en := range w.found {
			if !reported[en] {
				reported[en] = true
				u.reportGenConstruct(es, site.span, diag.KindOpenEnum)
			}
		}
	}
}

// openSites are the types an emit of u writes (typeSites), then each dependent type's discriminant and branches.
func (s *stage) openSites(u *unit, es *emitSite) []typeSite {
	out := s.typeSites(u, es)
	for _, t := range u.p.Types {
		d, ok := t.(*Dependent)
		if !ok {
			continue
		}
		span := s.itemSpan(d, es.span())
		out = append(out, typeSite{t: d.Disc, span: span})
		for _, b := range d.Branches {
			out = append(out, typeSite{t: &b.Type, span: span})
		}
	}
	return out
}

// openWalk collects the opened enums and coded ids (each *Enum or *IDSet) of other packages a type holds, those of p too with own, through the records, variants, cases and dependent types it reaches, each once.
type openWalk struct {
	p     *Package
	e     *Emit
	seen  map[any]bool
	found []any
	own   bool
}

func (w *openWalk) typ(t *TypeRef) {
	if t == nil || t.Kind == types.VariantKind { // a variant's kind enum reaches none of its cases' fields (CODEGEN.md §4.4)
		return
	}
	w.typ(t.Elem)
	w.typ(t.Key)
	w.codedRef(t)
	if t.Case != nil && !w.seen[t.Case] {
		w.seen[t.Case] = true
		w.fields(t.Case.Fields)
	}
	if t.Named == nil || w.seen[t.Named] {
		return
	}
	w.seen[t.Named] = true
	switch x := t.Named.(type) {
	case *Enum:
		if (w.own || x.Pkg != w.p.Name) && OpenEnum(w.p, w.e, x) {
			w.found = append(w.found, x)
		}
	case *Record:
		w.fields(x.Fields)
	case *Variant:
		for _, c := range x.Cases {
			w.fields(c.Fields)
		}
	case *Dependent:
		w.typ(x.Disc)
		for i := range x.Branches {
			w.typ(&x.Branches[i].Type)
		}
	}
}

// codedRef collects the coded id a ref into a coded table holds when its owner's emit opens it (CODEGEN.md §5.8, DECISIONS 619).
func (w *openWalk) codedRef(t *TypeRef) {
	if t.Coded == nil || t.Ref == nil || w.seen[t.Coded] || !w.own && t.Ref.Pkg == w.p.Name {
		return
	}
	w.seen[t.Coded] = true
	if openedRef(w.p, w.e, t.Ref) {
		w.found = append(w.found, t.Coded)
	}
}

// openedRef reports a ref's coded table that the types-mode emit of e's target of its package opens: e's own open for a table of p, else that of its package's emit of e's target as p imports it (DECISIONS 339, 362, 619).
func openedRef(p *Package, e *Emit, r *RefTarget) bool {
	owner := e
	if r.Pkg != p.Name {
		owner = ownerEmit(p, r.Pkg, e.Target)
	}
	return owner != nil && owner.Target == e.Target && owner.Mode == ModeTypes && slices.Contains(owner.Open, r.Value)
}

// fields walks the types of a class's fields.
func (w *openWalk) fields(fields []*Field) {
	for _, f := range fields {
		w.typ(&f.Type)
	}
}
