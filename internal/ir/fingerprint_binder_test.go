package ir_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// binderSource nests dependent maps whose values read an outer or an inner binder (TYPES.md §11.5).
const binderSource = `package a

/// K.
enum K { one, two }

/// Sub.
record Sub {
  /// K.
  k: K
}

/// Ev.
record Ev {
  /// K.
  k: K
  /// X.
  x: Sub
}

/// T.
type T(e: Ev) = match e.k { one => Int, two => String }

/// U.
type U(s: Sub) = match s.k { one => Int, two => String }

/// R.
record R(x: Ev, y: Ev, z: Ev) {
  /// V.
  v: T(z)
}

/// Evs.
let evs: table Ev = { e1 { k: one, x: { k: one } } }

/// Ins.
let ins: table Ev = { i1 { k: two, x: { k: two } } }

/// Outer.
let outer: {e in evs: {i in ins: T(e)}} = { e1: { i1: 1 } }

/// Inner.
let inner: {e in evs: {i in ins: T(i)}} = { e1: { i1: "x" } }

/// Renamed.
let renamed: {x in evs: {y in ins: T(x)}} = { e1: { i1: 1 } }

/// Shadowed: the inner binder hides the outer one of its name.
let shadow: {e in evs: {e in ins: T(e)}} = { e1: { i1: "x" } }

/// Alone.
let alone: {i in ins: T(i)} = { i1: "x" }

/// Outer, through a path.
let outerPath: {e in evs: {i in ins: U(e.x)}} = { e1: { i1: 1 } }

/// Inner, through a path.
let innerPath: {e in evs: {i in ins: U(i.x)}} = { e1: { i1: "x" } }

/// Three.
let three: {a in evs: {b in ins: {c in evs: R(a, b, c)}}} = {}

emit json { out: "out/" }
`

// binderValues builds binderSource clean and returns its values by name.
func binderValues(t *testing.T) map[string]*ir.Value {
	t.Helper()
	return sourceValues(t, binderSource, "outer", "inner", "renamed", "alone", "three", "outerPath", "innerPath", "shadow")
}

// sourceValues builds package a of src clean and returns the values names by name.
func sourceValues(t *testing.T, src string, names ...string) map[string]*ir.Value {
	t.Helper()
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(src))
	pkgs := w.build(t)
	if out := w.findings(t); !strings.HasPrefix(out, noFindings) {
		t.Fatalf("must be clean:\n%s", out)
	}
	out := map[string]*ir.Value{}
	for _, name := range names {
		v := valueOf(pkgs, "a", name)
		if v == nil {
			t.Fatalf("no value a.%s", name)
		}
		out[name] = v
	}
	return out
}

// schemaHash is the hash part of a `$schema` identifier (FINGERPRINT.md §2.1).
func schemaHash(id string) string { return id[strings.LastIndex(id, "@"):] }

// FINGERPRINT.md §4.2, §4.4; TYPES.md §11.5: a key source names the dependent map whose key it reads by its depth, 0 the innermost map holding it, so `T(e)` and `T(i)` (and `U(e.x)` and `U(i.x)`) inside `{e in evs: {i in ins: …}}` differ in text and hash; a binder's name is not in the text (DECISIONS 446), so renaming the binders keeps both; a binder that shadows an outer one of its name is the inner one (TYPES.md §11.5, as verification binds it); an inner map that reads only its own binder writes the text it has alone.
func TestFingerprintKeyBinder(t *testing.T) {
	vs := binderValues(t)
	arms := `;param0["k"],"one"=Int,"two"=String)`
	want := map[string]string{
		"outer":   fpLines("canon-fp v2", "root map(ref(String),map(ref(String),dep(key(1)"+arms+"))"),
		"inner":   fpLines("canon-fp v2", "root map(ref(String),map(ref(String),dep(key(0)"+arms+"))"),
		"shadow":  fpLines("canon-fp v2", "root map(ref(String),map(ref(String),dep(key(0)"+arms+"))"),
		"renamed": fpLines("canon-fp v2", "root map(ref(String),map(ref(String),dep(key(1)"+arms+"))"),
		"alone":   fpLines("canon-fp v2", "root map(ref(String),dep(key(0)"+arms+")"),
		"three": fpLines("canon-fp v2", "root map(ref(String),map(ref(String),map(ref(String),@0<key(2),key(1),key(0)>)))",
			"type @0 record params=3", `  field ["v"] dep(param2`+arms+` opt=0 none=- unit=- enc=-`),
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
	if text["outer"] == text["inner"] || schemaHash(vs["outer"].Schema) == schemaHash(vs["inner"].Schema) {
		t.Errorf("an outer and an inner binder read alike: %s, %s", vs["outer"].Schema, vs["inner"].Schema)
	}
	if schemaHash(vs["outerPath"].Schema) == schemaHash(vs["innerPath"].Schema) {
		t.Errorf("an outer and an inner binder read through a path alike: %s, %s", vs["outerPath"].Schema, vs["innerPath"].Schema)
	}
	if schemaHash(vs["shadow"].Schema) != schemaHash(vs["inner"].Schema) {
		t.Errorf("a shadowing binder does not read as the inner one: %s, %s", vs["shadow"].Schema, vs["inner"].Schema)
	}
	if schemaHash(vs["outer"].Schema) != schemaHash(vs["renamed"].Schema) {
		t.Errorf("renaming the binders moved the hash: %s, %s", vs["outer"].Schema, vs["renamed"].Schema)
	}
}
