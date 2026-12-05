package verify

import (
	"testing"

	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/types"
)

// closedSource declares the lets whose types, and parts of them, chargeable judges.
const closedSource = `package a

enum K { one, two }

record It {
  k: K
}

record Thing {
  n: Int
}

let items: table It = { i1 { k: one }, i2 { k: two } }

let things: table Thing = { t1 { n: 1 } }

type P(e: It) = match e.k { one => Int(0..50), two => String }

type Plain(e: It) = Int

type N(e: It) = {f in items: P(f)}

type R(e: It, f: It) = match f.k { one => Int, two => P(e) }

type PR(e: It) = match e.k { one => Thing, two => Int }

type PRef(e: It) = match e.k { one => ref things, two => Int }

record L(e: It) {
  p: [P(e)]
}

type PL(e: It) = L(e)

record Holder {
  it: It
  p: [P(it)]
  q: {e in items: R(it, e)}
}

let probe: {e1 in items: {e0 in items: P(e0)}} = {}
let viaN: {e in items: N(e)} = {}
let plainly: {e in items: Plain(e)} = {}
let listed: {e in items: [P(e)]} = {}
let outer: {e in items: {f in items: R(e, f)}} = {}
let recorded: {e in items: PR(e)} = {}
let applied: {e in items: PL(e)} = {}
let reffed: {e in items: PRef(e)} = {}
let refs: {e in items: ref things} = {}
let holders: [Holder] = []
`

// closedEmpty is the second file the checked package needs.
const closedEmpty = "package a\n"

// The fields of L and Holder whose types closedCases read.
const (
	holderP = 1
	holderQ = 2
	lP      = 0
)

// declaredOf is the declared type of each let of closedSource.
func declaredOf(t *testing.T) func(name string) types.Type {
	t.Helper()
	prog, _ := checkedFiles(t, map[string]string{cacheKept: closedSource, cacheEdited: closedEmpty}, nil)
	ix := NewIndex(prog)
	return func(name string) types.Type {
		d, ok := ix.declared[eval.Root{Pkg: cachePkg, Name: name}]
		if !ok {
			t.Fatalf("no let %s", name)
		}
		return d
	}
}

// depValue is the value type of the dependent map t.
func depValue(t types.Type) types.Type {
	return t.Base().(*types.DepMapType).Value
}

// recursiveMap is {e in items: Rec(e)} with Rec(e) = {f in items: Rec(f)}, which the checker refuses (E3021).
func recursiveMap() types.Type {
	p := &types.Param{Name: "e"}
	fn := &types.TypeFunc{Name: "Rec", Params: []*types.Param{p}}
	apply := func(binder string) types.Type {
		return &types.TypeAppType{Fn: fn, Args: []*types.Arg{{Source: types.ArgKey, Binder: binder}}}
	}
	fn.Body = &types.DepMapType{Binder: "f", Value: apply("f")}
	return &types.DepMapType{Binder: "e", Value: apply("e")}
}

// DECISIONS 654, EVALUATION.md §5: a type is chargeable when closed and applying a type function.
func TestChargeableTypes(t *testing.T) {
	let := declaredOf(t)
	holder := let("holders").Base().(*types.ListType).Elem.Base().(*types.RecordType)
	applied := depValue(let("applied")).(*types.TypeAppType).Fn.Body.(*types.AppliedRecord)
	cases := []struct {
		name string
		t    types.Type
		want bool
	}{
		{"the probe's nested dependent maps", let("probe"), true},
		{"a function whose result is a dependent map", let("viaN"), true},
		{"a function with no scrutinee", let("plainly"), true},
		{"a list under the binder it applies", let("listed"), true},
		{"[P(e)] with e free", depValue(let("listed")), false},
		{"{f in items: R(e, f)} with e free", depValue(let("outer")), false},
		{"an application under no binder, of a record's parameter", applied.Rec.Fields[lP].Type, false},
		{"a field read under no binder", holder.Fields[holderP].Type, false},
		{"a field read under a binder", holder.Fields[holderQ].Type, false},
		{"a record", holder, false},
		{"a function whose result is a record", let("recorded"), false},
		{"a function whose result is an applied record", let("applied"), false},
		{"a function whose result is a ref", let("reffed"), false},
		{"a ref under a binder", let("refs"), false},
		{"a recursive function", recursiveMap(), false},
	}
	w := &walker{}
	for _, c := range cases {
		if got := w.chargeable(c.t); got != c.want {
			t.Errorf("%s (%s): chargeable %t, want %t", c.name, c.t, got, c.want)
		}
	}
}
