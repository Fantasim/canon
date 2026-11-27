package eval_test

import (
	"math"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// float32OptSrc holds a Float32 held by an optional, reached by every way out of one: a
// parameter, a let, a field, a list element, a map value, a case field, a var, an alias, a method.
const float32OptSrc = `local fn coal(oa: Float32?, k: Float32) -> String {
  return "{oa ?? k}"
}

local let paramSome: String = coal(0.1, 0.2)

local let paramNone: String = coal(none, 0.2)

local fn letCoal(oa: Float32?) -> String {
  let y = oa ?? Float32(0.25)
  return "{y}"
}

local let localLet: String = letCoal(0.1)

local record RO {
  o: Float32?
  f: Float32
}

local let ro: RO = { o: 0.3, f: 0.5 }

local let fieldCoal: String = "{ro.o ?? ro.f}"

local fn spec(o: Float32?) -> String {
  return "{o ?? Float32(-0.1):+,}"
}

local let specLargest: String = spec(-3.4028235e38)

local let fieldUnwrap: String = "{ro.o!}"

local let fieldPresent: String = "{ro.o}"

local let recordText: String = "{ro}"

local let po: Float32? = 0.1

local let letPresent: String = "{po}"

local let letCoalLit: String = "{po ?? 0.5}"

local fn unwrapped(p: Float32?) -> String {
  return "{p!}"
}

local let paramUnwrap: String = unwrapped(0.1)

local fn narrowedIf(p: Float32?) -> String {
  return "{if p != none { p } else { Float32(0.5) }}"
}

local let paramNarrowedIf: String = narrowedIf(0.1)

local fn narrowed(p: Float32?) -> String {
  if p != none {
    return "{p}"
  }
  return "none"
}

local let paramNarrowed: String = narrowed(0.1)

local let ol: [Float32?] = [0.1, none]

local let listText: String = "{ol}"

local let listElem: String = "{ol[0] ?? Float32(0.5)}"

local let om: {String: Float32?} = { "k": 0.1 }

local let kk: String = "k"

local let mapText: String = "{om}"

local let mapValue: String = "{om[kk] ?? Float32(0.5)}"

local let yes: Bool = ro.f > 0.0

local let matched: String = "{match yes { true => po ?? Float32(0.5), false => Float32(0.5) }}"

local variant V {
  a { x: Float32, y: Float32? }
}

local let vv: V = a{ x: 0.1, y: 0.2 }

local let caseFields: String = "{vv}"

local fn varSet() -> String {
  var x: Float32? = none
  x = 0.1
  return "{x ?? Float32(0.5)}"
}

local let varAssigned: String = varSet()

local type Rate = Float32?

local let rt: Rate = 0.1

local let aliasText: String = "{rt ?? Float32(0.5)}"

local let oro: RO? = { o: 0.3, f: 0.5 }

local let chain: String = "{oro?.o ?? Float32(0.5)}"

local let fixed: String = "{ro.o ?? 0.5:.3}"

local let fo: Float? = none

local record RF {
  f: Float32
}

local let rf: RF = { f: 0.3 }

local let widened: String = "{fo ?? rf.f}"

local record Holder {
  oa: Float32?

  fn fieldCoal(k: Float32) -> String {
    return "{oa ?? k}"
  }
}

local let h: Holder = { oa: 0.1 }

local let method: String = h.fieldCoal(0.5)
`

// float32OptTexts are float32OptSrc's texts: binary32 digits wherever the static type is Float32.
var float32OptTexts = []struct{ root, text string }{
	{"paramSome", "0.1"},
	{"paramNone", "0.2"},
	{"localLet", "0.1"},
	{"fieldCoal", "0.3"},
	{"specLargest", "-3.4028235e+38"},
	{"fieldUnwrap", "0.3"},
	{"fieldPresent", "0.3"},
	{"recordText", "RO{o: 0.3, f: 0.5}"},
	{"letPresent", "0.1"},
	{"letCoalLit", "0.1"},
	{"paramUnwrap", "0.1"},
	{"paramNarrowedIf", "0.1"},
	{"paramNarrowed", "0.1"},
	{"listText", "[0.1, none]"},
	{"listElem", "0.1"},
	{"mapText", `{"k": 0.1}`},
	{"mapValue", "0.1"},
	{"matched", "0.1"},
	{"caseFields", "a{x: 0.1, y: 0.2}"},
	{"varAssigned", "0.1"},
	{"aliasText", "0.1"},
	{"chain", "0.3"},
	{"fixed", "0.300"},
	{"widened", "0.30000001192092896"},
	{"method", "0.1"},
}

// STDLIB.md §9.1, CONFORMANCE.md §2.2, EVALUATION.md §4.3: a present Float32 optional prints binary32 digits.
func TestFloat32OptionalText(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "a/a.canon", pkgA+float32OptSrc)
	if out := b.findings(t); !strings.HasPrefix(out, "0 errors") {
		t.Errorf("findings:\n%s", out)
	}
	for _, tc := range float32OptTexts {
		v, ok := b.values[eval.Root{Pkg: "a", Name: tc.root}]
		if !ok {
			t.Errorf("%s: not evaluated", tc.root)
			continue
		}
		if got := v.CanonText(); got != tc.text {
			t.Errorf("%s = %s, want %s", tc.root, got, tc.text)
		}
	}
}

// EVALUATION.md §4.3, STDLIB.md §9.1: a Float32 stored in an optional holds a Float32, not the optional.
func TestFloat32OptionalHeld(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "a/a.canon", pkgA+float32OptSrc)
	for _, root := range []string{"po", "rt"} {
		f, ok := b.values[eval.Root{Pkg: "a", Name: root}].(*value.Float)
		if !ok || math.Float64bits(f.V) != math.Float64bits(float64(float32(0.1))) || f.T.Base() != types.Type(types.Float32Type) {
			t.Errorf("%s holds %#v, want binary32 0.1 tagged Float32", root, b.values[eval.Root{Pkg: "a", Name: root}])
		}
	}
}

// WIRE.md §7.2: a present Float32 optional field is emitted in binary32 digits.
func TestFloat32OptionalWire(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "a/a.canon", pkgA+float32OptSrc)
	out, err := wire.Text(b.values[eval.Root{Pkg: "a", Name: "ro"}])
	if want := "{\n  \"o\": 0.3,\n  \"f\": 0.5\n}\n"; err != nil || string(out) != want {
		t.Errorf("ro emits %q (%v), want %q", out, err, want)
	}
}
