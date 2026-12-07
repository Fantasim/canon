package ir_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// noneArgSource applies type functions without a match to arguments that can read none (an optional field, a path ending on one) and to one that cannot (TYPES.md §11.1, §11.6).
const noneArgSource = `package a

/// An arm.
enum Arm { flag, text }

/// A key.
record Ko {
  /// Its arm.
  arm: Arm
}

/// A record holding an optional ref.
record Sub {
  /// The optional ref.
  s: ref outs?
}

/// Plain.
type P(k: Ko) = Int

/// P with its name and parameter renamed.
type Q(j: Ko) = Int

/// A Bool.
type B(k: Ko) = Bool

/// P through a path ending on an optional field.
type PS(r: Sub) = P(r.s)

/// PS with an optional argument of its own.
type PB(r: Sub, k: Ko) = P(r.s)

/// An optional argument.
record RO {
  /// A key.
  o: ref outs?
  /// The value.
  w: P(o)?
}

/// RO through Q.
record RQ {
  /// A key.
  o: ref outs?
  /// The value.
  w: Q(o)?
}

/// RO with the expansion written.
record RI {
  /// A key.
  o: ref outs?
  /// The value.
  w: Int?
}

/// An argument that cannot read none.
record RN {
  /// A key.
  o: ref outs
  /// The value.
  w: P(o)?
}

/// List elements and a Bool.
record RL {
  /// A key.
  o: ref outs?
  /// The elements.
  ws: [P(o)]
  /// A Bool.
  b: B(o)?
}

/// An optional argument read in the expansion.
record RS {
  /// A record.
  x: Sub
  /// The value.
  w: PS(x)?
}

/// An optional argument of the application, then one read in its expansion.
record RB {
  /// A record.
  x: Sub
  /// A key.
  o: ref outs?
  /// The value.
  w: PB(x, o)?
}

/// The keys.
let outs: table Ko = { o1 { arm: flag } }

/// RO.
let ro: RO = { o: o1, w: 5 }

/// RQ.
let rq: RQ = { o: o1, w: 5 }

/// RI.
let ri: RI = { w: 5 }

/// RN.
let rn: RN = { o: o1, w: 5 }

/// RL.
let rl: RL = { o: o1, ws: [1], b: true }

/// RS.
let rs: RS = { x: { s: o1 }, w: 5 }

/// RB.
let rb: RB = { x: { s: o1 }, o: o1, w: 5 }

emit json { out: "out/" }
`

// FINGERPRINT.md §3, §4.2, §4.4, §5 (TYPES.md §11.1, §11.6; DECISIONS 307, 685): an application of a type function without a match that gives an argument that can read none writes nn(<sources>;T), the application's own such arguments before those its expansion's application gives, so `w: P(o)?` with `o: ref outs?` differs from `w: Int?` in text and hash; an argument that cannot read none keeps the plain expansion (RN); renaming the function and its parameter keeps the hash (RO, RQ). It fails when the expansion drops the mark: RO's text is then RI's.
func TestFingerprintNoneArgs(t *testing.T) {
	vs := sourceValues(t, noneArgSource, "ro", "rq", "ri", "rn", "rl", "rs", "rb")
	head := []string{"canon-fp v2", "root @0", "type @0 record params=0"}
	o := `  field ["o"] ref(String) opt=1 none=null unit=- enc=-`
	x := `  field ["x"] @1 opt=0 none=- unit=- enc=-`
	sub := []string{"type @1 record params=0", `  field ["s"] ref(String) opt=1 none=null unit=- enc=-`}
	lines := func(ls ...string) string { return fpLines(slices.Concat(head, ls)...) }
	want := map[string]string{
		"ro": lines(o, `  field ["w"] nn(field["o"];Int) opt=1 none=null unit=- enc=-`),
		"rq": lines(o, `  field ["w"] nn(field["o"];Int) opt=1 none=null unit=- enc=-`),
		"ri": lines(o, `  field ["w"] Int opt=1 none=null unit=- enc=-`),
		"rn": lines(`  field ["o"] ref(String) opt=0 none=- unit=- enc=-`, `  field ["w"] Int opt=1 none=null unit=- enc=-`),
		"rl": lines(o, `  field ["ws"] list(nn(field["o"];Int)) opt=0 none=- unit=- enc=-`,
			`  field ["b"] nn(field["o"];Bool) opt=1 none=null unit=- enc=-`),
		"rs": lines(slices.Concat([]string{x, `  field ["w"] nn(field["x","s"];Int) opt=1 none=null unit=- enc=-`}, sub)...),
		"rb": lines(slices.Concat([]string{x, o, `  field ["w"] nn(field["o"],field["x","s"];Int) opt=1 none=null unit=- enc=-`}, sub)...),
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
	if a, b := vs["ro"].Schema, vs["ri"].Schema; text["ro"] == text["ri"] || schemaHash(a) == schemaHash(b) {
		t.Errorf("w: P(o)? and w: Int? share a text or a hash: %s, %s", a, b)
	}
	if a, b := vs["ro"].Schema, vs["rq"].Schema; schemaHash(a) != schemaHash(b) {
		t.Errorf("renaming the type function and its parameter moved the hash: %s, %s", a, b)
	}
}

// TYPES.md §11.6, DECISIONS 685: the IR keeps the mark on the expansion's TypeRef, the sources in parameter order; an argument that cannot read none leaves it nil.
func TestExpansionNoneArgs(t *testing.T) {
	vs := sourceValues(t, noneArgSource, "ro", "rn", "rb")
	w := func(name string) *ir.TypeRef {
		fields := vs[name].Type.Named.(*ir.Record).Fields
		return &fields[len(fields)-1].Type
	}
	if got := w("rn").NoneArgs; got != nil {
		t.Errorf("rn: NoneArgs %v, want nil", got)
	}
	cases := map[string][][]string{"ro": {{"o"}}, "rb": {{"o"}, {"x", "s"}}}
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		got := w(name).NoneArgs
		if len(got) != len(cases[name]) {
			t.Fatalf("%s: NoneArgs %v, want the paths %v", name, got, cases[name])
		}
		for i, s := range got {
			if !slices.Equal(s.WirePath, cases[name][i]) {
				t.Errorf("%s: source %d reads %v, want %v", name, i, s.WirePath, cases[name][i])
			}
		}
	}
}
