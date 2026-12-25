package edit

import (
	"slices"

	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// pinner is one pin: what its value's defaults read, by field, and the entries it found the layers leave
// alone (moved).
type pinner struct {
	a     *applier
	reads map[*types.Field]defaultReads
	still map[value.Value]bool
}

// defaultReads are the paths a default names in its record, a field, `self.f` or a parameter and the fields
// selected from it, and whether the default is one of them alone, no function reading further.
type defaultReads struct {
	paths [][]string
	alone bool
}

// scope is a record a value an edit writes holds: its frame, and what the active layers change in its
// parameters, the first args of the changes, and its fields.
type scope struct {
	*pinner
	fr      depFrame
	changed []change
	args    int
}

// change is a value the active layers change, as the names of the fields leading to it, empty for the value itself.
type change []string

// pin notes each field inside v, a value the edit writes where fr stands, that a literal writes even equal
// to its default: one whose default the active layers change (API.md E6; DECISIONS 793). What a parameter of
// v itself reads is not followed: no printer computes such a default, so it is written.
func (a *applier) pin(v value.Value, fr depFrame) {
	if fr.reach == nil {
		return
	}
	r := fr.reach()
	if r == nil || a.session == nil && len(r.lines) == 0 {
		return
	}
	fr.a = a
	p := &pinner{a: a, reads: map[*types.Field]defaultReads{}, still: map[value.Value]bool{}}
	(&scope{pinner: p, fr: fr}).pinIn(v, nil, r)
}

// pinIn is pin inside v, declared t or nil, read in sc where r stands; it returns what the layers change in v:
// what their lines give, and the defaults left out that read it.
func (sc *scope) pinIn(v value.Value, t types.Type, r *layerReach) []change {
	rec, isRec := v.(*value.Record)
	if isRec && !r.whole() {
		return sc.pinRecord(rec, t, r)
	}
	if !r.whole() {
		for i, e := range children(v) {
			in, et := sc.item(v, t, i)
			in.pinIn(e.v, et, r.at(v, Step{Seg: e.seg, Value: e.v}))
		}
	}
	if len(r.lines) == 0 {
		return nil
	}
	return []change{{}} // a default names no item: the collection changes with it
}

// pinRecord is pinIn for a record, its fields in declaration order: a default reads earlier ones.
func (sc *scope) pinRecord(x *value.Record, t types.Type, r *layerReach) []change {
	in := &scope{pinner: sc.pinner, fr: sc.fr.enter(x, t), changed: sc.argChanges(appliedAs(x, t))}
	in.args = len(in.changed)
	for i, f := range fieldsOf(x.T) {
		if i >= len(x.Fields) || f.Input != nil {
			continue
		}
		at := r.at(x, fieldStep(x, i))
		fed := !at.whole() && in.feeds(f)
		if fed && !toWrite(x, i) {
			in.changed = append(in.changed, change{f.Name})
			continue
		}
		if fed {
			sc.a.mustWrite(x.Fields[i])
		}
		for _, c := range in.pinIn(in.held(x.Fields[i], f, at), f.Type, at) {
			in.changed = append(in.changed, c.under(f.Name))
		}
	}
	return in.changed[in.args:]
}

// mustWrite pins v, a field's value a literal writes although it equals the field's default.
func (a *applier) mustWrite(v value.Value) {
	if a.pinned == nil {
		a.pinned = map[value.Value]bool{}
	}
	a.pinned[v] = true
}

// held is v, field f's value, or where the literal leaves f out its default, when the layers may change a
// part of it.
func (sc *scope) held(v value.Value, f *types.Field, at *layerReach) value.Value {
	if v != nil || len(at.lines) == 0 && recordType(f.Type) == nil {
		return v
	}
	return sc.fr.field(f)
}

// item is sc at item i of c, a collection declared t or nil, a dependent map's binder bound to its key
// (TYPES.md 11.5), and the item's declared type.
func (sc *scope) item(c value.Value, t types.Type, i int) (*scope, types.Type) {
	switch x := c.(type) {
	case *value.List:
		return sc, elemsAt(t, x)
	case *value.Map:
		out := *sc
		out.fr = sc.fr.at(x, t, x.Keys[i])
		_, vt := itemsAt(t, x)
		return &out, vt
	}
	return sc, nil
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
			out = append(out, change{p.Name})
		}
		for _, c := range sc.changed {
			if c.meets(path) {
				out = append(out, c[min(len(c), len(path)):].under(p.Name))
			}
		}
	}
	return out
}

// meets reports c the value the field names of path lead to, one inside it or one holding it.
func (c change) meets(path []string) bool {
	n := min(len(c), len(path))
	return slices.Equal(c[:n], path[:n])
}

// under is c read from the record or parameter list whose field or parameter name holds it.
func (c change) under(name string) change { return append(change{name}, c...) }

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

// feeds reports the active layers changing what field f's default reads in sc.
func (sc *scope) feeds(f *types.Field) bool {
	if f.Default == nil {
		return false
	}
	reads, known := sc.reads[f]
	if !known {
		reads = readsOf(f.Default)
		sc.reads[f] = reads
	}
	return slices.ContainsFunc(reads.paths, func(path []string) bool {
		return slices.ContainsFunc(sc.changed, func(c change) bool { return c.meets(path) }) || sc.elsewhere(path, reads.alone)
	})
}

// elsewhere reports path leading through a ref to an entry the session's layers leave otherwise than the
// base, or, not alone, to a value holding one: a let is amended before another reads it (EVALUATION.md 9.3).
// An edit layer's edit reads the layered entries already.
func (sc *scope) elsewhere(path []string, alone bool) bool {
	if sc.a.session == nil {
		return false
	}
	from := sc.named(path[0])
	base, crossed := sc.through(sc.a.snap, from, path[1:])
	if !crossed && alone {
		return false
	}
	now, err := sc.a.sessionNow()
	if err != nil {
		return true // no default computed under the layers: the field is written
	}
	if layered, _ := sc.through(now.snap, from, path[1:]); crossed && !sameText(base, layered) {
		return true
	}
	if alone || !sc.moved(now.snap, base) {
		return false
	}
	clear(sc.still)
	return true
}

// moved reports a ref in v, or in an entry one leads to, whose entry now, the session's state, holds otherwise.
func (sc *scope) moved(now *Snapshot, v value.Value) bool {
	ref, isRef := v.(*value.Ref)
	if !isRef {
		return slices.ContainsFunc(children(v), func(c child) bool { return sc.moved(now, c.v) })
	}
	e := sc.entry(sc.a.snap, ref)
	if e == nil || sc.still[e] {
		return false
	}
	sc.still[e] = true
	return !sameText(e, sc.entry(now, ref)) || sc.moved(now, e)
}

// named is the value of the map's binder, or of the field or parameter of sc's record, name; nil for none.
func (sc *scope) named(name string) value.Value {
	if key, isBinder := sc.fr.binders[name]; isBinder || sc.fr.rec == nil {
		return key
	}
	fields := fieldsOf(sc.fr.rec.T)
	if i := fieldIndex(fields, name); i >= 0 {
		return sc.fr.field(fields[i])
	}
	for _, p := range recordParams(sc.fr.rec.T) {
		if p.Name == name {
			return sc.fr.params[p]
		}
	}
	return nil
}

// through is what the field names of path lead to from v, each ref's entry read in s, as far as they name
// fields; crossed reports a ref followed.
func (sc *scope) through(s *Snapshot, v value.Value, path []string) (out value.Value, crossed bool) {
	for _, name := range path {
		if ref, isRef := v.(*value.Ref); isRef {
			v, crossed = sc.entry(s, ref), true
		}
		rec, isRec := v.(*value.Record)
		if !isRec {
			break
		}
		i := fieldIndex(fieldsOf(rec.T), name)
		if i < 0 || i >= len(rec.Fields) {
			break
		}
		v = rec.Fields[i]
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
	switch {
	case rt.Target.Kind != types.CollField:
		root, _ := s.a.Loaded(sc.a.ctx, eval.Root{Pkg: rt.Target.Pkg, Name: rt.Target.Name}) // selected or only imported
		coll, _ = sc.through(s, root, rt.Target.FieldPath)
	case ref.Owner != nil:
		coll, _ = sc.through(s, ref.Owner, rt.Target.FieldPath)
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
