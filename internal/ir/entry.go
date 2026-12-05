package ir

import (
	"cmp"
	"maps"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// entryIndex is what Package.Entry reads (BINARY.md §4.11, DECISIONS 606): by let, the entries of every let a dependent type's discriminant path crosses, sorted by key (refEntries). Stage E builds it whole before any package is returned and never writes it again, so concurrent calls are safe.
type entryIndex map[defineKey][]*value.Record

// entry is the entry record r names, nil when r targets no let of the index or the let no entry of r's key.
func (x entryIndex) entry(r *value.Ref) *value.Record {
	if r == nil || r.T == nil {
		return nil
	}
	rt, ok := r.T.Base().(*types.RefType)
	if !ok || rt.Target == nil || rt.Target.Kind != types.CollLet {
		return nil
	}
	entries := x[defineKey{rt.Target.Pkg, rt.Target.Name}]
	i, found := slices.BinarySearchFunc(entries, r.Key, func(e *value.Record, k value.Key) int { return compareKeys(e.Ident.Key, k) })
	if !found {
		return nil
	}
	return entries[i]
}

// fillEntries gives every package stage E built its Entry, at the end of stage E: the index of every ref target a dependent type's discriminant path crosses, whatever its source (an earlier field, a record parameter, a dependent map's key; DECISIONS 606), where the path is one refPath accepts (each ref on it into a let that is not @reload, ending at the discriminant), each let's entries loaded through Host.Value in key order.
func (s *stage) fillEntries(pkgs []*Package) {
	w := &entryWalk{s: s, crossed: map[defineKey]*RefTarget{}, active: map[Type]bool{}}
	for _, t := range s.named { //canon:unordered the walk only gathers a set of lets, loaded below in key order
		for _, class := range typeClasses(t) {
			fields, methods := classBody(class)
			w.fields(entryScope{fields: fields})
			w.results(methods)
		}
	}
	for _, u := range s.order {
		if u.p == nil {
			continue
		}
		for _, v := range u.p.Values {
			w.typ(entryScope{}, &v.Type)
		}
		w.results(u.p.Fns)
	}
	idx := entryIndex{}
	for _, k := range slices.SortedFunc(maps.Keys(w.crossed), compareDefineKeys) {
		if entries, ok := s.refEntries(w.crossed[k]); ok {
			idx[k] = entries
		}
	}
	for _, p := range pkgs {
		p.Entry = idx.entry
	}
}

// compareDefineKeys orders lets by package, then name.
func compareDefineKeys(a, b defineKey) int {
	return cmp.Or(cmp.Compare(a.pkg, b.pkg), cmp.Compare(a.value, b.value))
}

// entryOrigin is where a type argument's value is read: segs down from fields, or from a target of ref (a dependent map's key) when ref is set.
type entryOrigin struct {
	fields []*Field
	ref    *RefTarget
	segs   []string
}

// entryScope is what the arguments of a type are read from: the fields of the record holding it, the origins of its own parameters, the key of the dependent map holding it.
type entryScope struct {
	fields []*Field
	params []*entryOrigin
	key    *entryOrigin
}

// entryWalk gathers the lets the discriminant paths of the types it walks cross; active holds the applied records and dependent types on the walk's stack, which a recursive type does not enter again.
type entryWalk struct {
	s       *stage
	crossed map[defineKey]*RefTarget
	active  map[Type]bool
}

func (w *entryWalk) fields(sc entryScope) {
	for _, f := range sc.fields {
		w.typ(sc, &f.Type)
	}
}

// results walks the result types of fns: a stored result is data too.
func (w *entryWalk) results(fns []*ExportFn) {
	for _, fn := range fns {
		w.typ(entryScope{}, &fn.Result)
	}
}

// typ walks t: a dependent type's discriminant path, an applied record's fields with its arguments, then every type t holds, a dependent map's value with its key in scope.
func (w *entryWalk) typ(sc entryScope, t *TypeRef) {
	if t == nil {
		return
	}
	if t.Kind == types.DepMap {
		w.depMap(sc, t)
		return
	}
	if t.Kind == types.TypeApp {
		w.app(sc, t)
	}
	if t.Kind == types.Record {
		w.applied(sc, t)
	}
	w.typ(sc, t.Elem)
	w.typ(sc, t.Key)
}

// depMap walks the dependent map t: its key, then its value with that key the origin a key argument reads.
func (w *entryWalk) depMap(sc entryScope, t *TypeRef) {
	w.typ(sc, t.Key)
	sc.key = &entryOrigin{}
	if t.Key != nil {
		sc.key.ref = t.Key.Ref
	}
	w.typ(sc, t.Elem)
}

// app follows the discriminant path of the dependent type t applies, then walks its branches with its arguments.
func (w *entryWalk) app(sc entryScope, t *TypeRef) {
	d, ok := t.Named.(*Dependent)
	if !ok || d.Disc == nil || w.active[d] {
		return
	}
	params := w.origins(sc, t.Args)
	if d.DiscParam >= 0 && d.DiscParam < len(params) && params[d.DiscParam] != nil {
		w.route(params[d.DiscParam], d)
	}
	w.active[d] = true
	for _, b := range d.Branches {
		w.typ(entryScope{params: params}, &b.Type)
	}
	delete(w.active, d)
}

// applied walks the fields of a record t applies to arguments, which read them; a record without arguments is walked once, as a type stage E reached.
func (w *entryWalk) applied(sc entryScope, t *TypeRef) {
	rec, ok := t.Named.(*Record)
	if !ok || len(t.Args) == 0 || w.active[rec] {
		return
	}
	w.active[rec] = true
	w.fields(entryScope{fields: rec.Fields, params: w.origins(sc, t.Args)})
	delete(w.active, rec)
}

// origins is where each argument of args is read from in sc; nil for one sc cannot place.
func (w *entryWalk) origins(sc entryScope, args []*Source) []*entryOrigin {
	out := make([]*entryOrigin, len(args))
	for i, a := range args {
		out[i] = argOrigin(sc, a)
	}
	return out
}

// argOrigin is where a reads its value in sc: down the holding record's fields, a parameter's origin extended by a's path, or the dependent map's key.
func argOrigin(sc entryScope, a *Source) *entryOrigin {
	var base *entryOrigin
	switch a.From {
	case types.ArgField:
		base = &entryOrigin{fields: sc.fields}
	case types.ArgParam:
		if a.Param >= 0 && a.Param < len(sc.params) {
			base = sc.params[a.Param]
		}
	case types.ArgKey:
		base = sc.key
	}
	if base == nil {
		return nil
	}
	return &entryOrigin{fields: base.fields, ref: base.ref, segs: slices.Concat(base.segs, a.WirePath)}
}

// route follows d's discriminant path from o: through records held by value and refs into lets that are not @reload (stepFields), to a field of d's discriminant type, where keepAt keeps every let it crossed.
func (w *entryWalk) route(o *entryOrigin, d *Dependent) {
	fields, crossed, ok := o.fields, []*RefTarget(nil), true
	if o.ref != nil {
		fields, ok = w.s.targetFields(o.ref)
		crossed = append(crossed, o.ref)
	}
	for segs := slices.Concat(o.segs, d.DiscPath); ok && len(segs) > 0; {
		f := fieldAtWire(fields, segs)
		if f == nil {
			return
		}
		if segs = segs[len(f.WirePath):]; len(segs) == 0 {
			w.keepAt(f, d, crossed)
			return
		}
		if f.Type.Kind == types.Ref {
			crossed = append(crossed, f.Type.Ref)
		}
		fields, ok = w.s.stepFields(f)
	}
}

// keepAt adds the lets of crossed to the walk's set when f, the last field of a discriminant path, is of d's discriminant type.
func (w *entryWalk) keepAt(f *Field, d *Dependent, crossed []*RefTarget) {
	if f.Type.Kind != d.Disc.Kind || f.Type.Named != d.Disc.Named {
		return
	}
	for _, r := range crossed {
		w.crossed[defineKey{r.Pkg, r.Value}] = r
	}
}
