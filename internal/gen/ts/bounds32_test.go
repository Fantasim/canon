package tsgen_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	boundsCase     = "bounds32"
	boundsDriverIn = "bounds" + testSuffix
	boundsModule   = "features/a/a.ts"
)

// boundsForms are the return lines of the bounds32 fixture's fns: JavaScript's operator exactly where CONFORMANCE.md §4's bound rule proves int32 operands, the BigInt helper otherwise.
var boundsForms = map[string][]string{
	"$flagsLow":     {"return (bits & 255);"},                    // rule 3: a read of self, UInt16
	"$flagsWideLow": {"return canonBitAnd(wide, 255);"},          // rule 3: an Int read, none
	"and32":         {"return (a & b & c);"},                     // rule 2, one variadic form (DECISIONS 596)
	"or32":          {"return (a | b);"},                         // rule 2
	"xor32":         {"return (a ^ b);"},                         // rule 2
	"not32":         {"return (~a);"},                            // rule 2
	"notWord":       {"return canonBitNot(x);"},                  // UInt32 is past int32
	"shr31":         {"return (x >> n);"},                        // n in 0..31
	"shr32":         {"return canonShiftRight(x, n);"},           // n may be 32
	"shl24":         {"return (x << n);"},                        // rule 9: [−2^31, 127·2^24]
	"shl25":         {"return canonShiftLeft(x, n);"},            // rule 9: −2^32 is past int32
	"shlEdge":       {"return canonShiftLeft(x, n);"},            // rule 9: past int32
	"shl23":         {"return (x << 23);"},                       // rule 1 count, 255·2^23 < 2^31
	"shlByte24":     {"return canonShiftLeft(x, 24);"},           // 255·2^24 ≥ 2^31
	"pack":          {"return ((r << 16) | (g << 8) | b);"},      // rules 7 and 9 nested
	"field":         {"return ((x >> p) & 255);"},                // rules 2 (a..b as a..=b−1), 8
	"masked":        {"const m = (~x);", "return (m & 15);"},     // rule 4 over rule 7's bitNot
	"pick":          {"return (((k > 0) ? x : -1) ^ 3);"},        // rule 6: if hull
	"pickWide":      {"return canonBitXor((k > 0) ? x : w, 3);"}, // rule 6: a side none
	"orZero":        {"return ((x ?? 0) & 7);"},                  // rule 6: ?? hull
	"negated":       {"return (canonNeg(x) & 255);"},             // rule 5
	"openSide":      {"return canonBitAnd(x, 1);"},               // rule 2: an open side
	"wideAnd":       {"return canonBitAnd(a, b);"},               // one argument none
	"word":          {"return canonBitAnd(canonBitNot(x), 1);"},  // bitNot's bound [−2^32, −1]
	"$cellMask":     {"return canonBitAnd(c_mask, 3);"},          // rule 10: a structured parameter's read
	"varBound":      {"return canonBitAnd(v, 1);"},               // rule 10: a var
}

// fnBody is the text of the exported function name in module, "" when there is none.
func fnBody(module, name string) string {
	_, rest, found := strings.Cut(module, "\nexport function "+name+"(")
	if !found {
		return ""
	}
	body, _, _ := strings.Cut(rest, "\n}\n")
	return body
}

// checkForm checks that fn's body in module holds each of its boundsForms lines.
func checkForm(t *testing.T, module, fn string) {
	t.Helper()
	body := fnBody(module, fn)
	if body == "" {
		t.Errorf("no function %s", fn)
	}
	for _, line := range boundsForms[fn] {
		if !strings.Contains(body, line) {
			t.Errorf("%s: no %q in\n%s", fn, line, body)
		}
	}
}

// CONFORMANCE.md §4 (the Bit functions bullet), DECISIONS 538 (D-BITS-TS), ADR-0027 §9.1: each fn of the fixture writes JavaScript's `&`, `|`, `^`, `~`, `>>`, `<<` exactly where the bounds prove int32 operands, parenthesized, and the BigInt helper otherwise.
func TestBounds32Generated(t *testing.T) {
	for _, o := range rangeWorld(t, boundsCase).generate(t) {
		if o.Path != boundsModule {
			continue
		}
		for _, fn := range slices.Sorted(maps.Keys(boundsForms)) {
			checkForm(t, string(o.Content), fn)
		}
		return
	}
	t.Fatalf("no %s generated", boundsModule)
}

// The value grids of the run: the int32 edges, and each declared type's.
var (
	grid32     = []int64{math.MinInt32, math.MinInt32 + 1, -0x55555556, -2, -1, 0, 1, 0x55555555, math.MaxInt32 - 1, math.MaxInt32}
	gridI8     = []int64{-128, -127, -1, 0, 1, 126, 127}
	gridU8     = []int64{0, 1, 127, 128, 254, 255}
	gridU16    = []int64{0, 1, 255, 256, 32767, 32768, 65534, 65535}
	gridU32    = []int64{0, 1, math.MaxInt32, math.MaxInt32 + 1, 1<<32 - 2, 1<<32 - 1}
	gridWide   = []int64{-mathSafeMax, math.MinInt32 - 1, -1, 0, 1, math.MaxInt32 + 1, mathSafeMax}
	gridOpen   = []int64{0, 1, math.MaxInt32, math.MaxInt32 + 1, mathSafeMax}
	gridUnread = []int64{0}
)

// counts are 0..=n.
func counts(n int64) []int64 {
	var out []int64
	for i := int64(0); i <= n; i++ {
		out = append(out, i)
	}
	return out
}

// boundsRun is one fn of the fixture, the values of each argument, and STDLIB.md §2.5's result on int64.
type boundsRun struct {
	fn   string
	args [][]int64
	ref  func(a []int64) int64
}

// rows are every combination of the run's values, each with its reference result through canonInt (E8303 past ±(2^53 − 1)).
func (r boundsRun) rows() []mathRow {
	var rows []mathRow
	var walk func(prefix []int64)
	walk = func(prefix []int64) {
		if len(prefix) == len(r.args) {
			rows = append(rows, safeRow(r.fn, prefix, r.ref(prefix)))
			return
		}
		for _, v := range r.args[len(prefix)] {
			walk(append(slices.Clone(prefix), v))
		}
	}
	walk(nil)
	return rows
}

// boundsRuns are the fixture's fns over their grids: the JavaScript forms at the int32 edges, shifts by 31 and 32, and their helper twins.
func boundsRuns() []boundsRun {
	low := func(a []int64) int64 { return a[0] & 255 }
	and := func(a []int64) int64 { return a[0] & a[1] }
	not := func(a []int64) int64 { return ^a[0] }
	shl := func(a []int64) int64 { return a[0] << uint(a[1]) }
	shr := func(a []int64) int64 { return a[0] >> uint(a[1]) }
	return []boundsRun{
		{"$flagsLow", [][]int64{gridU16, gridUnread}, low},
		{"$flagsWideLow", [][]int64{gridWide, gridUnread}, low},
		{"and32", [][]int64{grid32, grid32, grid32}, func(a []int64) int64 { return a[0] & a[1] & a[2] }},
		{"or32", [][]int64{grid32, grid32}, func(a []int64) int64 { return a[0] | a[1] }},
		{"xor32", [][]int64{grid32, grid32}, func(a []int64) int64 { return a[0] ^ a[1] }},
		{"not32", [][]int64{grid32}, not},
		{"notWord", [][]int64{gridU32}, not},
		{"shr31", [][]int64{grid32, counts(31)}, shr},
		{"shr32", [][]int64{grid32, counts(32)}, shr},
		{"shl24", [][]int64{gridI8, counts(24), gridUnread}, shl},
		{"shl25", [][]int64{gridI8, counts(25), gridUnread}, shl},
		{"shlEdge", [][]int64{grid32, counts(31)}, shl},
		{"shl23", [][]int64{gridU8, gridUnread}, func(a []int64) int64 { return a[0] << 23 }},
		{"shlByte24", [][]int64{gridU8, gridUnread}, func(a []int64) int64 { return a[0] << 24 }},
		{"pack", [][]int64{gridU8, gridU8, gridU8}, func(a []int64) int64 { return a[0]<<16 | a[1]<<8 | a[2] }},
		{"field", [][]int64{grid32, counts(30)}, func(a []int64) int64 { return a[0] >> uint(a[1]) & 255 }},
		{"masked", [][]int64{gridU16, gridUnread}, func(a []int64) int64 { return ^a[0] & 15 }},
		{"pick", [][]int64{gridI8, gridI8, gridUnread}, func(a []int64) int64 {
			if a[0] > 0 {
				return a[1] ^ 3
			}
			return -1 ^ 3
		}},
		{"pickWide", [][]int64{{-1, 1}, gridI8, gridWide}, func(a []int64) int64 {
			if a[0] > 0 {
				return a[1] ^ 3
			}
			return a[2] ^ 3
		}},
		{"orZero", [][]int64{gridI8, gridUnread}, func(a []int64) int64 { return a[0] & 7 }},
		{"negated", [][]int64{gridI8, gridUnread}, func(a []int64) int64 { return -a[0] & 255 }},
		{"openSide", [][]int64{gridOpen}, func(a []int64) int64 { return a[0] & 1 }},
		{"wideAnd", [][]int64{gridWide, grid32}, and},
		{"word", [][]int64{gridU32}, func(a []int64) int64 { return ^a[0] & 1 }},
		{"$cellMask", [][]int64{gridU8}, func(a []int64) int64 { return a[0] & 3 }},
		{"varBound", [][]int64{gridI8, gridUnread}, func(a []int64) int64 { return a[0] & 1 }},
	}
}

// boundsDriver calls each fn of the generated module as a host does and compares each call with the reference; %s is the rows.
const boundsDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import * as m from "./features/a/a.js";

const rows = %s;

test("JavaScript's bit operators and the BigInt helpers give the int64 values and codes", () => {
  for (const row of rows) {
    let got, code = "";
    try {
      got = m[row.fn](...row.args);
    } catch (e) {
      if (!(e instanceof m.CanonEvalError)) throw e;
      code = e.code;
    }
    const what = row.fn + "(" + row.args.join(", ") + ")";
    assert.equal(code, row.code, what);
    if (code === "") assert.ok(Object.is(got, row.want), what + " = " + got + ", want " + row.want);
  }
});
test("a none coalesced", () => {
  assert.ok(Object.is(m.orZero(null, 0), 0));
});
`

// CONFORMANCE.md §4 (the Bit functions bullet), DECISIONS 538 (D-BITS-TS), STDLIB.md §2.5: the bounds32 module type-checks with both compilers, strict; its conformance file (the evaluator's vectors) passes; and every fn, JavaScript form or BigInt helper, gives under node the int64 result at the int32 edges, shifts by 31 and 32 included.
func TestBounds32Run(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	root := t.TempDir()
	paths := writeOutputs(t, root, rangeWorld(t, boundsCase).generate(t))
	strictCheck(t, tc, paths)
	out := compile(t, tc, root, paths...)
	var rows []mathRow
	for _, r := range boundsRuns() {
		rows = append(rows, r.rows()...)
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, boundsDriverIn), []byte(fmt.Sprintf(boundsDriver, raw)))
	runTests(t, tc, out)
}
