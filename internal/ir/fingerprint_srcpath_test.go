package ir_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// srcPathSource reads type arguments down a path from a dependent map's key and from a record parameter (TYPES.md §11.1).
const srcPathSource = `package a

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

/// U.
type U(s: Sub) = match s.k { one => Int, two => String }

/// RS.
record RS(s: Sub) {
  /// V.
  v: U(s)
}

/// RP.
record RP(e: Ev) {
  /// V.
  v: U(e.x)
}

/// Evs.
let evs: table Ev = { e1 { k: one, x: { k: one } } }

/// Subs.
let subs: table Sub = { s1 { k: two } }

/// Through a path from the outer key.
let viaPath: {e in evs: {i in evs: U(e.x)}} = { e1: { e1: 1 } }

/// The outer key itself, of another collection.
let direct: {e in subs: {i in evs: U(e)}} = { s1: { e1: "x" } }

/// A record applied down a path from the key.
let applied: {e in evs: RS(e.x)} = { e1: { v: 1 } }

/// A record whose field reads down a path from its parameter.
let inBody: {e in evs: RP(e)} = { e1: { v: 1 } }

emit json { out: "out/" }
`

// FINGERPRINT.md §3, §4.2, §4.4: a key or parameter source writes the wire path it reads down after it (`key(1)["x"]`, `param0["x"]`), as a field source does, so `U(e.x)` over evs and `U(e)` over subs differ in text and hash; a source without a path writes none.
func TestFingerprintSourcePath(t *testing.T) {
	vs := sourceValues(t, srcPathSource, "viaPath", "direct", "applied", "inBody")
	arms := `;param0["k"],"one"=Int,"two"=String)`
	want := map[string]string{
		"viaPath": fpLines("canon-fp v2", `root map(ref(String),map(ref(String),dep(key(1)["x"]`+arms+"))"),
		"direct":  fpLines("canon-fp v2", "root map(ref(String),map(ref(String),dep(key(1)"+arms+"))"),
		"applied": fpLines("canon-fp v2", `root map(ref(String),@0<key(0)["x"]>)`,
			"type @0 record params=1", `  field ["v"] dep(param0`+arms+` opt=0 none=- unit=- enc=-`),
		"inBody": fpLines("canon-fp v2", "root map(ref(String),@0<key(0)>)",
			"type @0 record params=1", `  field ["v"] dep(param0["x"]`+arms+` opt=0 none=- unit=- enc=-`),
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		got, err := ir.Fingerprint(&vs[name].Type, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(got) != want[name] {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want[name])
		}
	}
	if schemaHash(vs["viaPath"].Schema) == schemaHash(vs["direct"].Schema) {
		t.Errorf("a key read down a path and another key read whole share a hash: %s, %s", vs["viaPath"].Schema, vs["direct"].Schema)
	}
}
