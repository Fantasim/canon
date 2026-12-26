package edit

import (
	"slices"
	"sync"

	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// pinner is one pin: what its value's defaults read, by field, the entries it found the layers leave alone
// (moved), and how many fields it restated.
type pinner struct {
	a        *applier
	reads    map[*types.Field]defaultReads
	still    map[value.Value]bool
	restated int
}

// defaultReads are the paths a default names in its record, a field, `self.f` or a parameter and the fields
// selected from it, and whether the default is one of them alone, no function reading further.
type defaultReads struct {
	paths [][]string
	alone bool
}

// scope is a record a value an edit writes holds: its frame, what the active layers change in its
// parameters, the first args of the changes, and its fields, and whether it lies in a value a spread or a name gave.
type scope struct {
	*pinner
	fr      depFrame
	changed []change
	args    int
	copied  bool
	now     func() (depFrame, bool) // fr as the layers leave it, in the scope of the value pinned (layerReach)
}

// change is a value the active layers change, as the names of the fields leading to it, none for the value itself;
// here, by a line on the root the edit writes, which re-derives no default of a copy (DECISIONS 486).
type change struct {
	path []string
	here bool
}

// pin notes each field inside v, a value the edit writes where fr stands, declared t or nil, that a literal writes even equal
// to its default: one whose default the active layers change (API.md E6; DECISIONS 793).
func (a *applier) pin(v value.Value, t types.Type, fr depFrame) {
	if fr.reach == nil {
		return
	}
	r := fr.reach()
	if r == nil {
		return
	}
	fr.a = a
	p := &pinner{a: a, reads: map[*types.Field]defaultReads{}, still: map[value.Value]bool{}}
	sc := &scope{pinner: p, fr: fr}
	if r.now != nil {
		sc.now = sync.OnceValues(r.now)
	}
	sc.pinIn(v, t, r)
}

// pinIn is pin inside v, declared t or nil, read in sc where r stands; it returns what the layers change in v:
// what their lines give, and the defaults left out that read it.
func (sc *scope) pinIn(v value.Value, t types.Type, r *layerReach) []change {
	sc = sc.reading(v, r)
	rec, isRec := v.(*value.Record)
	if isRec && !r.whole() {
		return sc.pinRecord(rec, t, r)
	}
	changed, here := len(r.lines) > 0, len(r.lines) > 0
	if !r.whole() {
		for i, e := range children(v) {
			in, et := sc.item(v, t, i)
			for _, c := range in.pinIn(e.v, et, r.at(v, Step{Seg: e.seg, Value: e.v})) {
				changed, here = true, here || c.here
			}
		}
	}
	if !changed {
		return nil
	}
	return []change{{here: here}} // a default names no item: the collection changes with it
}

// reading is sc for v, where r stands, copied when it lies in a value a spread or a name gave, which no operation's own is.
func (sc *scope) reading(v value.Value, r *layerReach) *scope {
	copied := !sc.a.marks.given(v) && (sc.copied || len(r.lines) > 0 && r.copied(v))
	if copied == sc.copied {
		return sc
	}
	in := *sc
	in.copied = copied
	return &in
}

// pinRecord is pinIn for a record, its fields in declaration order: a default reads earlier ones.
func (sc *scope) pinRecord(x *value.Record, t types.Type, r *layerReach) []change {
	in := &scope{pinner: sc.pinner, fr: sc.fr.enter(x, t), changed: sc.argChanges(appliedAs(x, t)), copied: sc.copied}
	in.args = len(in.changed)
	for i, f := range fieldsOf(x.T) {
		if i < len(x.Fields) && f.Input == nil {
			in.pinField(x, i, r.at(x, fieldStep(x, i)))
		}
	}
	return in.changed[in.args:]
}

// pinField is pinIn for field i of x, sc's record, read where at stands, and notes what the layers change in it.
func (sc *scope) pinField(x *value.Record, i int, at *layerReach) {
	f := fieldsOf(x.T)[i]
	if !at.whole() {
		fed, here := sc.feeds(f)
		if here && sc.copied {
			sc.restate(x, i)
		}
		if fed && !sc.a.toWrite(x, i) {
			sc.changed = append(sc.changed, change{path: []string{f.Name}, here: here})
			return
		}
		if fed {
			sc.a.mustWrite(x.Fields[i])
		}
	}
	before := sc.restated
	for _, c := range sc.pinIn(sc.held(x.Fields[i], f), f.Type, at) {
		sc.changed = append(sc.changed, c.under(f.Name))
	}
	if sc.copied && sc.restated > before {
		sc.restate(x, i) // it holds a field to write
	}
}

// restate has field i of x, in a value a spread or a name gave, written as if its literal wrote it (DECISIONS 793).
func (p *pinner) restate(x *value.Record, i int) {
	p.restated++
	if p.a.restated == nil {
		p.a.restated = map[recField]bool{}
	}
	p.a.restated[recField{x, i}] = true
}

// mustWrite pins v, a field's value a literal writes although it equals the field's default.
func (a *applier) mustWrite(v value.Value) {
	if a.pinned == nil {
		a.pinned = map[value.Value]bool{}
	}
	a.pinned[v] = true
}

// held is v, field f's value, or where the literal leaves f out its default, when that may hold a record, whose own
// defaults the layers may change.
func (sc *scope) held(v value.Value, f *types.Field) value.Value {
	if v != nil || !holdsRecord(f.Type) {
		return v
	}
	return sc.fr.field(f)
}

// holdsRecord reports a type whose values may hold a record.
func holdsRecord(t types.Type) bool {
	switch b := present(t).Base().(type) {
	case *types.ListType:
		return holdsRecord(b.Elem)
	case *types.MapType:
		return holdsRecord(b.Value)
	case *types.DepMapType:
		return holdsRecord(b.Value)
	case *types.RecordType, *types.AppliedRecord, *types.VariantType, *types.CaseType, *types.TableType, *types.TypeAppType, *types.DepUnionType:
		return true
	}
	return false
}

// item is sc at item i of c, a collection declared t or nil, and the item's declared type (itemIn).
func (sc *scope) item(c value.Value, t types.Type, i int) (*scope, types.Type) {
	out := *sc
	fr, et := sc.fr.itemIn(c, t, i)
	out.fr = fr
	return &out, et
}

// argChanges are the changes, read in sc, of what ar's arguments give its parameters (TYPES.md 11.1), each
// below the parameter's name; none for a record of no parameters.
func (sc *scope) argChanges(ar *types.AppliedRecord) []change {
	if ar == nil {
		return nil
	}
	var out []change
	for i, p := range ar.Rec.Params {
		path := argPath(ar.Args[i])
		if sc.elsewhere(path, true) {
			out = append(out, change{path: []string{p.Name}})
		}
		for _, c := range sc.changed {
			if c.meets(path) {
				rest := change{path: c.path[min(len(c.path), len(path)):], here: c.here}
				out = append(out, rest.under(p.Name))
			}
		}
		if sc.now != nil && ar.Args[i].Source != types.ArgKey {
			for _, c := range sc.argNow(ar.Args[i]) {
				out = append(out, c.under(p.Name))
			}
		}
	}
	return out
}

// argNow are the changes of arg, read around the value pinned, as the layers leave it: of the whole when one is not known.
func (sc *scope) argNow(arg *types.Arg) []change {
	whole := []change{{}}
	fr, known := sc.now()
	if !known || fr.rec == nil || sc.fr.rec == nil {
		return whole // a frame of the reach alone (reachFrame)
	}
	theirs := *arg
	if arg.Source == types.ArgParam {
		i, params := slices.Index(recordParams(sc.fr.rec.T), arg.Param), recordParams(fr.rec.T)
		if i < 0 || i >= len(params) {
			return whole
		}
		theirs.Param = params[i] // each analysis has its own
	}
	was, held := sc.fr.arg(arg)
	is, given := fr.arg(&theirs)
	if !held || !given {
		return whole
	}
	return differing(was, is)
}

// differing are the changes that make is of was, values of one type read in two analyses.
func differing(was, is value.Value) []change {
	x, isRec := was.(*value.Record)
	y, both := is.(*value.Record)
	switch {
	case sameText(was, is):
		return nil
	case !isRec || !both || x.T.String() != y.T.String():
		return []change{{}}
	}
	var out []change
	for i, f := range fieldsOf(x.T) {
		for _, c := range differing(x.Fields[i], y.Fields[i]) {
			out = append(out, c.under(f.Name))
		}
	}
	return out
}

// meets reports c the value the field names of path lead to, one inside it or one holding it.
func (c change) meets(path []string) bool {
	n := min(len(c.path), len(path))
	return slices.Equal(c.path[:n], path[:n])
}

// under is c read from the record or parameter list whose field or parameter name holds it.
func (c change) under(name string) change {
	return change{path: append([]string{name}, c.path...), here: c.here}
}

// argPath is the field, parameter or binder argument a names, and the fields it selects.
func argPath(a *types.Arg) []string {
	var out []string
	switch a.Source {
	case types.ArgParam:
		out = append(out, a.Param.Name)
	case types.ArgKey:
		out = append(out, a.Binder)
	case types.ArgField: // the path alone
	}
	for _, f := range a.Path {
		out = append(out, f.Name)
	}
	return out
}

// feeds reports the active layers changing what field f's default reads in sc, and a line on the root doing so (here).
func (sc *scope) feeds(f *types.Field) (fed, here bool) {
	if f.Default == nil {
		return false, false
	}
	reads, known := sc.reads[f]
	if !known {
		reads = readsOf(f.Default)
		sc.reads[f] = reads
	}
	for _, path := range reads.paths {
		for _, c := range sc.changed {
			if c.meets(path) {
				fed, here = true, here || c.here
			}
		}
		fed = fed || sc.elsewhere(path, reads.alone)
	}
	return fed, here
}

// elsewhere reports path leading through a ref to an entry the session's layers leave otherwise than the
// base, or, not alone, to a value holding one: a let is amended before another reads it (EVALUATION.md 9.3).
// An edit layer's edit reads the layered entries already.
func (sc *scope) elsewhere(path []string, alone bool) bool {
	if sc.a.session == nil {
		return false
	}
	fr, from := sc.named(path[0])
	base, crossed := sc.through(sc.a.snap, fr, from, path[1:])
	if !crossed && alone {
		return false
	}
	now, err := sc.a.sessionNow()
	if err != nil {
		return true // no default computed under the layers: the field is written
	}
	if layered, _ := sc.through(now.snap, fr, from, path[1:]); crossed && !sameText(base, layered) {
		return true
	}
	if alone || !sc.moved(now.snap, base) {
		return false
	}
	clear(sc.still)
	return true
}

// moved reports a ref in v, a map's keys included, or in an entry one leads to, whose entry now, the session's state,
// holds otherwise.
func (sc *scope) moved(now *Snapshot, v value.Value) bool {
	ref, isRef := v.(*value.Ref)
	if !isRef {
		held := func(e value.Value) bool { return sc.moved(now, e) }
		m, isMap := v.(*value.Map)
		return isMap && slices.ContainsFunc(m.Keys, held) || slices.ContainsFunc(childValues(v), held)
	}
	e := sc.entry(sc.a.snap, ref)
	if e == nil || sc.still[e] {
		return false
	}
	sc.still[e] = true
	return !sameText(e, sc.entry(now, ref)) || sc.moved(now, e)
}

// named is the value of the map's binder, or of the field or parameter of sc's record, name, and the frame it is read in; nil
// for none.
func (sc *scope) named(name string) (depFrame, value.Value) {
	around := depFrame{a: sc.a}
	if key, isBinder := sc.fr.binders[name]; isBinder || sc.fr.rec == nil {
		return around, key
	}
	fields := fieldsOf(sc.fr.rec.T)
	if i := fieldIndex(fields, name); i >= 0 {
		return sc.fr, sc.fr.field(fields[i])
	}
	for _, p := range recordParams(sc.fr.rec.T) {
		if p.Name == name {
			return around, sc.fr.params[p]
		}
	}
	return around, nil
}

// through is what the field names of path lead to from v, read in fr, each ref's entry read in s, as far as they name
// fields, one left out read as its default; crossed reports a ref followed.
func (sc *scope) through(s *Snapshot, fr depFrame, v value.Value, path []string) (out value.Value, crossed bool) {
	for _, name := range path {
		if ref, isRef := v.(*value.Ref); isRef {
			v, crossed = sc.entry(s, ref), true
		}
		rec, isRec := v.(*value.Record)
		if !isRec {
			break
		}
		fields := fieldsOf(rec.T)
		i := fieldIndex(fields, name)
		if i < 0 {
			break
		}
		fr = fr.inside(rec, crossed)
		v = fr.field(fields[i])
	}
	return v, crossed
}

// entry is the entry ref names as s holds it, nil for none.
func (sc *scope) entry(s *Snapshot, ref *value.Ref) value.Value {
	rt, ok := baseOf(ref.T).(*types.RefType)
	if !ok || rt.Target == nil {
		return nil
	}
	var coll value.Value
	around := depFrame{a: sc.a}
	switch {
	case rt.Target.Kind != types.CollField:
		root, _ := s.a.Loaded(sc.a.ctx, eval.Root{Pkg: rt.Target.Pkg, Name: rt.Target.Name}) // selected or only imported
		coll, _ = sc.through(s, around, root, rt.Target.FieldPath)
	case ref.Owner != nil:
		coll, _ = sc.through(s, around, ref.Owner, rt.Target.FieldPath)
	}
	if rec := keyedRecord(coll, ref.Key); rec != nil {
		return rec
	}
	return nil
}

// readsOf are the reads of default d.
func readsOf(d syntax.Expr) defaultReads {
	var out defaultReads
	_, out.alone = namedPath(d)
	syntax.Inspect(d, func(n syntax.Node) bool {
		e, isExpr := n.(syntax.Expr)
		if !isExpr {
			return true
		}
		path, named := namedPath(e)
		if named {
			out.paths = append(out.paths, path)
		}
		return !named
	})
	return out
}

// namedPath is e as the names it selects, `self` left out; false for any other expression.
func namedPath(e syntax.Expr) ([]string, bool) {
	switch x := syntax.Unparen(e).(type) {
	case *syntax.IdentExpr:
		return []string{x.Name}, true
	case *syntax.SelectorExpr:
		if _, self := syntax.Unparen(x.X).(*syntax.SelfExpr); self {
			return []string{x.Name.Name}, true
		}
		path, ok := namedPath(x.X)
		return append(path, x.Name.Name), ok
	}
	return nil, false
}
