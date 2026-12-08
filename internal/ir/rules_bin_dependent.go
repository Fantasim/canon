package ir

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// checkBinDependents is E8019 `DependentEnclosingTable`, its bin variant, where emit bin writes a present dependent value whose discriminant path crosses a ref into a table field of an enclosing record: its targets differ per enclosing value, so Package.Entry, indexed per let, cannot resolve it (BINARY.md §4.11, DECISIONS 606, 686). It is reported at each value the emit selects that holds one, in its fields, elements, keys, map values, the arm its dependent values take and its stored method results; and, when the emit writes the package's `$fns` carrier, at each package fn whose stored result holds one. The search reads values as binwire's encoder does (member.go): the member a discriminant selects, a record parameter's and a dependent map key's values, a @reload let and a let path included, so only the arm written is searched and every other path stays accepted.
func (s *stage) checkBinDependents(u *unit, es *emitSite) {
	w := &binWalk{s: s, reach: map[Type]bool{}, clean: map[binKey]bool{}, recvs: map[*ExportFn]map[*value.Record]*Instance{}, entries: map[entryKey][]*value.Record{}}
	report := func(span source.Span) {
		u.report(diag.E8019.AtBin(span, diag.KindDependentEnclosingTable, wayOf[diag.KindDependentEnclosingTable]))
	}
	for _, v := range selectedValues(u, es.e) {
		if w.holds(binScope{}, &v.v.Type, v.v.V) {
			report(v.span().span())
		}
		if v.v.Name != u.p.FnsValue {
			continue
		}
		for _, fn := range u.p.Fns {
			if site := s.fnObjs[fn]; site != nil && w.stored(binScope{}, fn, fn.Value, fn.Table) {
				report(site.span())
			}
		}
	}
}

// binScope is what a type argument reads where the encoder stands (binwire's scope): the record holding the value, the arguments of the record type or dependent type applied there, and the keys of the dependent maps holding it, innermost last.
type binScope struct {
	rec    *value.Record
	params []binArg
	keys   []value.Value
}

// binArg is an argument's value, nil when it cannot be read; enclosing when reading it crossed a ref into an enclosing record's table field.
type binArg struct {
	v         value.Value
	enclosing bool
}

// binKey is a composite met at a type in the record that holds it.
type binKey struct {
	t   *TypeRef
	v   value.Value
	rec *value.Record
}

// binWalk is one emit's search: reach holds the records and variants known to hold, or not, a dependent value somewhere below them; clean the composites found clean in a scope without arguments; recvs each stored method's instances by receiver; entries each let's, or let path's, entries by key (pathEntries).
type binWalk struct {
	s       *stage
	reach   map[Type]bool
	clean   map[binKey]bool
	recvs   map[*ExportFn]map[*value.Record]*Instance
	entries map[entryKey][]*value.Record
}

// binHolders dispatch the search of a present value on its type's kind (DECISIONS 26): the kinds the encoder writes that can hold a dependent value; nil for one that cannot.
var binHolders [types.Error + 1]func(*binWalk, binScope, *TypeRef, value.Value) bool

func init() {
	binHolders[types.Optional] = func(w *binWalk, sc binScope, t *TypeRef, v value.Value) bool { return w.holds(sc, t.Elem, v) }
	binHolders[types.TypeApp] = (*binWalk).app
	binHolders[types.Record], binHolders[types.Variant], binHolders[types.Case] = (*binWalk).record, (*binWalk).record, (*binWalk).record
	binHolders[types.List], binHolders[types.Table] = (*binWalk).list, (*binWalk).table
	binHolders[types.Map], binHolders[types.DepMap] = (*binWalk).mapValue, (*binWalk).mapValue
}

// holds reports a present dependent value in v, of type t, read in sc, whose discriminant path crosses a ref into an enclosing record's table field; a none, and a type that holds no dependent value, are not searched.
func (w *binWalk) holds(sc binScope, t *TypeRef, v value.Value) bool {
	if _, none := v.(*value.None); t == nil || v == nil || none || int(t.Kind) >= len(binHolders) || binHolders[t.Kind] == nil || !w.mayHold(t) {
		return false
	}
	key := binKey{t: t, v: v, rec: sc.rec}
	memo := len(sc.params) == 0 && len(sc.keys) == 0 && composite(v)
	if memo && w.clean[key] {
		return false
	}
	if binHolders[t.Kind](w, sc, t, v) {
		return true
	}
	if memo {
		w.clean[key] = true
	}
	return false
}

// app judges the dependent value v of the type application t as the encoder writes it: its discriminant read from t's argument, crossing a ref into an enclosing record's table field or not, then v in the arm the member selects, with t's arguments in scope (an argument read leniently, nil when it cannot be).
func (w *binWalk) app(sc binScope, t *TypeRef, v value.Value) bool {
	d, ok := t.Named.(*Dependent)
	if !ok || d.Disc == nil || d.DiscParam < 0 || d.DiscParam >= len(t.Args) {
		return false
	}
	args := w.args(sc, t.Args)
	disc := args[d.DiscParam]
	if disc.enclosing {
		return true
	}
	end, enclosing := w.follow(disc.v, d.DiscPath)
	if enclosing {
		return true
	}
	m, ok := value.ArmIndex(end)
	if !ok || m < 0 || m >= len(d.ByMember) || d.ByMember[m] < 0 || d.ByMember[m] >= len(d.Branches) {
		return false
	}
	return w.holds(binScope{params: args}, &d.Branches[d.ByMember[m]].Type, v)
}

// record searches the fields the encoder writes of a record or case value of t's declaration, in its own scope (a record type's arguments read where it stands), then its stored results.
func (w *binWalk) record(sc binScope, t *TypeRef, v value.Value) bool {
	r, ok := v.(*value.Record)
	if !ok || !ofDecl(t, r) {
		return false
	}
	fields, fns := classBody(valueClass(t, r))
	inner := binScope{rec: r}
	if t.Kind == types.Record {
		inner.params = w.args(sc, t.Args)
	}
	for i, f := range fields {
		if f.Input == nil && i < len(r.Fields) && w.holds(inner, &f.Type, r.Fields[i]) {
			return true
		}
	}
	return slices.ContainsFunc(fns, func(fn *ExportFn) bool {
		in := w.instance(fn, r)
		return in != nil && w.stored(inner, fn, in.Result, in.Table)
	})
}

// args are the values srcs read in sc, each down its wire path from the holding record, an argument of the enclosing application or a dependent map's key (binwire's arg).
func (w *binWalk) args(sc binScope, srcs []*Source) []binArg {
	out := make([]binArg, len(srcs))
	for i, s := range srcs {
		if s != nil {
			out[i] = w.arg(sc, s)
		}
	}
	return out
}

func (w *binWalk) arg(sc binScope, s *Source) binArg {
	var base binArg
	switch s.From {
	case types.ArgField:
		if sc.rec != nil {
			base.v = sc.rec
		}
	case types.ArgParam:
		if s.Param >= 0 && s.Param < len(sc.params) {
			base = sc.params[s.Param]
		}
	case types.ArgKey:
		if i := len(sc.keys) - 1 - s.KeyDepth; i >= 0 && i < len(sc.keys) {
			base.v = sc.keys[i]
		}
	}
	if base.enclosing || base.v == nil {
		return base
	}
	v, enclosing := w.follow(base.v, s.WirePath)
	return binArg{v: v, enclosing: enclosing}
}

// follow reads v down the wire path segs through records and refs, as binwire's follow does: a ref into a let or a let path resolved to its entry; true when it crosses a ref into an enclosing record's table field, which Package.Entry cannot resolve; nil for a value it cannot read.
func (w *binWalk) follow(v value.Value, segs []string) (value.Value, bool) {
	for len(segs) > 0 && v != nil {
		r, enclosing := w.deref(v)
		if enclosing || r == nil {
			return nil, enclosing
		}
		i := slices.IndexFunc(ownFields(r.T), func(f *types.Field) bool { return atWire(f, segs) })
		if i < 0 || i >= len(r.Fields) {
			return nil, false
		}
		v, segs = r.Fields[i], segs[len(ownFields(r.T)[i].WirePath):]
	}
	if _, none := v.(*value.None); none {
		return nil, false
	}
	return v, false
}

// atWire reports a field written under its own key whose wire path starts segs.
func atWire(f *types.Field, segs []string) bool {
	n := len(f.WirePath)
	return !f.Inline && f.Pairs == nil && n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n])
}

// deref is the record v is, or the entry the ref v names in a let or a let path; true for a ref into an enclosing record's table field.
func (w *binWalk) deref(v value.Value) (*value.Record, bool) {
	switch x := v.(type) {
	case *value.Record:
		return x, false
	case *value.Ref:
		if x.T == nil {
			return nil, false
		}
		rt, ok := x.T.Base().(*types.RefType)
		if !ok || rt.Target == nil {
			return nil, false
		}
		if rt.Target.Kind == types.CollField {
			return nil, true
		}
		return w.entry(rt.Target, x.Key), false
	}
	return nil, false
}

// entry is the entry of key in the let, or let path, c names; nil for none.
func (w *binWalk) entry(c *types.Collection, key value.Key) *value.Record {
	if c.Kind != types.CollLet {
		return nil
	}
	k := entryKey{c.Pkg, c.Name, strings.Join(c.FieldPath, pathSep)}
	entries, ok := w.entries[k]
	if !ok {
		entries, _ = w.s.pathEntries(c.Pkg, c.Name, c.FieldPath)
		w.entries[k] = entries
	}
	i, found := slices.BinarySearchFunc(entries, key, func(e *value.Record, k value.Key) int { return compareKeys(e.Ident.Key, k) })
	if !found {
		return nil
	}
	return entries[i]
}

// ofDecl reports a record value r of the record, or of a case of the variant, t names.
func ofDecl(t *TypeRef, r *value.Record) bool {
	c := dataClassOf(r.T)
	switch n := t.Named.(type) {
	case *Record:
		return c.kase == "" && c.qname == n.QName()
	case *Variant:
		return c.kase != "" && c.qname == n.QName()
	}
	return false
}

// stored reports a stored fn's result or lookup cells holding what holds finds; a translated fn writes nothing.
func (w *binWalk) stored(sc binScope, fn *ExportFn, result value.Value, table *LookupTable) bool {
	if !isStoredFn(fn) || !w.mayHold(&fn.Result) {
		return false
	}
	return w.holds(sc, &fn.Result, result) || slices.ContainsFunc(cellsOf(table), func(c value.Value) bool { return w.holds(sc, &fn.Result, c) })
}

// instance is fn's instance for the receiver r, nil for none.
func (w *binWalk) instance(fn *ExportFn, r *value.Record) *Instance {
	idx, ok := w.recvs[fn]
	if !ok {
		idx = make(map[*value.Record]*Instance, len(fn.Instances))
		for _, in := range fn.Instances {
			if idx[in.Recv] == nil {
				idx[in.Recv] = in
			}
		}
		w.recvs[fn] = idx
	}
	return idx[r]
}

func (w *binWalk) list(sc binScope, t *TypeRef, v value.Value) bool {
	l, ok := v.(*value.List)
	return ok && slices.ContainsFunc(l.Elems, func(e value.Value) bool { return w.holds(sc, t.Elem, e) })
}

func (w *binWalk) table(sc binScope, t *TypeRef, v value.Value) bool {
	tbl, ok := v.(*value.Table)
	return ok && slices.ContainsFunc(tbl.Entries, func(e *value.Record) bool { return w.holds(sc, t.Elem, e) })
}

// mapValue searches a map's keys, then its values; each value of a dependent map with its key the innermost a key argument reads.
func (w *binWalk) mapValue(sc binScope, t *TypeRef, v value.Value) bool {
	m, ok := v.(*value.Map)
	if !ok || len(m.Keys) != len(m.Vals) {
		return false
	}
	if slices.ContainsFunc(m.Keys, func(k value.Value) bool { return w.holds(sc, t.Key, k) }) {
		return true
	}
	for i, e := range m.Vals {
		inner := sc
		if t.Kind == types.DepMap {
			inner.keys = append(slices.Clip(sc.keys), m.Keys[i])
		}
		if w.holds(inner, t.Elem, e) {
			return true
		}
	}
	return false
}

// mayHold reports a type whose values can hold a dependent value: a type application in t, or a record or variant that reaches one.
func (w *binWalk) mayHold(t *TypeRef) bool {
	return typeHolds(t, func(x *TypeRef) bool { return x.Kind == types.TypeApp || recordKinds[x.Kind] && w.reaches(x.Named) })
}

// reaches reports a record or variant n a value of which can hold a dependent value, in a field or a stored result at any depth. A search that finds none has met only types that reach none, each remembered so.
func (w *binWalk) reaches(n Type) bool {
	if known, ok := w.reach[n]; ok || n == nil {
		return known
	}
	seen := map[Type]bool{}
	if w.search(n, seen) {
		w.reach[n] = true
		return true
	}
	for t := range seen { //canon:unordered each type of the search is remembered alike
		w.reach[t] = false
	}
	return false
}

// search is reaches without its memory, seen the types it entered.
func (w *binWalk) search(n Type, seen map[Type]bool) bool {
	if known, ok := w.reach[n]; ok || seen[n] || n == nil {
		return known
	}
	seen[n] = true
	held := func(x *TypeRef) bool {
		return x.Kind == types.TypeApp || recordKinds[x.Kind] && w.search(x.Named, seen)
	}
	for _, class := range typeClasses(n) {
		fields, fns := classBody(class)
		if slices.ContainsFunc(fields, func(f *Field) bool { return typeHolds(&f.Type, held) }) ||
			slices.ContainsFunc(fns, func(fn *ExportFn) bool { return isStoredFn(fn) && typeHolds(&fn.Result, held) }) {
			return true
		}
	}
	return false
}

// valueClass is the class of a record value r of type t: its record, or its case; nil for none.
func valueClass(t *TypeRef, r *value.Record) any {
	switch n := t.Named.(type) {
	case *Record:
		return n
	case *Variant:
		if r.T == nil {
			return nil
		}
		if ct, ok := r.T.Base().(*types.CaseType); ok && ct.Index >= 0 && ct.Index < len(n.Cases) {
			return n.Cases[ct.Index]
		}
	}
	return nil
}
