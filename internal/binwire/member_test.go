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

// depMapPkg holds a dependent map whose key, a ref, decides each value's arm through a record parameter.
const depMapPkg = "resource.adventurequest"

// memberWalk visits every record a value holds, with its IR fields, to judge the members of its dependent fields.
type memberWalk struct {
	t       *testing.T
	p       *ir.Package
	checked map[string]int
}

// BINARY.md §4.11 (BIN-12): every dependent field of examples/ (heistia, features.dependent, features.shared) whose discriminant its record's own fields give is tagged with the member the build reads: through a ref, the build-time key-to-branch table's (ir.RefBranch, from the build's values); else the discriminant read down ir.DiscFields. Every example value encodes, the encoder's fits assertion run on each arm; with a nil Entry, a discriminant crossing a ref is ErrInternal, never a guess, adventurequest's dependent map keyed by a ref included.
func TestDependentMember(t *testing.T) {
	w := &memberWalk{t: t, checked: map[string]int{}}
	refCrossed := 0
	for _, ev := range exampleValues(t) {
		w.p = ev.p
		w.value(&ev.v.Type, ev.v.V)
		if _, err := binwire.Encode(inputOf(t, ev.p, ev.v)); err != nil {
			t.Errorf("%s.%s: %v", ev.p.Name, ev.v.Name, err)
		}
		if w.checked["ref:"+ev.p.Name] > 0 || ev.p.Name == depMapPkg {
			blind := *ev.p
			blind.Entry = nil
			in := inputOf(t, &blind, ev.v)
			if _, err := binwire.Encode(in); !errors.Is(err, binwire.ErrInternal) {
				t.Errorf("%s.%s with a nil Entry: %v, want ErrInternal", ev.p.Name, ev.v.Name, err)
			}
			refCrossed++
		}
	}
	for _, pkg := range []string{"resource.heistia", "features.dependent", "features.shared"} {
		if w.checked["ref:"+pkg]+w.checked["field:"+pkg] == 0 {
			t.Errorf("no dependent value of %s judged", pkg)
		}
	}
	if refCrossed == 0 {
		t.Error("no value crosses a ref to its discriminant")
	}
	t.Logf("members judged: %v", w.checked)
}

func (w *memberWalk) value(t *ir.TypeRef, v value.Value) {
	switch x := v.(type) {
	case *value.Record:
		w.record(t, x)
	case *value.List:
		for _, e := range x.Elems {
			w.value(elemOf(t), e)
		}
	case *value.Table:
		for _, e := range x.Entries {
			w.value(elemOf(t), e)
		}
	case *value.Map:
		for _, e := range x.Vals {
			w.value(elemOf(t), e)
		}
	}
}

// elemOf is the element type of a collection type t, an optional's removed.
func elemOf(t *ir.TypeRef) *ir.TypeRef {
	if t.Kind == types.Optional {
		t = t.Elem
	}
	if t.Elem != nil {
		return t.Elem
	}
	return t
}

// record judges the dependent fields of r, then walks its fields.
func (w *memberWalk) record(t *ir.TypeRef, r *value.Record) {
	fields := classFields(t, r)
	if len(fields) != len(r.Fields) {
		return
	}
	for i, f := range fields {
		v := r.Fields[i]
		if _, none := v.(*value.None); none || v == nil || f.Input != nil {
			continue
		}
		if f.Type.Kind == types.TypeApp {
			w.member(fields, f, r, v)
			continue
		}
		w.value(&f.Type, v)
	}
}

// classFields are the IR fields of r, a record of t or a case of t's variant.
func classFields(t *ir.TypeRef, r *value.Record) []*ir.Field {
	if t.Kind == types.Optional {
		t = t.Elem
	}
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

// member compares the member Encode writes for f's value v with the build's own reading of its discriminant.
func (w *memberWalk) member(fields []*ir.Field, f *ir.Field, r *value.Record, v value.Value) {
	d := f.Type.Named.(*ir.Dependent)
	m, err := binwire.MemberOf(w.p, r, &f.Type, v)
	switch {
	case f.Branches != nil:
		br, ok := ir.RefBranch(fields, f, r)
		if err != nil || !ok || d.ByMember[m] != br {
			w.t.Errorf("%s.%s: member %d (%v), the build's table says branch %d (%v)", w.p.Name, f.Name, m, err, br, ok)
		}
		w.checked["ref:"+w.p.Name]++
	case ir.DiscFields(fields, f.Type) != nil:
		want, ok := discMember(fields, ir.DiscFields(fields, f.Type), r)
		if err != nil || !ok || m != want {
			w.t.Errorf("%s.%s: member %d (%v), the discriminant reads %d", w.p.Name, f.Name, m, err, want)
		}
		w.checked["field:"+w.p.Name]++
	}
}

// discMember is the member the discriminant read down path from r selects.
func discMember(fields []*ir.Field, path []*ir.Field, r *value.Record) (int, bool) {
	var v value.Value = r
	for _, pf := range path {
		rec, ok := v.(*value.Record)
		i := slices.Index(fields, pf)
		if !ok || i < 0 || i >= len(rec.Fields) {
			return 0, false
		}
		v = rec.Fields[i]
		if next, ok := pf.Type.Named.(*ir.Record); ok {
			fields = next.Fields
		}
	}
	return value.ArmIndex(v)
}
