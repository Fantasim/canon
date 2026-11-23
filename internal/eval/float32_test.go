package eval_test

import (
	"math"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// float32Src holds ADR-0027 §8.1 F7's probe (its "new" column) and the edges of §8's tests.
const float32Src = `local record R {
  a: Float32
  b: Float32
  one: Float32
  tiny: Float32
  nz: Float32
  z: Float32
  rate: Float32
}

local let r: R = { a: 0.1, b: 0.2, one: 1.0, tiny: 5.9604644775390625e-8, nz: -0.0, z: 0.0, rate: 1.05 }

local let sum64: Float = r.a + r.b

local let sum32: Float32 = r.a + r.b

local let chain64: Float = r.a * r.b + r.a

local let copy64: Float = r.a

local let eq: Bool = r.a == 0.1

local let le: Bool = r.a <= 0.1

local let negText: String = "{-r.a}"

local let sumText: String = "{r.a + r.b}"

local let big: Float32 = 1.00000005960464477550

local let intLit: Float = r.a * 3

local let joinIf: Float = if r.a > 0.0 { r.a } else { 2.0 }

local let exact: Float32 = Float32(16777217)

local let direct: Float32 = Float32(9007199791611905)

local let largest: Float32 = 3.4028235677973366e38

local let accumulated: Float32 = [r.one, r.tiny, r.tiny].sum()

local let negZero: Float32 = min(r.nz, r.z)

local let rarity: Int = Int(Float32(20) * r.rate)

local let third: Float32 = 1.0 / 3.0

local let neg: Float32 = -r.a

local let magnitude: Float32 = abs(-r.a)

local let root: Float32 = sqrt(r.b)

local let widened: Float = Float(r.a)

local fn added(a: Float32, b: Float32) -> Float32 {
  var x: Float32 = a
  x += b
  return x
}

local let compound: Float32 = added(r.a, r.b)

local fn widenedAdd(a: Float32, b: Float) -> Float32 {
  var x: Float32 = a
  x += b
  return x
}

local let mixedCompound: Float32 = widenedAdd(r.a, 0.2)

local let point1: Float = 0.1

local let point3: Float = 0.3

local let concat: [Float] = [r.a] + [point1]

local let eqList: Bool = [r.a] == [point1]

local let eqListRev: Bool = [point1] == [r.a]

local let eqMap: Bool = {"k": r.a} == {"k": point1}

local let eqMapRev: Bool = {"k": point1} == {"k": r.a}

local let eqScalar: Bool = r.a == point1

local let minIf: Float = min(r.one, if r.one > 0.0 { point3 } else { 0.5 })

local enum Letter { x, y }

local record Gem {
  w: Int
}

local let gems: table Gem = {
  ruby { w: 1 }
}

local let key: String = "k"

local let oo: [Float32?] = [r.a]

local let me: {Letter: Float32} = { x: r.a }

local let mi: {Int: Float32} = { 1: r.a }

local let mk: {String: Float32} = { "k": r.a }

local let mr: {ref gems: Float32} = { ruby: r.a }

local let eqNested: Bool = [[r.a]] == [[point1]]

local let eqNestedRev: Bool = [[point1]] == [[r.a]]

local let eqOptional: Bool = oo == [point1]

local let eqEnumKeyed: Bool = me == { x: point1 }

local let eqIntKeyed: Bool = mi == { 1: point1 }

local let eqParenKey: Bool = mk == { (key): point1 }

local let eqRefKeyed: Bool = mr == { ruby: point1 }

local let count: Int = 16777217

local let namedInt: Float32 = Float32(x: count)

local let namedFloat: Float32 = Float32(x: point3)

local let namedLit: Float32 = Float32(x: 2.5)

local let xs32: [Float32] = [r.a]

local let fo: Float? = 0.1

local let yes: Bool = r.one > 0.0

local let brIf: Bool = xs32 == [if yes { point1 } else { point1 }]

local let brIfRev: Bool = [if yes { point1 } else { point1 }] == xs32

local let brCoalesce: Bool = xs32 == [fo ?? point1]

local let brCoalesceRev: Bool = [fo ?? point1] == xs32

local let brMatch: Bool = xs32 == [match yes { true => point1, false => point1 }]

local let brMatchRev: Bool = [match yes { true => point1, false => point1 }] == xs32

local let brMixed: Bool = [r.a] == [if yes { point1 } else { 0.5 }]

local let brMixedRev: Bool = [if yes { point1 } else { 0.5 }] == [r.a]

local let brConcat: [Float] = [r.a] + [if yes { point1 } else { point1 }]

local let brConcatRev: [Float] = [if yes { point1 } else { point1 }] + [r.a]

local let brNestedIf: Bool = xs32 == [match yes { true => if yes { point1 } else { point1 }, false => point1 }]

local let brNestedIfRev: Bool = [match yes { true => if yes { point1 } else { point1 }, false => point1 }] == xs32

local let brNestedCoalesce: Bool = xs32 == [if yes { fo ?? point1 } else { point1 }]

local let brNestedCoalesceRev: Bool = [if yes { fo ?? point1 } else { point1 }] == xs32

local let brLiteral: Bool = xs32 == [if yes { 0.1 } else { 0.2 }]

local let brInList: Bool = [xs32] == [[if yes { point1 } else { point1 }]]

local let brInListRev: Bool = [[if yes { point1 } else { point1 }]] == [xs32]

local let brInMap: Bool = mk == { "k": if yes { point1 } else { point1 } }

local let brInMapRev: Bool = { "k": if yes { point1 } else { point1 } } == mk

local let lt: Letter = x

local let ls: [Letter] = [lt]

local let ctxIf: Bool = ls == [if yes { lt } else { y }]

local let gref: ref gems = "ruby"

local let rs: [ref gems] = [gref]

local let ctxRef: Bool = rs == [if yes { gref } else { "ruby" }]

local let og: Gem? = none

local let gs: [Gem] = [{ w: 1 }]

local let ctxRecord: Bool = gs == [og ?? { w: 1 }]

local let oi: Int? = none

local let ois: [Int?] = [none]

local let ctxNone: Bool = ois == [oi ?? none]

local let oiSet: Int? = 5

local let ctxSome: Bool = [oiSet] == [oiSet ?? none]

local let noneLit: Bool = xs32 == [none ?? 0.1]

local let no: Bool = r.one < 0.0

local let bindLit: Float = min(r.a, if no { point3 } else { 0.1 })

local let bindLitRev: Float = min(if no { point3 } else { 0.1 }, r.a)

local let brSibling: [Float] = [r.a] + [if no { point3 } else { 0.1 }]

local let litSibling: [Float] = [r.a] + [0.1, point1]

local let xs2: [Float32] = [r.a, r.a]

local let litSibling32: Bool = xs2 == [0.1, r.a]

local let ys64: [Float] = [point1, point1]

local let litSibling64: Bool = ys64 == [0.1, r.a]

local let xss: [[Float32]] = [[r.a], [r.a]]

local let litNested: Bool = xss == [[0.1], [point1]]

local let litNestedVal: [[Float]] = [[r.a]] + [[0.1], [point1]]

local let arithSibling: [Float] = [r.a] + [1.0 / 3.0, point1]

local let arithAll: [Float32] = [r.a] + [1.0 / 3.0]

local let arithBinding: Float = min(r.one, if no { point3 } else { 1.0 / 3.0 })

local let arithBindingAll: Float32 = min(r.one, if no { 0.5 } else { 1.0 / 3.0 })

local let bigMirror: Bool = xs2 == [1e39, point1]
`

// float32Values are the values of float32Src: a canonical text, and a float's exact value and width where text alone does not tell them.
var float32Values = []struct {
	root, text string
	bits       float64
	width      types.Type
}{
	{"sum64", "0.30000001192092896", 0.30000001192092896, types.FloatType},
	{"sum32", "0.3", 0.30000001192092896, types.Float32Type},
	{"chain64", "0.12000000476837158", 0.12000000476837158, types.FloatType},
	{"copy64", "0.10000000149011612", 0.10000000149011612, types.FloatType},
	{"eq", "true", 0, nil},
	{"le", "true", 0, nil},
	{"negText", "-0.1", 0, nil},
	{"sumText", "0.3", 0, nil},
	{"big", "1.0000001", 1.0000001192092896, types.Float32Type},
	{"intLit", "0.30000001192092896", 0.30000001192092896, types.FloatType},
	{"joinIf", "0.10000000149011612", 0.10000000149011612, types.FloatType},
	{"exact", "16777216", 16777216, types.Float32Type},
	{"direct", "9007200000000000", 9007200328482816, types.Float32Type},
	{"largest", "3.4028235e+38", math.MaxFloat32, types.Float32Type},
	{"accumulated", "1", 1, types.Float32Type},
	{"negZero", "0", math.Copysign(0, -1), types.Float32Type},
	{"rarity", "21", 0, nil},
	{"third", "0.33333334", 0.3333333432674408, types.Float32Type},
	{"neg", "-0.1", -0.10000000149011612, types.Float32Type},
	{"magnitude", "0.1", 0.10000000149011612, types.Float32Type},
	{"root", "0.4472136", 0.4472135901451111, types.Float32Type},
	{"widened", "0.10000000149011612", 0.10000000149011612, types.FloatType},
	{"compound", "0.3", 0.30000001192092896, types.Float32Type},
	{"mixedCompound", "0.3", 0.30000001192092896, types.Float32Type},
	{"concat", "[0.10000000149011612, 0.1]", 0, nil},
	{"eqList", "false", 0, nil},
	{"eqListRev", "false", 0, nil},
	{"eqMap", "false", 0, nil},
	{"eqMapRev", "false", 0, nil},
	{"eqScalar", "false", 0, nil},
	{"minIf", "0.3", 0.3, types.FloatType},
	{"eqNested", "false", 0, nil},
	{"eqNestedRev", "false", 0, nil},
	{"eqOptional", "false", 0, nil},
	{"eqEnumKeyed", "false", 0, nil},
	{"eqIntKeyed", "false", 0, nil},
	{"eqParenKey", "false", 0, nil},
	{"eqRefKeyed", "false", 0, nil},
	{"namedInt", "16777216", 16777216, types.Float32Type},
	{"namedFloat", "0.3", 0.30000001192092896, types.Float32Type},
	{"namedLit", "2.5", 2.5, types.Float32Type},
	{"brIf", "false", 0, nil},
	{"brIfRev", "false", 0, nil},
	{"brCoalesce", "false", 0, nil},
	{"brCoalesceRev", "false", 0, nil},
	{"brMatch", "false", 0, nil},
	{"brMatchRev", "false", 0, nil},
	{"brMixed", "false", 0, nil},
	{"brMixedRev", "false", 0, nil},
	{"brConcat", "[0.10000000149011612, 0.1]", 0, nil},
	{"brConcatRev", "[0.1, 0.10000000149011612]", 0, nil},
	{"brNestedIf", "false", 0, nil},
	{"brNestedIfRev", "false", 0, nil},
	{"brNestedCoalesce", "false", 0, nil},
	{"brNestedCoalesceRev", "false", 0, nil},
	{"brLiteral", "true", 0, nil},
	{"brInList", "false", 0, nil},
	{"brInListRev", "false", 0, nil},
	{"brInMap", "false", 0, nil},
	{"brInMapRev", "false", 0, nil},
	{"ctxIf", "true", 0, nil},
	{"ctxRef", "true", 0, nil},
	{"ctxRecord", "true", 0, nil},
	{"ctxNone", "true", 0, nil},
	{"ctxSome", "true", 0, nil},
	{"noneLit", "true", 0, nil},
	{"bindLit", "0.1", 0.1, types.FloatType},
	{"bindLitRev", "0.1", 0.1, types.FloatType},
	{"brSibling", "[0.10000000149011612, 0.1]", 0, nil},
	{"litSibling", "[0.10000000149011612, 0.1, 0.1]", 0, nil},
	{"litSibling32", "true", 0, nil},
	{"litSibling64", "false", 0, nil},
	{"litNested", "false", 0, nil},
	{"litNestedVal", "[[0.10000000149011612], [0.1], [0.1]]", 0, nil},
	{"arithSibling", "[0.10000000149011612, 0.3333333333333333, 0.1]", 0, nil},
	{"arithAll", "[0.1, 0.33333334]", 0, nil},
	{"arithBinding", "0.3333333333333333", 0.3333333333333333, types.FloatType},
	{"arithBindingAll", "0.33333334", 0.3333333432674408, types.Float32Type},
	{"bigMirror", "false", 0, nil},
}

// EVALUATION.md §6.2; TYPES.md §5.3, §6.2, §7.3; STDLIB.md §2.1, §2.2, §4.3, §9.1: binary32 per operation (DECISIONS 534, 536, 572).
func TestFloat32Values(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "a/a.canon", pkgA+float32Src)
	if out := b.findings(t); !strings.HasPrefix(out, "0 errors") {
		t.Errorf("findings:\n%s", out)
	}
	for _, tc := range float32Values {
		v, ok := b.values[eval.Root{Pkg: "a", Name: tc.root}]
		if !ok {
			t.Errorf("%s: not evaluated", tc.root)
			continue
		}
		if got := v.CanonText(); got != tc.text {
			t.Errorf("%s = %s, want %s", tc.root, got, tc.text)
		}
		f, isFloat := v.(*value.Float)
		if tc.width == nil {
			continue
		}
		if !isFloat || math.Float64bits(f.V) != math.Float64bits(tc.bits) || f.T.Base() != tc.width {
			t.Errorf("%s holds %v, want %v (%v) tagged %v", tc.root, v, tc.bits, tc.width, tc.width)
		}
	}
}
