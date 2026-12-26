package eval

import (
	"slices"

	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// locate follows an amendment's path in cur without replacing anything, so its value is evaluated
// with the type arguments where the path lands; the keys it evaluates are kept for the replace,
// which reports a missing segment.
func (r *run) locate(cur value.Value, t types.Type, m *amending) {
	m.quiet = true
	defer func() { m.quiet, m.at = false, nil }()
	for i, seg := range m.a.Path {
		var ok bool
		cur, t, ok = r.locStep(cur, t, seg, m)
		last := i == len(m.a.Path)-1
		switch {
		case last && len(m.trail) > i: // a place, or a new key
			return
		case last || !ok || cur == nil || isNone(cur): // the path reaches no field: its value is in no field's scope nor instance
			m.dep, m.lost = &depCtx{at: m.a.Value}, true
			return
		}
		t = unwrapOptional(t)
	}
}

// strayed stops a lost amendment's value, silently, at an argument no instance gives: E1905 is to come (EVALUATION.md §9.3).
func (r *run) strayed() bool {
	if r.lost == nil {
		return false
	}
	if !r.failed {
		r.lost.stray = true
		r.stop()
	}
	return true
}

// argued reports cx holding what every argument of the applications in t, a load's type, is read from (TYPES.md §11.1).
func (cx *depCtx) argued(t types.Type) bool {
	switch x := t.Base().(type) {
	case *types.AppliedRecord:
		return cx.roots(x.Args)
	case *types.TypeAppType:
		return cx.roots(x.Args)
	case *types.DepUnionType: // its static view, which names no argument
		return false
	case *types.OptionalType:
		return cx.argued(x.Elem)
	case *types.LitUnionType:
		return cx.argued(x.Of)
	case *types.ListType:
		return cx.argued(x.Elem)
	case *types.MapType:
		return cx.argued(x.Key) && cx.argued(x.Value)
	case *types.DepMapType: // its binder is bound to each key it decodes
		return cx.withBinder(x.Binder, &value.None{T: t}, cx.at).argued(x.Value)
	}
	return true
}

// roots reports cx holding the parameter, binder or field each of args starts from.
func (cx *depCtx) roots(args []*types.Arg) bool {
	return !slices.ContainsFunc(args, func(a *types.Arg) bool {
		switch a.Source {
		case types.ArgParam:
			return cx.params[a.Param] == nil
		case types.ArgKey:
			return cx.binders[a.Binder] == nil
		case types.ArgField:
			return len(a.Path) == 0 || cx.rec == nil || a.Path[0].Index >= len(cx.rec.Fields) || cx.rec.Fields[a.Path[0].Index] == nil
		}
		return true
	})
}

// locStep is the value one segment names in cur and its type, m.dep then where it lands.
func (r *run) locStep(cur value.Value, t types.Type, seg *syntax.AmendSegment, m *amending) (value.Value, types.Type, bool) {
	switch x := cur.(type) {
	case *value.Record:
		return r.locField(x, seg, m)
	case *value.Map:
		return r.locMapKey(x, t, seg, m)
	}
	if !keyedColl(cur) && !isPlainList(cur) {
		return nil, nil, false
	}
	j, key, ok := r.slotOf(cur, seg, m)
	if ok {
		m.step(elementPath(m.located(), cur, j, key))
		m.dep = m.dep.below()
	}
	if !ok || j < 0 {
		return nil, nil, false
	}
	return std.Elems(cur)[j], elementType(t), true
}

// locField is the field a segment names in rec.
func (r *run) locField(rec *value.Record, seg *syntax.AmendSegment, m *amending) (value.Value, types.Type, bool) {
	j := -1
	if seg.Name != nil {
		j = fieldIndex(rec.T, seg.Name.Name)
	}
	if j < 0 {
		return nil, nil, false
	}
	f := fieldsOf(rec.T)[j]
	m.step(m.located().field(f.Name))
	m.at = append(m.at, rec)
	m.dep = &depCtx{rec: rec, params: r.ev.boundParams(rec), field: f.Type, scope: newFieldScope(f, m.a.Value), at: m.a.Value}
	return rec.Fields[j], f.Type, true
}

// locMapKey is the value a segment names in map mp, a dependent map's binder bound to its key (EVALUATION.md §9.2, DECISIONS 409).
func (r *run) locMapKey(mp *value.Map, t types.Type, seg *syntax.AmendSegment, m *amending) (value.Value, types.Type, bool) {
	j, key, ok := r.mapSlot(mp, seg, m)
	if ok {
		m.step(m.located().mapKey(key, mapKeyType(t)))
		m.dep = m.dep.below()
		switch d, isDep := t.Base().(*types.DepMapType); {
		case isDep && types.KeptDepMap(d):
			m.dep = m.dep.inDepMap(t, d.Binder, key, m.a.Value)
		case isDep:
			m.dep = m.dep.withBinder(d.Binder, key, m.a.Value)
		}
	}
	if !ok || j < 0 {
		return nil, nil, false
	}
	return mp.Vals[j], mapValueType(t), true
}

// mapValueType is the value type of a map or dependent map type.
func mapValueType(t types.Type) types.Type {
	if d, ok := t.Base().(*types.DepMapType); ok {
		return d.Value
	}
	return elementType(t)
}
