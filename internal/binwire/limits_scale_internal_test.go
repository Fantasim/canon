package binwire

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// scaleShape builds a package and its value holding a chain of the given depth whose every level holds the level below twice.
type scaleShape struct {
	name  string
	build func(depth int) (*ir.Package, *ir.Value)
}

// scaleDepths: Encode walks the small chain whole; Limits meets the large one, 2^20 values expanded, in far fewer steps.
const (
	scaleSmall    = 10
	scaleLarge    = 20
	scaleMaxSteps = 50_000
)

// listChain is `w_i = [w_{i-1}, w_{i-1}]` over `w_0 = [1]`, and its type.
func listChain(depth int) (ir.TypeRef, value.Value) {
	var w value.Value = list(num(1))
	typ := listOf(irInt)
	for range depth {
		w, typ = list(w, w), listOf(typ)
	}
	return typ, w
}

// listShape is the chain held by a record's field.
func listShape(depth int) (*ir.Package, *ir.Value) {
	typ, w := listChain(depth)
	box := newClass("fix", "Box", field{"items", typ, false})
	return &ir.Package{Name: "fix"}, &ir.Value{Name: "v", Schema: "fix.Box@00000000", Type: box.ref(), V: box.value(w)}
}

// fnsShape is the chain as the result of a package function the value carries.
func fnsShape(depth int) (*ir.Package, *ir.Value) {
	typ, w := listChain(depth)
	p := &ir.Package{Name: "fix", FnsValue: "v", Fns: []*ir.ExportFn{{Name: "f", Kind: ir.FnPrecomputed, Result: typ, Value: w}}}
	return p, &ir.Value{Name: "v", Schema: "fix.v@00000000", Type: irInt, V: num(1)}
}

// appliedShape is `record R(p: K) { a: R(p)?, b: R(p)? }` held as `r: R(k)` beside `k: K`: each level reads its argument anew.
func appliedShape(depth int) (*ir.Package, *ir.Value) {
	kind := &ir.Enum{Pkg: "fix", Name: "K", Members: []*ir.EnumMember{{Name: "a"}}}
	kindT := &types.EnumType{Pkg: "fix", Name: "K", Members: []*types.Member{{Name: "a"}}}
	r := newClass("fix", "R")
	applied := r.ref()
	applied.Args = []*ir.Source{{From: types.ArgParam}}
	r.t.Fields = []*types.Field{{Name: "a", WirePath: []string{"a"}}, {Name: "b", Index: 1, WirePath: []string{"b"}}}
	r.ir.Fields = []*ir.Field{
		{Name: "a", WirePath: []string{"a"}, Type: optOf(applied), Optional: false},
		{Name: "b", WirePath: []string{"b"}, Type: optOf(applied), Optional: false},
	}
	var w value.Value = r.value(none(), none())
	for range depth {
		w = r.value(w, w)
	}
	top := r.ref()
	top.Args = []*ir.Source{{From: types.ArgField, WirePath: []string{"k"}}}
	holder := newClass("fix", "H", field{"k", ir.TypeRef{Kind: types.Enum, Named: kind}, false}, field{"r", top, false})
	v := holder.value(&value.Member{Enum: kindT}, w)
	return &ir.Package{Name: "fix"}, &ir.Value{Name: "v", Schema: "fix.H@00000000", Type: holder.ref(), V: v}
}

// keyedShape is `record N { id: String, a: [N] keyed by id, b: [N] keyed by id }`, each keyed list holding the level below.
func keyedShape(depth int) (*ir.Package, *ir.Value) {
	n := newClass("fix", "N")
	keyed := listOf(n.ref())
	keyed.KeyedBy = &ir.KeyField{Name: "id", WirePath: []string{"id"}}
	n.t.Fields = []*types.Field{{Name: "id", WirePath: []string{"id"}}, {Name: "a", Index: 1, WirePath: []string{"a"}}, {Name: "b", Index: 2, WirePath: []string{"b"}}}
	n.ir.Fields = []*ir.Field{
		{Name: "id", WirePath: []string{"id"}, Type: ir.TypeRef{Kind: types.String}},
		{Name: "a", WirePath: []string{"a"}, Type: keyed}, {Name: "b", WirePath: []string{"b"}, Type: keyed},
	}
	var w value.Value = n.value(&value.Str{V: "x"}, list(), list())
	for range depth {
		w = n.value(&value.Str{V: "x"}, list(w), list(w))
	}
	return &ir.Package{Name: "fix"}, &ir.Value{Name: "v", Schema: "fix.N@00000000", Type: n.ref(), V: w}
}

// depMapShape is `record D { m: {K: P(key)} }` with `P(k) = match k { a => D, b => D }`, m holding the level below at a and b.
func depMapShape(depth int) (*ir.Package, *ir.Value) {
	kind := &ir.Enum{Pkg: "fix", Name: "K", Members: []*ir.EnumMember{{Name: "a"}, {Name: "b", Index: 1}}}
	kindT := &types.EnumType{Pkg: "fix", Name: "K", Members: []*types.Member{{Name: "a"}, {Name: "b", Index: 1}}}
	kt := ir.TypeRef{Kind: types.Enum, Named: kind}
	d := newClass("fix", "D")
	dep := &ir.Dependent{Pkg: "fix", Name: "P", Disc: &kt, ByMember: []int{0, 0}, Branches: []*ir.Branch{{Name: "a", Type: d.ref()}}}
	app := ir.TypeRef{Kind: types.TypeApp, Named: dep, Args: []*ir.Source{{From: types.ArgKey}}}
	d.t.Fields = []*types.Field{{Name: "m", WirePath: []string{"m"}}}
	d.ir.Fields = []*ir.Field{{Name: "m", WirePath: []string{"m"}, Type: ir.TypeRef{Kind: types.DepMap, Key: &kt, Elem: &app}}}
	keys := []value.Value{&value.Member{Enum: kindT}, &value.Member{Enum: kindT, Index: 1}}
	var w value.Value = d.value(&value.Map{})
	for range depth {
		w = d.value(&value.Map{Keys: keys, Vals: []value.Value{w, w}})
	}
	return &ir.Package{Name: "fix"}, &ir.Value{Name: "v", Schema: "fix.D@00000000", Type: d.ref(), V: w}
}

var scaleShapes = []scaleShape{
	{"list", listShape}, {"fns carrier", fnsShape}, {"applied record", appliedShape},
	{"keyed list", keyedShape}, {"dependent map", depMapShape},
}

// BINARY.md §7 (BIN-25), DECISIONS 607: Limits agrees with Encode on each sharing shape, and meets a chain of 2^20 expanded values in at most scaleMaxSteps values: keyed by the arguments' elements, a node below an applied record is judged once.
func TestLimitsSharedScale(t *testing.T) {
	for _, s := range scaleShapes {
		t.Run(s.name, func(t *testing.T) {
			p, v := s.build(scaleSmall)
			fns, err := ir.PackageFns(storedFns(p.Fns))
			if err != nil {
				t.Fatal(err)
			}
			_, encErr := Encode(&Input{Pkg: p, Value: v, Fns: fns})
			if lim := Limits(p, v); lim != nil || encErr != nil {
				t.Fatalf("depth %d: Limits %v, Encode %v, want none", scaleSmall, lim, encErr)
			}
			p, v = s.build(scaleLarge)
			if steps, err := limitsWalk(p, v); err != nil || steps > scaleMaxSteps {
				t.Errorf("depth %d: %d steps (%v), want at most %d", scaleLarge, steps, err, scaleMaxSteps)
			}
		})
	}
}
