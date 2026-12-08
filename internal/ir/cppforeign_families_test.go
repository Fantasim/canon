package ir_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const (
	familyDefinesSrc = `package a

/// Words; the defines keep the names.
enum Word @cpp(defines: "") {
  /// A builder.
  Builder
  /// Build with a leading zero, no number strconv writes.
  Build03
  /// A signed number.
  Build_3
  /// Decode of a name.
  DecodeFile
  /// kBulk without a number.
  kBulk
  /// kBulk of a letter.
  kBulkX
  /// The first array of a list constant, no number.
  kPRIMESElems
  /// An array no constant has: Elems0 is never written.
  kPRIMESElems0
  /// A flat list writes k<NAME>Elems alone, whatever its size.
  kFLATElems1
  /// Likewise a flat map.
  kFLATMAPElems2
}

emit cpp { out: "@features/a", namespace: "a", mode: types }
`
	familyBakedSrc = `package b

/// A thing.
record Thing {
  /// Its key.
  a: Int
}

/// The things.
let things: [Thing] keyed by a = [{ a: 1 }]

/// Primes.
const PRIMES = [2, 3]

/// A flat list, too long to need no array.
const FLAT = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]

/// A flat map.
const FLATMAP = { "a": 1, "b": 2 }

emit cpp { out: "@features/b", namespace: "b", mode: baked }
`
	familyDataSrc = `package c

/// A thing.
record Thing {
  /// Its key.
  a: Int
}

/// The things.
let things: [Thing] keyed by a = [{ a: 1 }]

emit cpp { out: "@features/c", namespace: "c", mode: data }
emit json { out: "out/" }
emit bin { out: "out/" }
`
)

// TestForeignDefinesNotFamilies is DECISIONS 566 (D-DEFINEFAMILIES), CODEGEN.md §7.9, as the negative of the numbered families: a foreign #define named Builder, DecodeFile, kBulk or kBulkX, or spelled with a number strconv never writes (Build03, Build_3, k<NAME>Elems0), is no name of Build<N>, Decode<N>, kBulk<N> or k<NAME>Elems<N>, (Build and Decode themselves are members §7.9's fixed list already judges, not this rule's) so a baked and a data emit that read nothing of the defining package are no E8005.
func TestForeignDefinesNotFamilies(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(familyDefinesSrc))
	w.add(t, "b/b.canon", []byte(familyBakedSrc))
	w.add(t, "c/c.canon", []byte(familyDataSrc))
	w.add(t, "b.things.json", []byte(`[{ "a": 1 }]`))
	w.add(t, "c.things.json", []byte(`[{ "a": 1 }]`))
	w.calls = w.fixtureCalls
	w.build(t)
	if out := w.findings(t); strings.Contains(out, string(diag.E8005.Def().Code)) {
		t.Errorf("a define that is no numbered family is a finding:\n%s", out)
	}
}

// familyShapeSrc is package d, whose constant X has the literal of a row of TestForeignDefineFamilyShapes.
const familyShapeSrc = `package d

/// A shade the emit opens.
enum Shade { dim }

/// A tone the emit keeps closed.
enum Tone { low }

/// A point.
record P {
  /// Its value.
  a: Int
}

/// The constant judged.
const X = %s

emit cpp { out: "@features/d", namespace: "d", mode: types, open: [Shade] }
`

// TestForeignDefineFamilyShapes is DECISIONS 566 (D-DEFINEFAMILIES), CODEGEN.md §7.9, §5.1: a foreign #define kXElems1 is E8005 exactly when gen/cpp can write the constant X through numbered arrays at some size (ir's CppNamePlan.NestedArrays, the condition gen/cpp's hoisting calls): two container levels whose map keys and leaf an array holds; an optional list below the second level, a record leaf, a leaf or a map key of an enum the emit opens never are, at any size.
func TestForeignDefineFamilyShapes(t *testing.T) {
	cases := []struct {
		name, lit string
		want      bool
	}{
		{"two levels of Int", "[[1], [2]]", true},
		{"a closed enum leaf", "[[Tone.low]]", true},
		{"a map keyed by a closed enum", "[{ t: 1 for t in Tone.members }]", true},
		{"an optional list below the second level", "[[[1], none]]", false},
		{"a record leaf", "[[P { a: 1 }]]", false},
		{"an opened enum leaf", "[[Shade.dim]]", false},
		{"a map keyed by an opened enum", "[{ s: 1 for s in Shade.members }]", false},
	}
	defines := strings.ReplaceAll(familyDefinesSrc, "Builder", "kXElems1")
	for _, c := range cases {
		w := newWorld(t)
		w.add(t, "a/a.canon", []byte(defines))
		w.add(t, "d/d.canon", []byte(fmt.Sprintf(familyShapeSrc, c.lit)))
		w.calls = w.fixtureCalls
		w.build(t)
		out := w.findings(t)
		if got := strings.Contains(out, "kXElems1 is declared for d.X"); got != c.want {
			t.Errorf("%s: kXElems1 judged %v, want %v:\n%s", c.name, got, c.want, out)
		}
	}
}
