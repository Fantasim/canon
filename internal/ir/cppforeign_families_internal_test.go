package ir

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TestNestedArrays is DECISIONS 566 (D-DEFINEFAMILIES), CODEGEN.md §5.1, §7.9: NestedArrays, the type condition gen/cpp's hoisting and the E8005 rule share, holds for two container levels whose map keys and leaf an array holds, and for nothing else: a flat list or map, a keyed list, a keyless map, an optional container below the second level, a record leaf, and a leaf or key of an enum the emit opens write k<NAME>Elems alone or no array (gen/cpp's agreement test proves the same rows against its output).
func TestNestedArrays(t *testing.T) {
	scalar := TypeRef{Kind: types.Int}
	closed, opened := &Enum{Pkg: "p", Name: "Tone"}, &Enum{Pkg: "p", Name: "Shade"}
	tone, shade := TypeRef{Kind: types.Enum, Named: closed}, TypeRef{Kind: types.Enum, Named: opened}
	record := TypeRef{Kind: types.Record, Named: &Record{Pkg: "p", Name: "P"}}
	over := func(k types.Kind, elem TypeRef) TypeRef { return TypeRef{Kind: k, Key: &scalar, Elem: &elem} }
	keyed := func(key, elem TypeRef) TypeRef { return TypeRef{Kind: types.Map, Key: &key, Elem: &elem} }
	list := over(types.List, scalar)
	optional := TypeRef{Kind: types.Optional, Elem: &list}
	cases := []struct {
		name string
		t    TypeRef
		want bool
	}{
		{"scalar", scalar, false},
		{"flat list", list, false},
		{"flat map", over(types.Map, scalar), false},
		{"list of lists", over(types.List, list), true},
		{"list of maps", over(types.List, over(types.Map, scalar)), true},
		{"map of lists", over(types.Map, list), true},
		{"three levels", over(types.List, over(types.List, list)), true},
		{"list of keyed lists", over(types.List, TypeRef{Kind: types.List, Elem: &scalar, KeyedBy: &KeyField{}}), false},
		{"map of keyless maps", over(types.Map, TypeRef{Kind: types.Map, Elem: &scalar}), false},
		{"list of dependent maps", over(types.List, over(types.DepMap, scalar)), true},
		{"list of optional lists", over(types.List, optional), false},
		{"optional list below the second level", over(types.List, over(types.List, optional)), false},
		{"list of lists of optionals", over(types.List, over(types.List, TypeRef{Kind: types.Optional, Elem: &scalar})), true},
		{"record leaf", over(types.List, over(types.List, record)), false},
		{"closed enum leaf", over(types.List, over(types.List, tone)), true},
		{"opened enum leaf", over(types.List, over(types.List, shade)), false},
		{"map keyed by a closed enum", over(types.List, keyed(tone, scalar)), true},
		{"map keyed by an opened enum", over(types.List, keyed(shade, scalar)), false},
		{"top map keyed by an opened enum", keyed(shade, list), false},
	}
	pl := &CppNamePlan{p: &Package{Name: "p"}, e: &Emit{Target: TargetCpp, Mode: ModeTypes, Open: []string{"Shade"}}}
	for _, c := range cases {
		if got := pl.NestedArrays(c.t); got != c.want {
			t.Errorf("%s: NestedArrays = %v, want %v", c.name, got, c.want)
		}
	}
}
