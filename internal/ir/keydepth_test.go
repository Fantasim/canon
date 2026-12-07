package ir_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// valueArgs is the arguments of the type a value's nested dependent maps hold: the value type of each map in turn.
func valueArgs(t *testing.T, v *ir.Value) []*ir.Source {
	t.Helper()
	r := &v.Type
	for r.Kind == types.DepMap {
		r = r.Elem
	}
	if r.Kind != types.TypeApp && r.Kind != types.Record {
		t.Fatalf("%s holds a %v", v.Name, r.Kind)
	}
	return r.Args
}

// FINGERPRINT.md §4.4; TYPES.md §11.5 (IMPLEMENTATION-PLAN §4.5): Source.KeyDepth of a key argument is how many dependent maps lie between it and the map whose binder it reads, 0 the innermost holding it, at every nesting, beside the wire path read from the key (`U(e.x)`); a binder's name does not reach it (DECISIONS 446).
func TestSourceKeyDepth(t *testing.T) {
	vs := binderValues(t)
	cases := []struct {
		value string
		want  []int
		path  []string
	}{
		{"alone", []int{0}, nil},
		{"outer", []int{1}, nil},
		{"renamed", []int{1}, nil},
		{"inner", []int{0}, nil},
		{"shadow", []int{0}, nil},
		{"three", []int{2, 1, 0}, nil},
		{"outerPath", []int{1}, []string{"x"}},
		{"innerPath", []int{0}, []string{"x"}},
	}
	for _, c := range cases {
		var got []int
		for _, a := range valueArgs(t, vs[c.value]) {
			if a.From != types.ArgKey || !slices.Equal(a.WirePath, c.path) {
				t.Errorf("%s: an argument read from %v at %q, want a key at %q", c.value, a.From, a.WirePath, c.path)
			}
			got = append(got, a.KeyDepth)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: KeyDepth %v, want %v", c.value, got, c.want)
		}
	}
	field := vs["three"].Type.Elem.Elem.Elem.Named.(*ir.Record).Fields[0].Type.Args[0]
	if field.From != types.ArgParam || field.Param != 2 || field.KeyDepth != 0 {
		t.Errorf("R.v reads %+v, want param 2 at depth 0", field)
	}
}
