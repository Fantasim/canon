package ir_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// depArgsSource applies dependent types of one and of two parameters, whose arm reads the parameter the discriminant does not (TYPES.md §11.1, §11.2).
const depArgsSource = `package a

/// K.
enum K { one, two }

/// Ev.
record Ev {
  /// K.
  k: K
}

/// T.
type T(e: Ev) = match e.k { one => Int, two => String }

/// B: the parameter itself is the discriminant.
type B(f: Bool) = match f { true => Int, false => String }

/// F: the discriminant reads a, an arm reads b.
type F(a: Ev, b: Ev) = match a.k { one => T(b), two => String }

/// G: F with its parameters renamed.
type G(p: Ev, q: Ev) = match p.k { one => T(q), two => String }

/// H: F with its arguments swapped, through a type function without a match.
type H(a: Ev, b: Ev) = F(b, a)

/// RAB.
record RAB(a: Ev, b: Ev) {
  /// V.
  v: F(a, b)
}

/// RAA.
record RAA(a: Ev, b: Ev) {
  /// V.
  v: F(a, a)
}

/// Flagged.
record Flagged {
  /// Flag.
  flag: Bool
  /// V.
  v: B(flag)
}

/// Evs.
let evs: table Ev = { e1 { k: one } }

/// Ins.
let ins: table Ev = { i1 { k: two } }

/// Both keys.
let fei: {e in evs: {i in ins: F(e, i)}} = {}

/// The outer key twice.
let fee: {e in evs: {i in ins: F(e, e)}} = {}

/// Both keys, binders and parameters renamed.
let renamed: {x in evs: {y in ins: G(x, y)}} = {}

/// Both keys, swapped by an expansion.
let swapped: {e in evs: {i in ins: H(e, i)}} = {}

/// One parameter.
let alone: {e in evs: {i in ins: T(e)}} = {}

/// A record binding both its parameters.
let rab: {e in evs: {i in ins: RAB(e, i)}} = {}

/// A record binding its first parameter twice.
let raa: {e in evs: {i in ins: RAA(e, i)}} = {}

/// A Bool discriminant read from a field.
let flagged: Flagged = { flag: true, v: 1 }

emit json { out: "out/" }
`

// FINGERPRINT.md §3, §4.2, §4.4, §5 (DECISIONS 682, 683): a dependent application writes every argument it gives, in parameter order, then after `;` its scrutinee as a source of the function's own parameters and its arms, where `param<i>` is the function's parameter i; so F(e, i) and F(e, e) under two dependent maps, and F(a, b) and F(a, a) in a record, differ in text and hash; renaming the binders and the function's parameters keeps the hash; a one-parameter application writes its one argument (`alone`, `flagged`).
func TestFingerprintDependentArgs(t *testing.T) {
	vs := sourceValues(t, depArgsSource, "fei", "fee", "renamed", "swapped", "alone", "rab", "raa", "flagged")
	inner := `dep(param1;param0["k"],"one"=Int,"two"=String)`
	arms := `;param0["k"],"one"=` + inner + `,"two"=String)`
	nested := func(dep string) string {
		return fpLines("canon-fp v2", "root map(ref(String),map(ref(String),"+dep+"))")
	}
	applied := func(args string) string {
		return fpLines("canon-fp v2", "root map(ref(String),map(ref(String),@0<key(1),key(0)>))",
			"type @0 record params=2", `  field ["v"] dep(`+args+arms+` opt=0 none=- unit=- enc=-`)
	}
	want := map[string]string{
		"fei":     nested("dep(key(1),key(0)" + arms),
		"fee":     nested("dep(key(1),key(1)" + arms),
		"renamed": nested("dep(key(1),key(0)" + arms),
		"swapped": nested("dep(key(0),key(1)" + arms),
		"alone":   nested(`dep(key(1);param0["k"],"one"=Int,"two"=String)`),
		"rab":     applied("param0,param1"),
		"raa":     applied("param0,param0"),
		"flagged": fpLines("canon-fp v2", "root @0", "type @0 record params=0",
			`  field ["flag"] Bool opt=0 none=- unit=- enc=-`,
			`  field ["v"] dep(field["flag"];param0,"false"=String,"true"=Int) opt=0 none=- unit=- enc=-`),
	}
	text := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		got, err := ir.Fingerprint(&vs[name].Type, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if text[name] = string(got); text[name] != want[name] {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want[name])
		}
	}
	for _, pair := range [][2]string{{"fei", "fee"}, {"rab", "raa"}, {"fei", "swapped"}} {
		a, b := vs[pair[0]].Schema, vs[pair[1]].Schema
		if text[pair[0]] == text[pair[1]] || schemaHash(a) == schemaHash(b) {
			t.Errorf("%s and %s read different arguments and share a text or a hash: %s, %s", pair[0], pair[1], a, b)
		}
	}
	if a, b := vs["fei"].Schema, vs["renamed"].Schema; schemaHash(a) != schemaHash(b) {
		t.Errorf("renaming the binders and the parameters moved the hash: %s, %s", a, b)
	}
}
