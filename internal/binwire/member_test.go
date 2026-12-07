package binwire_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	membersDir = "testdata/members"
	membersPkg = "mem"
	depMapPkg  = "resource.adventurequest"
	outerKey   = "outer key"
)

// typed is a value with its IR type, which tells the fields a wire path steps through.
type typed struct {
	v value.Value
	t *ir.TypeRef
}

// oscope is what a type argument reads, as the test reads it: through IR fields and Package.Entry, not the encoder's
// own walk over the values' types.
type oscope struct {
	holder *value.Record
	fields []*ir.Field
	params []typed
	keys   []typed
}

// memberWalk judges each dependent value a value holds, counting the judged ones by the kind of source deciding it.
type memberWalk struct {
	t       *testing.T
	p       *ir.Package
	checked map[string]int
}

// BINARY.md §4.11 (BIN-12), TYPES.md §11.5, DECISIONS 682: every dependent value of examples/ and of testdata/members is tagged with the member internal/verify's `selected` reads, here read independently down IR fields and Package.Entry: across a ref, from an earlier field, a record parameter (ArgParam) and a dependent map's key (ArgKey), adventurequest's map included, and an outer dependent map's key, the one ir.Source.KeyDepth counts out from the innermost; with a nil Entry a ref crossing, an outer key's included, is ErrInternal.
func TestDependentMember(t *testing.T) {
	w := &memberWalk{t: t, checked: map[string]int{}}
	values := exampleValues(t)
	for _, p := range analyze(t, membersDir, nil) {
		for _, v := range p.Values {
			values = append(values, exampleValue{p, v})
		}
	}
	for _, ev := range values {
		w.p = ev.p
		w.walk(&ev.v.Type, ev.v.V, oscope{})
		_, err := binwire.Encode(inputOf(t, ev.p, ev.v))
		if err != nil {
			t.Errorf("%s.%s: %v", ev.p.Name, ev.v.Name, err)
		}
		if ev.p.Name == depMapPkg || ev.p.Name == membersPkg && (ev.v.Name == "rewards" || ev.v.Name == "kouter") {
			blind := *ev.p
			blind.Entry = nil
			if _, err := binwire.Encode(inputOf(t, &blind, ev.v)); !errors.Is(err, binwire.ErrInternal) {
				t.Errorf("%s.%s with a nil Entry: %v, want ErrInternal", ev.p.Name, ev.v.Name, err)
			}
		}
	}
	for _, kind := range []string{"ref", "field", "param", "key", outerKey, depMapPkg} {
		if w.checked[kind] == 0 {
			t.Errorf("no dependent value judged for %s", kind)
		}
	}
	t.Logf("members judged: %v", w.checked)
}

func (w *memberWalk) walk(t *ir.TypeRef, v value.Value, sc oscope) {
	if _, none := v.(*value.None); none || v == nil || t == nil {
		return
	}
	switch t.Kind {
	case types.Optional, types.List, types.Table:
		w.elems(t.Elem, v, sc)
	case types.LitUnion:
		if s, ok := v.(*value.Str); !ok || !slices.Contains(t.Literals, s.V) {
			w.walk(t.Elem, v, sc)
		}
	case types.Map, types.DepMap:
		w.mapValue(t, v, sc)
	case types.Record, types.Variant, types.Case:
		w.record(t, v, sc)
	case types.TypeApp:
		w.dependent(t, v, sc)
	default:
	}
}

// elems walks a list's elements, a table's records, or an optional's value, as values of t.
func (w *memberWalk) elems(t *ir.TypeRef, v value.Value, sc oscope) {
	switch x := v.(type) {
	case *value.List:
		for _, e := range x.Elems {
			w.walk(t, e, sc)
		}
	case *value.Table:
		for _, e := range x.Entries {
			w.walk(t, e, sc)
		}
	default:
		w.walk(t, v, sc)
	}
}

// mapValue walks a map's keys, then its values, a dependent map's key in scope for its value, innermost last.
func (w *memberWalk) mapValue(t *ir.TypeRef, v value.Value, sc oscope) {
	m, ok := v.(*value.Map)
	if !ok {
		return
	}
	for i, k := range m.Keys {
		w.walk(t.Key, k, sc)
		inner := sc
		if t.Kind == types.DepMap {
			inner.keys = append(slices.Clip(sc.keys), typed{k, t.Key})
		}
		w.walk(t.Elem, m.Vals[i], inner)
	}
}

// record walks r's fields with r in scope, a record applied to arguments binding them, read where it stands.
func (w *memberWalk) record(t *ir.TypeRef, v value.Value, sc oscope) {
	r, ok := v.(*value.Record)
	fields := classFields(t, r)
	if !ok || len(fields) != len(r.Fields) {
		return
	}
	params, _, err := w.args(t.Args, sc)
	if err != nil {
		return
	}
	inner := oscope{holder: r, fields: fields, params: params}
	for i, f := range fields {
		if f.Input == nil {
			w.walk(&f.Type, r.Fields[i], inner)
		}
	}
}

// classFields are the IR fields of r, a record of t or a case of t's variant.
func classFields(t *ir.TypeRef, r *value.Record) []*ir.Field {
	switch n := t.Named.(type) {
	case *ir.Record:
		return n.Fields
	case *ir.Variant:
		c, ok := r.T.Base().(*types.CaseType)
		if i := slices.IndexFunc(n.Cases, func(k *ir.Case) bool { return ok && k.Name == c.Name }); i >= 0 {
			return n.Cases[i].Fields
		}
	}
	return nil
}

// dependent compares the member Encode writes for v with the one its discriminant reads, then walks its arm.
func (w *memberWalk) dependent(t *ir.TypeRef, v value.Value, sc oscope) {
	d := t.Named.(*ir.Dependent)
	got, err := binwire.MemberIn(w.p, scopeOf(sc), t, v)
	args, kind, argErr := w.args(t.Args, sc)
	if argErr != nil {
		w.t.Errorf("%s: %v (encoder: %d, %v)", w.p.Name, argErr, got, err)
		return
	}
	disc, crossed, ok := w.follow(args[d.DiscParam], d.DiscPath)
	want, isMember := value.ArmIndex(disc.v)
	if !ok || !isMember || err != nil || got != want {
		w.t.Errorf("%s: member %d (%v), the discriminant reads %d", w.p.Name, got, err, want)
		return
	}
	if crossed {
		kind = "ref"
	}
	w.checked[kind]++
	if slices.ContainsFunc(t.Args, func(s *ir.Source) bool { return s.From == types.ArgKey && s.KeyDepth > 0 }) {
		w.checked[outerKey]++
	}
	if w.p.Name == depMapPkg {
		w.checked[depMapPkg]++
	}
	w.walk(&d.Branches[d.ByMember[want]].Type, v, oscope{params: args})
}

// scopeOf is sc as the encoder's hook takes it.
func scopeOf(sc oscope) binwire.MemberScope {
	params := make([]value.Value, len(sc.params))
	for i, p := range sc.params {
		params[i] = p.v
	}
	keys := make([]value.Value, len(sc.keys))
	for i, k := range sc.keys {
		keys[i] = k.v
	}
	return binwire.MemberScope{Holder: sc.holder, Params: params, Keys: keys}
}

// argKinds names the kind of each source.
var argKinds = map[types.ArgSource]string{types.ArgField: "field", types.ArgParam: "param", types.ArgKey: "key"}

// args are the values srcs read in sc, and the kind of the last; a key source reads the key KeyDepth maps out from the innermost (FINGERPRINT.md §4.4).
func (w *memberWalk) args(srcs []*ir.Source, sc oscope) ([]typed, string, error) {
	out := make([]typed, len(srcs))
	kind := ""
	for i, s := range srcs {
		var base typed
		segs := s.WirePath
		switch s.From {
		case types.ArgField:
			f := fieldAt(sc.fields, segs)
			if f == nil || sc.holder == nil {
				return nil, "", errors.New("no field for a field source")
			}
			base, segs = typed{sc.holder.Fields[slices.Index(sc.fields, f)], &f.Type}, segs[len(f.WirePath):]
		case types.ArgParam:
			base = sc.params[s.Param]
		case types.ArgKey:
			i := len(sc.keys) - 1 - s.KeyDepth
			if i < 0 || i >= len(sc.keys) {
				return nil, "", errors.New("a key depth past the dependent maps in scope")
			}
			base = sc.keys[i]
		}
		x, _, ok := w.follow(base, segs)
		if !ok {
			return nil, "", errors.New("a source path that cannot be followed")
		}
		out[i], kind = x, argKinds[s.From]
	}
	return out, kind, nil
}

// follow reads x down segs through IR fields, a ref resolved by Package.Entry; crossed reports a ref met.
func (w *memberWalk) follow(x typed, segs []string) (typed, bool, bool) {
	crossed := false
	for len(segs) > 0 {
		var fields []*ir.Field
		rec, isRec := x.v.(*value.Record)
		switch {
		case x.t.Kind == types.Ref && w.p.Entry != nil:
			r, _ := x.v.(*value.Ref)
			target, _ := x.t.Ref.Elem.(*ir.Record)
			rec, isRec, crossed = w.p.Entry(r), target != nil, true
			if target != nil {
				fields = target.Fields
			}
		case x.t.Kind == types.Record:
			if n, ok := x.t.Named.(*ir.Record); ok {
				fields = n.Fields
			}
		}
		f := fieldAt(fields, segs)
		if !isRec || rec == nil || f == nil {
			return typed{}, crossed, false
		}
		x, segs = typed{rec.Fields[slices.Index(fields, f)], &f.Type}, segs[len(f.WirePath):]
	}
	return x, crossed, true
}

// fieldAt is the field of fields whose wire path starts segs.
func fieldAt(fields []*ir.Field, segs []string) *ir.Field {
	for _, f := range fields {
		if n := len(f.WirePath); n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n]) {
			return f
		}
	}
	return nil
}
