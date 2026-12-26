package edit

import (
	"maps"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// depFrame is what a dependent type's arguments name (DEP-02): fields, parameters, map binders; a
// strict frame (kept non-nil) refuses a name introduced into a Never branch (V1) and collects the
// held symbols it keeps; a pinning one resolves those a Source qualified or with no text (pinned).
type depFrame struct {
	rec     *value.Record
	params  map[*types.Param]value.Value
	binders map[string]value.Value
	a       *applier
	kept    map[*value.Symbol]bool
	pin     bool
	reach   func() *layerReach // the active layers' lines where the value read in it stands (pin); nil inside it
	full    *fullRecord        // rec with no field left out, once a default asked for it (field); nil for a frame keeping none
}

// fullRecord is record of as filled gives it.
type fullRecord struct{ of, rec *value.Record }

// branch is the type app selects in fr, and the frame binding its function's parameters (DEP-02):
// the arm its scrutinee selects, or its body; Never for an argument reading none. False when an
// argument or the scrutinee is unknown.
func (fr depFrame) branch(app *types.TypeAppType) (types.Type, depFrame, bool) {
	fn := app.Fn
	if len(fn.Params) != len(app.Args) {
		return nil, depFrame{}, false
	}
	inner := depFrame{params: make(map[*types.Param]value.Value, len(fn.Params)), a: fr.a, kept: fr.kept, pin: fr.pin}
	for i, p := range fn.Params {
		v, ok := fr.arg(app.Args[i])
		if !ok {
			return nil, depFrame{}, false
		}
		inner.params[p] = v
	}
	if slices.ContainsFunc(fn.Params, func(p *types.Param) bool { return isNoneValue(inner.params[p]) }) {
		return types.NeverType, inner, true // TYPES.md 11.6, DECISIONS 307: an optional argument reading none
	}
	s := fn.Scrutinee
	if s == nil {
		return fn.Body, inner, fn.Body != nil
	}
	v, ok := depFrame{a: fr.a}.follow(inner.params[s.Param], s.Path)
	if !ok {
		return nil, depFrame{}, false
	}
	i, ok := memberIndexOf(v)
	if !ok || fn.Arm(i) == nil {
		return nil, depFrame{}, false
	}
	return fn.Arm(i).Result, inner, true
}

// arg is an argument's value in fr: a path from an earlier field, a parameter or a binder.
func (fr depFrame) arg(a *types.Arg) (value.Value, bool) {
	var v value.Value
	path := a.Path
	switch a.Source {
	case types.ArgField:
		if len(path) == 0 {
			return nil, false
		}
		v, path = fr.field(path[0]), path[1:]
	case types.ArgParam:
		v, fr = fr.params[a.Param], depFrame{a: fr.a} // a value from around fr's record, its own arguments not read here
	case types.ArgKey:
		v = fr.binders[a.Binder]
	}
	if v == nil {
		return nil, false
	}
	return fr.follow(v, path)
}

// field is f's value in fr's record: the value given, else with an applier its default (TYP-15), as the decoder reads a field
// left out, one reading a record that leaves out a field computed over it whole; nil when there is none.
func (fr depFrame) field(f *types.Field) value.Value {
	if fr.rec == nil || f.Index >= len(fr.rec.Fields) {
		return nil
	}
	if v := fr.rec.Fields[f.Index]; v != nil || fr.a == nil {
		return v
	}
	if v, ok := fr.a.defaultIn(fr.rec, f.Index, fr.params); ok {
		return v
	}
	return fr.whole().Fields[f.Index]
}

// whole is fr's record filled, once for the frame: that record itself while it is being filled (filled).
func (fr depFrame) whole() *value.Record {
	if fr.full != nil && fr.full.of == fr.rec {
		return fr.full.rec
	}
	rec := fr.a.filled(fr)
	if fr.full != nil {
		*fr.full = fullRecord{of: fr.rec, rec: rec}
	}
	return rec
}

// follow is the value at a field path from v, read in fr, through records and, with an applier, refs, a field left out read as
// its default.
func (fr depFrame) follow(v value.Value, path []*types.Field) (value.Value, bool) {
	for _, f := range path {
		rec, ok := fr.record(v)
		if !ok || f.Index >= len(rec.Fields) {
			return nil, false
		}
		fr = fr.inside(rec, rec != v)
		v = fr.field(f)
	}
	return v, v != nil
}

// inside is the frame of the fields of rec, a record read in fr or an entry a ref led to, whose arguments are not read there.
func (fr depFrame) inside(rec *value.Record, entry bool) depFrame {
	if entry {
		return depFrame{rec: rec, a: fr.a}
	}
	return fr.enter(rec, nil)
}

// record is v as a record: itself, or with an applier the entry the ref v names.
func (fr depFrame) record(v value.Value) (*value.Record, bool) {
	switch x := v.(type) {
	case *value.Record:
		return x, x != nil
	case *value.Ref:
		if fr.a == nil {
			return nil, false
		}
		rec, ok := fr.a.host.Deref(fr.a.ctx, x)
		return rec, ok && rec != nil
	}
	return nil, false
}

// enter is the frame of r's fields, t r's declared type or nil: an applied record's parameters
// bound to its arguments read in fr.
func (fr depFrame) enter(r *value.Record, t types.Type) depFrame {
	in := depFrame{rec: r, a: fr.a, kept: fr.kept, pin: fr.pin, full: &fullRecord{}}
	ar := appliedAs(r, t)
	if ar == nil {
		return in
	}
	in.params = make(map[*types.Param]value.Value, len(ar.Args))
	for i, p := range ar.Rec.Params {
		if v, found := fr.arg(ar.Args[i]); found {
			in.params[p] = v
		}
	}
	return in
}

// appliedAs is the application of a parameterized record r's declared type t, or its own, is; nil for none.
func appliedAs(r *value.Record, t types.Type) *types.AppliedRecord {
	ar, ok := baseOf(t).(*types.AppliedRecord)
	if !ok {
		ar, ok = r.T.Base().(*types.AppliedRecord)
	}
	if !ok || len(ar.Args) != len(ar.Rec.Params) {
		return nil
	}
	return ar
}

// bind is fr with a dependent map's binder bound to one of its keys (TYPES.md §11.5).
func (fr depFrame) bind(binder string, key value.Value) depFrame {
	b := maps.Clone(fr.binders)
	if b == nil {
		b = map[string]value.Value{}
	}
	b[binder] = key
	fr.binders = b
	return fr
}

// into is fr inside c, of declared type t or nil, reading its item at seg: a record's fields, a
// dependent map's value, its binder bound to the key seg names.
func (fr depFrame) into(c value.Value, t types.Type, seg Seg) depFrame {
	switch x := c.(type) {
	case *value.Record:
		return fr.enter(x, t)
	case *value.Map:
		dm, ok := declaredBase(t, x.T).(*types.DepMapType)
		if !ok {
			return fr
		}
		if i := keyIndex(x, &types.RefType{Target: dm.Coll}, seg); i >= 0 {
			return fr.bind(dm.Binder, x.Keys[i])
		}
	}
	return fr
}

// keyIndex is the index of the key of m, of type kt, that seg names; -1 for none.
func keyIndex(m *value.Map, kt types.Type, seg Seg) int {
	if seg.Kind == SegPos {
		if seg.Pos < len(m.Keys) {
			return seg.Pos
		}
		return -1
	}
	match, err := segKey(seg, kt)
	if err != nil {
		return -1
	}
	return slices.IndexFunc(m.Keys, match)
}

// outer is fr as what a decoded value's type arguments name around it (WIRE.md 5.9).
func (fr depFrame) outer() wire.Outer {
	return wire.Outer{Record: fr.rec, Params: fr.params, Binders: fr.binders}
}
