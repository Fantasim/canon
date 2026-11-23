package ir

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// TestReadsOpenEnum is DECISIONS 365: a translated fn takes or reads an opened enum wherever its parameter or read type holds one, through an optional, a list, a map key, a record or a variant's case; a type holding none, or a closed enum, does not. A structured parameter (a record, an optional record, a variant) is judged on what the body reads of it, never on its whole type (DECISIONS 524 (D-STRUCTPARAM)): taking one holding the enum reads nothing of it.
func TestReadsOpenEnum(t *testing.T) {
	dst := &Enum{Pkg: "a", Name: "Dst"}
	tone := &Enum{Pkg: "a", Name: "Tone"}
	enumOf := func(e *Enum) *TypeRef { return &TypeRef{Kind: types.Enum, Named: e} }
	holder := &Record{Pkg: "a", Name: "Holder", Fields: []*Field{{Name: "dst", Type: *enumOf(dst)}}}
	hop := &Case{Name: "hop", Fields: []*Field{{Name: "dst", Type: *enumOf(dst)}}}
	step := &Variant{Pkg: "a", Name: "Step", Cases: []*Case{hop}}
	e := &Emit{Target: TargetTS, Mode: ModeTypes, Open: []string{"Dst"}}
	p := &Package{Name: "a", Types: []Type{dst, tone, holder, step}, Emits: []*Emit{e}}
	holderRef := TypeRef{Kind: types.Record, Named: holder}
	cases := []struct {
		name            string
		t               TypeRef
		want, wantParam bool
	}{
		{"the enum", *enumOf(dst), true, true},
		{"an optional of it", TypeRef{Kind: types.Optional, Elem: enumOf(dst)}, true, true},
		{"a list of it", TypeRef{Kind: types.List, Elem: enumOf(dst)}, true, true},
		{"a map keyed by it", TypeRef{Kind: types.Map, Key: enumOf(dst), Elem: &TypeRef{Kind: types.Int}}, true, true},
		{"a record holding it", holderRef, true, false},
		{"an optional record holding it", TypeRef{Kind: types.Optional, Elem: &holderRef}, true, false},
		{"a variant whose case holds it", TypeRef{Kind: types.Variant, Named: step}, true, false},
		{"a case holding it", TypeRef{Kind: types.Case, Named: step, Case: hop}, true, true},
		{"a closed enum", *enumOf(tone), false, false},
		{"an Int", TypeRef{Kind: types.Int}, false, false},
	}
	for _, c := range cases {
		byParam := &ExportFn{Kind: FnTranslated, Params: []*Param{{Name: "x", Type: c.t}}}
		byRead := &ExportFn{Kind: FnTranslated, Reads: []*Read{{Name: "x", Type: c.t}}}
		if got := readsOpenEnum(p, e, byParam); got != c.wantParam {
			t.Errorf("a parameter of %s: %v, want %v", c.name, got, c.wantParam)
		}
		if got := readsOpenEnum(p, e, byRead); got != c.want {
			t.Errorf("a read of %s: %v, want %v", c.name, got, c.want)
		}
	}
}
