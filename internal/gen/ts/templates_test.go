package tsgen_test

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"golang.org/x/tools/txtar"
)

const (
	templatesCase = "templates"
	templatesSeed = 40
	randomFloats  = 600
	maxSafeInt    = 1<<53 - 1
	maxDuration   = 9223372036854
	float32Width  = 32
	hexLower      = byte(0x78)
)

// tplSpec is a format spec of the fixture, its fns i<tag> (Int), b<tag> (@ts(bigint) Int), f<tag> (Float) and g<tag> (Float32); a hex spec has no Float fns.
type tplSpec struct {
	tag               string
	plus, comma, zero bool
	width, decimals   int
	hex               byte
}

func (s tplSpec) syntax() syntax.FormatSpec {
	return syntax.FormatSpec{Plus: s.plus, Comma: s.comma, Zero: s.zero, Width: s.width, Decimals: s.decimals, Hex: s.hex}
}

var tplSpecs = []tplSpec{
	{"00", false, false, false, 0, -1, 0},
	{"01", true, false, false, 0, -1, 0},
	{"02", false, true, false, 0, -1, 0},
	{"03", false, false, false, 8, -1, 0},
	{"04", false, false, true, 8, -1, 0},
	{"05", true, false, true, 8, -1, 0},
	{"06", false, true, false, 12, -1, 0},
	{"07", true, true, false, 12, -1, 0},
	{"08", false, false, false, 0, 0, 0},
	{"09", false, false, false, 0, 2, 0},
	{"10", false, false, false, 0, 3, 0},
	{"11", false, false, false, 0, 10, 0},
	{"12", false, false, false, 0, 20, 0},
	{"13", false, true, false, 0, 2, 0},
	{"14", true, false, true, 12, 3, 0},
	{"15", false, true, false, 14, 1, 0},
	{"16", true, false, false, 10, 0, 0},
	{"17", false, false, false, 0, -1, hexLower},
	{"18", false, false, false, 0, -1, syntax.HexUpper},
	{"19", true, false, false, 0, -1, hexLower},
	{"20", true, false, true, 8, -1, hexLower},
	{"21", false, false, false, 8, -1, hexLower},
	{"22", false, false, true, 10, -1, syntax.HexUpper},
}

// tplRow is one call of a generated fn and the text the evaluator's own steps give.
type tplRow struct {
	Fn   string `json:"fn"`
	Args []any  `json:"args"`
	Want string `json:"want"`
}

// tplInts are the Ints the specs meet: signs, group edges, the safe range, and (bigint fns only) the Int64 range.
var (
	tplInts    = []int64{0, 1, -1, 9, 10, 255, -255, 999, 1000, -1000, 1234567, -1234567, maxSafeInt, -maxSafeInt, 1 << 40}
	tplBigInts = []int64{1 << 53, -(1 << 53), math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1}
)

// tplFloats are the edge Floats: ±0, subnormals, powers of ten around 1e-7 and 1e21, exact ties at the decimals the specs use, 0.1+0.2, the extremes.
func tplFloats() []float64 {
	out := []float64{0, math.Copysign(0, -1), 5e-324, -5e-324, 2.2250738585072014e-308, 1e-7, 1e-6, 9.999999e-7, 1.5e-7, 0.1, 0.1 + 0.2, 1.0 / 3, 0.5, 1.5, 2.5, -2.5, 0.125, 0.375, -0.375,
		1.005, 4.35, 0.005, -0.001, -0.0004, 0.045, 1e20, 999999999999999900000, 1e21, 1.5e21, 1e22, 123456789.125, -1234567.891, 1e15, 123456789012345680000,
		float64(1<<50) + 0.25, math.MaxFloat64, -math.MaxFloat64, 1e100, 1.7976931348623157e308, 100, 1000, 999.9995, 0.5e-20}
	out = append(out, tplTies()...)
	rng := rand.New(rand.NewPCG(templatesSeed, templatesSeed))
	for len(out) < randomFloats {
		if f := math.Float64frombits(rng.Uint64()); !math.IsNaN(f) && !math.IsInf(f, 0) {
			out = append(out, f)
		}
	}
	return out
}

// tplTies are the exact ties of the decimals the specs use, odd multiples of 2^-(N+1), each signed: 0.25 and 0.75 (N=1), 0.0625 (N=3), 2^-11 (N=10), 2^-21 (N=20), and a tie above 1 at N=0 and N=2.
func tplTies() []float64 {
	var out []float64
	for _, v := range []float64{0.25, 0.75, 0.0625, 0.1875, math.Ldexp(1, -11), math.Ldexp(3, -11), math.Ldexp(1, -21), math.Ldexp(3, -21), 3.5, 1.125, 1234.625} {
		out = append(out, v, -v)
	}
	return out
}

// tplFloats32 are binary32 values: shortest digits (0.1, 1/3), the boundaries, subnormals, a tie of the shortest digits, and random bit patterns.
func tplFloats32() []float64 {
	out := []float64{0, math.Copysign(0, -1)}
	for _, f := range []float32{0.1, 0.3, 1.0 / 3, 16777216, 3.4028235e38, -3.4028235e38, 1e-45, 1.17549435e-38, 2097152.25, 1e10, 123456.789, 8388608.5, 1e21, 1e-7, 0.5, 2.5, 1.005, 0.2, 7e22, 9.999999e20} {
		out = append(out, float64(f), -float64(f))
	}
	rng := rand.New(rand.NewPCG(templatesSeed+1, templatesSeed))
	for len(out) < randomFloats {
		if f := math.Float32frombits(rng.Uint32()); !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) {
			out = append(out, float64(f))
		}
	}
	return out
}

// tplDurations are Durations in milliseconds: every unit, carries, a negative, the zero, the extremes.
var tplDurations = []int64{0, 1, -1, 999, 1000, 1500, 59999, 60000, 90000, 3599999, 5400000, 86399999, 86400000, 172800000, -250, -5400000, 90061001, maxDuration, -maxDuration}

// tplRows are every fn of the fixture with the values of its type, and the reference text: std.Format on the evaluator's value (STDLIB.md §9.5), types.FloatText, types.DurationText (§9.2, §9.3).
func tplRows() []tplRow {
	var rows []tplRow
	for _, s := range tplSpecs {
		fs := s.syntax()
		for _, v := range tplInts {
			rows = append(rows, tplRow{"i" + s.tag, []any{v}, std.Format(&value.Int{V: v}, fs)})
		}
		for _, v := range append(append([]int64{}, tplInts...), tplBigInts...) {
			rows = append(rows, tplRow{"b" + s.tag, []any{strconv.FormatInt(v, 10)}, std.Format(&value.Int{V: v}, fs)})
		}
		if s.hex != 0 {
			continue
		}
		for _, v := range tplFloats() {
			rows = append(rows, tplRow{"f" + s.tag, []any{v}, std.Format(&value.Float{V: v, T: types.FloatType}, fs)})
		}
		for _, v := range tplFloats32() {
			rows = append(rows, tplRow{"g" + s.tag, []any{v}, std.Format(&value.Float{V: v, T: types.Float32Type}, fs)})
		}
	}
	for _, v := range tplDurations {
		rows = append(rows, tplRow{"dur", []any{v}, types.DurationText(v)})
	}
	for _, v := range tplDurations {
		rows = append(rows, tplRow{"durBig", []any{strconv.FormatInt(v, 10)}, types.DurationText(v)})
	}
	for _, v := range tplFloats32() {
		want := types.FloatText(v, float32Width)
		rows = append(rows, tplRow{"optCoal", []any{v, 0.5}, want}, tplRow{"optCoal", []any{nil, v}, want},
			tplRow{"optLet", []any{v, 0.5}, want}, tplRow{"optLet", []any{nil, v}, want},
			tplRow{"holderFieldCoal", []any{map[string]any{"oa": v}, 0.5}, want})
	}
	return append(rows, tplRow{"mixed", []any{0.30000000000000004, 0.1, -1234567, 5400000}, "x=0.30000000000000004 y=0.10 n=-1,234,567 d=1h30m!"})
}

// tplDriver calls the generated module as a host does: a Int of a @ts(bigint) fn is a bigint, given as text; %s is the rows.
const tplDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import * as mod from "./features/a/a.js";

const rows = %s;
const big = (fn) => fn.startsWith("b") || fn === "durBig";

test("templates give the evaluator's text", () => {
  for (const row of rows) {
    const args = big(row.fn) ? row.args.map((a) => BigInt(a)) : row.args;
    const got = mod[row.fn](...args);
    assert.equal(got, row.want, row.fn + "(" + row.args.join(", ") + ")");
  }
});
`

// CONFORMANCE.md §2.2, §3, §5 (CNF-03), §7.2, STDLIB.md §9.1-§9.3, §9.5, ADR-0027 §10.1 (D-FPTEXT): every Float, Float32 and Duration template part, with every format spec, in plain and @ts(bigint) fns, is under node the text the evaluator writes; -0, subnormals, the 1e21 boundary, ties, `+` and padding with hex on negatives and MinInt64 included; the module type-checks with both compilers.
func TestTemplatesRunLikeTheEvaluator(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	root := t.TempDir()
	paths := writeOutputs(t, root, rangeWorld(t, templatesCase).generate(t))
	strictCheck(t, tc, paths)
	out := compile(t, tc, root, paths...)
	raw, err := json.Marshal(tplRows())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, "templates"+testSuffix), []byte(fmt.Sprintf(tplDriver, raw)))
	runTests(t, tc, out)
}

// STDLIB.md §9.5 step 1, D-FPTEXT: a spec the checker allows is written through the helper units, never `toFixed`, `toString(16)` or `toLocaleString` in the fns; a Float32 takes canonF32Text, a Float String, a Duration canonDurationText (canonDurationTextBig in a @ts(bigint) fn).
func TestTemplatesGenerated(t *testing.T) {
	var module string
	for _, o := range rangeWorld(t, templatesCase).generate(t) {
		if strings.HasSuffix(o.Path, "a.ts") {
			module = string(o.Content)
		}
	}
	_, fns, found := strings.Cut(module, "\n/** An Int with a spec. */\nexport function")
	if !found {
		t.Fatal("the module has no fns")
	}
	for _, bad := range []string{"toFixed", "toString(16)", "toLocaleString", "String(canon"} {
		if strings.Contains(fns, bad) {
			t.Errorf("the fns use %q", bad)
		}
	}
	for _, want := range []string{
		"return canonSpec(canonHex(n, false), true, false, true, 8);",
		"return canonSpec(canonHexBig(n, false), true, false, true, 8);",
		"return canonSpec(canonFixed(x, 3), true, false, true, 12);",
		"return canonF32Text(x);",
		"return String(x);",
		"return canonDurationText(x);",
		"return canonDurationTextBig(x);",
		"return canonFixed(x, 0);",
		"return canonIntFixed(n, 2);",
		"return canonIntFixedBig(n, 2);",
	} {
		if !strings.Contains(fns, want) && !strings.Contains(fns, strings.Replace(want, "return ", "return \"\" + ", 1)) {
			t.Errorf("no %q", want)
		}
	}
}

// coalesceSource is a Float32 through `??`: the text is binary32 by the static type (STDLIB.md §9.1, CONFORMANCE.md §2.2), and the module is checked against types.FloatText at 32.
const coalesceSource = `/// A Float32 through ??.
package a

/// The optional or its fallback, as text.
export fn coal(oa: Float32?, k: Float32) -> String { return "{oa ?? k}" }

emit ts { out: "@features/a/a.ts" }
`

// coalesceDriver gives the optional present and none, and the module's text is the binary32 text; %s is the values.
const coalesceDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { coal } from "./features/a/a.js";

const rows = %s;
test("a Float32 through ?? is the binary32 text", () => {
  for (const [value, want] of rows) {
    assert.equal(coal(value, value), want);
    assert.equal(coal(null, value), want);
  }
});
`

// STDLIB.md §9.1 (a Float32 by its static type), §9.2, ADR-0027 §10.1: `{oa ?? k}` is canonF32Text of the coalesced value, present or not, the text with binary32 digits (0.1, 16777216, the largest binary32).
func TestFloat32CoalesceRuns(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	files := []txtar.File{{Name: "a/a.canon", Data: []byte(coalesceSource)}}
	root := t.TempDir()
	var paths []string
	for _, o := range buildWorld(t, files).generate(t) {
		if strings.HasSuffix(o.Path, "a.ts") && !strings.Contains(string(o.Content), "return canonF32Text(oa ?? k);") {
			t.Error("no canonF32Text of the coalesced value")
		}
		paths = append(paths, writeOutputs(t, root, []output{o})...)
	}
	strictCheck(t, tc, paths)
	out := compile(t, tc, root, paths...)
	var rows [][2]any
	for _, v := range tplFloats32() {
		rows = append(rows, [2]any{v, types.FloatText(v, float32Width)})
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, "coalesce"+testSuffix), []byte(fmt.Sprintf(coalesceDriver, raw)))
	runTests(t, tc, out)
}

// litSource is Float32 literals under `.N` and plain, and a Float sum at run time: the literal is the binary32 value, not the binary64 one.
const litSource = `/// Float32 literals in templates.
package a

/// A positive and a negative Float32 literal.
export fn lit32(n: Int) -> String { return "{Float32(0.1):.12}|{Float32(0.1)}|{Float32(-0.1):.9}|{n}" }

/// A Float sum known only at run time.
export fn sum(a: Float, b: Float) -> String { return "{a + b}|{a + b:.20}" }

emit ts { out: "@features/a/a.ts" }
`

// litDriver checks the two fns against the evaluator's text, given as %s.
const litDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { lit32, sum } from "./features/a/a.js";

test("a Float32 literal is binary32", () => {
  assert.equal(lit32(7), %s);
  assert.equal(sum(0.1, 0.2), %s);
});
`

// STDLIB.md §9.1, §9.5 step 1, CONFORMANCE.md §5 (CNF-03), §7.2, D-FPTEXT: a Float32 literal under `.N` is written from its binary32 value (`0.100000001490`), and a runtime Float sum keeps binary64 digits (`0.30000000000000004`).
func TestFloat32LiteralTemplates(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	root := t.TempDir()
	var paths []string
	for _, o := range buildWorld(t, []txtar.File{{Name: "a/a.canon", Data: []byte(litSource)}}).generate(t) {
		paths = append(paths, writeOutputs(t, root, []output{o})...)
	}
	strictCheck(t, tc, paths)
	out := compile(t, tc, root, paths...)
	f32 := &value.Float{V: float64(float32(0.1)), T: types.Float32Type}
	neg := &value.Float{V: -float64(float32(0.1)), T: types.Float32Type}
	lit := std.Format(f32, syntax.FormatSpec{Decimals: 12}) + "|" + types.FloatText(f32.V, float32Width) + "|" + std.Format(neg, syntax.FormatSpec{Decimals: 9}) + "|7"
	x, y := 0.1, 0.2
	s := x + y
	sumWant := types.FloatText(s, 64) + "|" + std.Format(&value.Float{V: s, T: types.FloatType}, syntax.FormatSpec{Decimals: 20})
	l, _ := json.Marshal(lit)
	w, _ := json.Marshal(sumWant)
	writeFile(t, filepath.Join(out, "lit"+testSuffix), []byte(fmt.Sprintf(litDriver, l, w)))
	runTests(t, tc, out)
}
