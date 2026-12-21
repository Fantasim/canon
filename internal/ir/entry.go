package ir

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// entryIndex is what Package.Entry reads (BINARY.md §4.11, DECISIONS 606, 686): by let, and by the table a let path names, the entries of every one a dependent type's discriminant path crosses to its discriminant, @reload or not, sorted by key (letEntries). Stage E builds it whole before any package is returned and never writes it again, so concurrent calls are safe. Package.Entry is nil in a hand-built Package, and gives nil for any ref outside the index: a ref into a let no such path crosses, a define table or an enclosing record's table field (emit bin refuses a value read through one, E8019 DependentEnclosingTable).
type entryIndex map[entryKey][]*value.Record

// entryKey names a let, or the table its field path names (Path joined by pathSep).
type entryKey struct{ pkg, value, path string }

// entry is the entry record r names, nil when r targets no let of the index or the let no entry of r's key.
func (x entryIndex) entry(r *value.Ref) *value.Record {
	if r == nil || r.T == nil {
		return nil
	}
	rt, ok := r.T.Base().(*types.RefType)
	if !ok || rt.Target == nil || rt.Target.Kind != types.CollLet {
		return nil
	}
	entries := x[entryKey{rt.Target.Pkg, rt.Target.Name, strings.Join(rt.Target.FieldPath, pathSep)}]
	i, found := slices.BinarySearchFunc(entries, r.Key, func(e *value.Record, k value.Key) int { return compareKeys(e.Ident.Key, k) })
	if !found {
		return nil
	}
	return entries[i]
}

// fillEntries gives every package stage E built its Entry, at the end of stage E: the index of every ref target a dependent type's discriminant path crosses, whatever its source (an earlier field, a record parameter, a dependent map's key; DECISIONS 606), where each ref on the path is into a let or a let path, @reload or not (DECISIONS 686), and the path ends at the discriminant, each target's entries loaded through Host.Value in key order.
func (s *stage) fillEntries(pkgs []*Package) {
	w := &entryWalk{s: s, crossed: map[entryKey]*RefTarget{}, entered: map[Type][][]*entryOrigin{}}
	for _, t := range s.named { //canon:unordered the walk only gathers a set of lets, loaded below in key order
		for _, class := range typeClasses(t) {
			fields, methods := classBody(class)
			w.fields(entryScope{fields: fields})
			w.results(methods)
		}
	}
	for _, u := range s.order {
		if u.p == nil || u.extra { // an extra package's values force nothing but its tables (DECISIONS 752 (5))
			continue
		}
		for _, v := range u.p.Values {
			w.typ(entryScope{}, &v.Type)
		}
		w.results(u.p.Fns)
	}
	idx := entryIndex{}
	for _, k := range slices.SortedFunc(maps.Keys(w.crossed), compareEntryKeys) {
		if entries, ok := s.letEntries(w.crossed[k]); ok {
			idx[k] = entries
		}
	}
	for _, p := range pkgs {
		p.Entry = idx.entry
	}
}

// compareEntryKeys orders lets by package, then name, then field path.
func compareEntryKeys(a, b entryKey) int {
	return cmp.Or(cmp.Compare(a.pkg, b.pkg), cmp.Compare(a.value, b.value), cmp.Compare(a.path, b.path))
}

// entryOrigin is where a type argument's value lies: at the field at, or, when at is nil, in a ref into ref (a dependent map's key) or in the record of fields (a field argument before its path); crossed are the lets the way there crossed, sorted, each once. Two origins alike in these read alike down any path, and there are finitely many, which bounds the walk.
type entryOrigin struct {
	fields  []*Field
	at      *Field
	ref     *RefTarget
	crossed []*RefTarget
}

// entryScope is what the arguments of a type are read from: the fields of the record holding it, the origins of its own parameters, the keys of the dependent maps holding it, innermost last.
type entryScope struct {
	fields []*Field
	params []*entryOrigin
	keys   []*entryOrigin
}

// keyAt is the key a key argument at depth reads: the dependent map's that many out from the innermost holding it (FINGERPRINT.md §4.4); nil past the outermost.
func (sc entryScope) keyAt(depth int) *entryOrigin {
	i := len(sc.keys) - 1 - depth
	if i < 0 || i >= len(sc.keys) {
		return nil
	}
	return sc.keys[i]
}

// entryWalk gathers the lets the discriminant paths of the types it walks cross; entered holds, per applied record and dependent type, the argument origins it was walked with, so that a recursive type whose argument extends a parameter's path (Node(e.successor)) is walked again only while its origins are new.
type entryWalk struct {
	s       *stage
	crossed map[entryKey]*RefTarget
	entered map[Type][][]*entryOrigin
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

// typ walks t: a dependent type's discriminant path, an applied record's fields with its arguments, then every type t holds, a dependent map's value with its key in scope beside the outer ones.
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

// depMap walks the dependent map t: its key, then its value with that key the innermost origin a key argument reads.
func (w *entryWalk) depMap(sc entryScope, t *TypeRef) {
	w.typ(sc, t.Key)
	key := &entryOrigin{}
	if t.Key != nil {
		key.ref = t.Key.Ref
	}
	sc.keys = append(slices.Clip(sc.keys), key)
	w.typ(sc, t.Elem)
}

// app follows the discriminant path of the dependent type t applies, then walks its branches with its arguments.
func (w *entryWalk) app(sc entryScope, t *TypeRef) {
	d, ok := t.Named.(*Dependent)
	if !ok || d.Disc == nil {
		return
	}
	params := w.origins(sc, t.Args)
	if !w.enter(d, params) {
		return
	}
	if d.DiscParam >= 0 && d.DiscParam < len(params) && params[d.DiscParam] != nil {
		w.route(params[d.DiscParam], d)
	}
	for _, b := range d.Branches {
		w.typ(entryScope{params: params}, &b.Type)
	}
}

// applied walks the fields of a record t applies to arguments, which read them; a record without arguments is walked once, as a type stage E reached.
func (w *entryWalk) applied(sc entryScope, t *TypeRef) {
	rec, ok := t.Named.(*Record)
	if !ok || len(t.Args) == 0 {
		return
	}
	params := w.origins(sc, t.Args)
	if w.enter(rec, params) {
		w.fields(entryScope{fields: rec.Fields, params: params})
	}
}

// enter reports t not yet walked with origins like params, and records it.
func (w *entryWalk) enter(t Type, params []*entryOrigin) bool {
	if slices.ContainsFunc(w.entered[t], func(done []*entryOrigin) bool { return slices.EqualFunc(done, params, sameOrigin) }) {
		return false
	}
	w.entered[t] = append(w.entered[t], params)
	return true
}

// sameOrigin reports two origins that read alike down any path; nil for an origin the walk cannot place.
func sameOrigin(a, b *entryOrigin) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.at == b.at && a.ref == b.ref && firstField(a.fields) == firstField(b.fields) && slices.EqualFunc(a.crossed, b.crossed, sameLet)
}

// firstField identifies a record's fields by their first, nil for none.
func firstField(fields []*Field) *Field {
	if len(fields) == 0 {
		return nil
	}
	return fields[0]
}

// sameLet reports two targets of one let.
func sameLet(a, b *RefTarget) bool { return letOf(a) == letOf(b) }

// letOf is the let, or the let path, r targets.
func letOf(r *RefTarget) entryKey { return entryKey{r.Pkg, r.Value, strings.Join(r.Path, pathSep)} }

// origins is where each argument of args is read from in sc; nil for one sc cannot place.
func (w *entryWalk) origins(sc entryScope, args []*Source) []*entryOrigin {
	out := make([]*entryOrigin, len(args))
	for i, a := range args {
		out[i] = w.argOrigin(sc, a)
	}
	return out
}

// argOrigin is where a reads its value in sc: down a's path from the holding record's fields, a parameter's origin or the key of the dependent map a.KeyDepth names; nil when sc cannot place it or the path cannot be followed.
func (w *entryWalk) argOrigin(sc entryScope, a *Source) *entryOrigin {
	var base *entryOrigin
	switch a.From {
	case types.ArgField:
		base = &entryOrigin{fields: sc.fields}
	case types.ArgParam:
		if a.Param >= 0 && a.Param < len(sc.params) {
			base = sc.params[a.Param]
		}
	case types.ArgKey:
		base = sc.keyAt(a.KeyDepth)
	}
	if base == nil {
		return nil
	}
	o, ok := w.follow(base, a.WirePath)
	if !ok {
		return nil
	}
	return o
}

// route follows d's discriminant path from o, where keepAt keeps every let it crossed.
func (w *entryWalk) route(o *entryOrigin, d *Dependent) {
	if end, ok := w.follow(o, d.DiscPath); ok && end.at != nil {
		w.keepAt(end.at, d, end.crossed)
	}
}

// follow is o extended down segs, through records held by value and refs into lets and let paths, @reload or not (indexFields), as the encoder reads them; false for a path that cannot be followed.
func (w *entryWalk) follow(o *entryOrigin, segs []string) (*entryOrigin, bool) {
	if len(segs) == 0 {
		return o, true
	}
	fields, crossed, ok := w.start(o)
	for ok {
		f := fieldAtWire(fields, segs)
		if f == nil {
			return nil, false
		}
		if segs = segs[len(f.WirePath):]; len(segs) == 0 {
			return &entryOrigin{at: f, crossed: crossed}, true
		}
		fields, crossed, ok = w.step(f, crossed)
	}
	return nil, false
}

// start is the fields a path from o reads first, and the lets crossed to reach them.
func (w *entryWalk) start(o *entryOrigin) ([]*Field, []*RefTarget, bool) {
	if o.at != nil {
		return w.step(o.at, o.crossed)
	}
	if o.ref != nil {
		fields, ok := w.s.letFields(o.ref)
		return fields, withLet(o.crossed, o.ref), ok
	}
	return o.fields, o.crossed, true
}

// step is the fields a path continues into after f (indexFields), and crossed with f's let when f is a ref.
func (w *entryWalk) step(f *Field, crossed []*RefTarget) ([]*Field, []*RefTarget, bool) {
	fields, ok := w.s.indexFields(f)
	if f.Type.Kind == types.Ref {
		crossed = withLet(crossed, f.Type.Ref)
	}
	return fields, crossed, ok
}

// withLet is crossed with r's let, sorted by let and each once: a new slice when r's let is new, crossed itself unchanged.
func withLet(crossed []*RefTarget, r *RefTarget) []*RefTarget {
	i, found := slices.BinarySearchFunc(crossed, letOf(r), func(c *RefTarget, k entryKey) int { return compareEntryKeys(letOf(c), k) })
	if found {
		return crossed
	}
	return slices.Insert(slices.Clone(crossed), i, r)
}

// keepAt adds the lets of crossed to the walk's set when f, the last field of a discriminant path, is of d's discriminant type.
func (w *entryWalk) keepAt(f *Field, d *Dependent, crossed []*RefTarget) {
	if f.Type.Kind != d.Disc.Kind || f.Type.Named != d.Disc.Named {
		return
	}
	for _, r := range crossed {
		w.crossed[letOf(r)] = r
	}
}

// indexFields are the fields a path the encoder follows continues into after f: a record's held by value, or the target's of a ref into a let or a let path, @reload or not (letFields; DECISIONS 686).
func (s *stage) indexFields(f *Field) ([]*Field, bool) {
	if f.Type.Kind == types.Ref {
		return s.letFields(f.Type.Ref)
	}
	return s.stepFields(f)
}

// letFields are the fields of the record ref targets when it is a let or a let path, @reload or not.
func (s *stage) letFields(ref *RefTarget) ([]*Field, bool) {
	if ref == nil || ref.Coll != types.CollLet || ref.Value == "" {
		return nil, false
	}
	rec, ok := ref.Elem.(*Record)
	if !ok {
		return nil, false
	}
	return rec.Fields, true
}

// letEntries are the entries of the let ref targets, or of the table or keyed list its let path names, sorted by key (keyedEntries); false when its value is not known.
func (s *stage) letEntries(ref *RefTarget) ([]*value.Record, bool) {
	if len(ref.Path) == 0 {
		return s.refEntries(ref)
	}
	return s.pathEntries(ref.Pkg, ref.Value, ref.Path)
}

// pathEntries are the entries of the table or keyed list the field path names in the let pkg.name, sorted by key.
func (s *stage) pathEntries(pkg, name string, path []string) ([]*value.Record, bool) {
	v, ok := s.in.Host.Value(s.ctx, pkg, name)
	for _, name := range path {
		if !ok {
			return nil, false
		}
		v = recordField(v, name)
		ok = v != nil
	}
	return keyedEntries(v)
}
