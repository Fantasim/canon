package tsgen_test

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	mathCase     = "math"
	mathSafeMax  = 1<<53 - 1
	mathDriverIn = "direct" + testSuffix
)

// The codes a row holds: E4104 for a result that is not finite, E8303 for an integer beyond the safe range, E4109 for a shift count outside 0..63.
var (
	codeFloat = string(diag.E4104.Def().Code)
	codeSafe  = string(diag.E8303.Def().Code)
	codeShift = string(diag.E4109.Def().Code)
)

// mathRow is one call of the generated module and what the Go reference (STDLIB.md §2.2's steps, written with float64(a * b), STDLIB.md §2.5's bits on int64) gives: a value or a code.
type mathRow struct {
	Fn   string    `json:"fn"`
	Args []float64 `json:"args"`
	Want float64   `json:"want"`
	Code string    `json:"code"`
}

// powRef is STDLIB.md §2.2's right-to-left powering, D-POWINT.
func powRef(x float64, n int64) (float64, string) {
	m := uint64(n)
	if n < 0 {
		m = -m
	}
	r, b := 1.0, x
	for m != 0 {
		if m&1 == 1 {
			r = float64(r * b)
		}
		m >>= 1
		if m != 0 {
			b = float64(b * b)
		}
	}
	if n < 0 {
		r = 1 / r
	}
	if math.IsInf(r, 0) || math.IsNaN(r) {
		return 0, codeFloat
	}
	return r, ""
}

// safeRow is an Int result as the TypeScript number a host holds: E8303 beyond the safe range (CONFORMANCE.md §4).
func safeRow(fn string, args []int64, v int64) mathRow {
	row := mathRow{Fn: fn}
	for _, a := range args {
		row.Args = append(row.Args, float64(a))
	}
	if v > mathSafeMax || v < -mathSafeMax {
		row.Code = codeSafe
		return row
	}
	row.Want = float64(v)
	return row
}

// mathRows are the edge values STDLIB.md §2.2 and §2.5 name: pow with y = 0, negative, large, a subnormal on the way; sqrt of -0.0 and a negative; shift counts 0, 31, 32, 63, 64 and negative; bitNot of 0 and -1.
func mathRows() []mathRow {
	var rows []mathRow
	for _, x := range []float64{2, 1.1, 0.5, -0.002982215265734935, 1e200, 1e-200, 5e-324, math.Copysign(0, -1), 0, 1.0000001, -1, math.MaxFloat64} {
		for _, n := range []int64{0, 1, -1, 2, 3, -2, 10, 100, -122, 1023, -1074, 2000, 1 << 40, mathSafeMax, -mathSafeMax} {
			want, code := powRef(x, n)
			rows = append(rows, mathRow{Fn: "power", Args: []float64{x, float64(n)}, Want: want, Code: code})
		}
	}
	for _, x := range []float64{0, math.Copysign(0, -1), 0.5, 2, 1e300, math.MaxFloat64, 5e-324, -1, -1e-300, -5e-324} {
		row := mathRow{Fn: "root", Args: []float64{x}, Want: math.Sqrt(x)}
		if x < 0 {
			row.Want, row.Code = 0, codeFloat
		}
		rows = append(rows, row)
	}
	rows = append(rows, mathRow{Fn: "root32", Args: []float64{2}, Want: float64(float32(math.Sqrt(2)))})
	rows = append(rows, mathRow{Fn: "root32", Args: []float64{-1}, Code: codeFloat})
	return append(rows, bitRows()...)
}

// bitRows are the bit functions over the values around the 32-bit, 53-bit and sign edges, through int64 (STDLIB.md §2.5).
func bitRows() []mathRow {
	values := []int64{0, 1, -1, 2, 1 << 31, -(1 << 31), 1<<32 - 1, 0x15555555555555, mathSafeMax, -mathSafeMax}
	counts := []int64{0, 1, 31, 32, 52, 53, 62, 63, 64, -1, 100}
	var rows []mathRow
	for _, a := range values {
		rows = append(rows, safeRow("notOf", []int64{a}, ^a))
		for _, b := range values {
			rows = append(rows, safeRow("andOf", []int64{a, b}, a&b))
			rows = append(rows, foldedRow("orOf", a, b, 1<<20, func(x, y int64) int64 { return x | y }))
			rows = append(rows, foldedRow("xorOf", a, b, -1, func(x, y int64) int64 { return x ^ y }))
		}
		for _, n := range counts {
			rows = append(rows, shiftRow("shl", a, n), shiftRow("shr", a, n))
		}
	}
	return rows
}

// foldedRow is a three-argument bit function: one helper call reduces in BigInt and checks the final result once (DECISIONS 596), so an unsafe intermediate is no error when the final value is safe.
func foldedRow(fn string, a, b, c int64, op func(x, y int64) int64) mathRow {
	return safeRow(fn, []int64{a, b, c}, op(op(a, b), c))
}

// shiftRow is a shift: E4109 first for a count outside 0..63, then the 64-bit result, arithmetic on the right, checked by canonInt.
func shiftRow(fn string, a, n int64) mathRow {
	if n < 0 || n > 63 {
		return mathRow{Fn: fn, Args: []float64{float64(a), float64(n)}, Code: codeShift}
	}
	if fn == "shl" {
		return safeRow(fn, []int64{a, n}, a<<uint(n))
	}
	return safeRow(fn, []int64{a, n}, a>>uint(n))
}

// mathDriver calls the generated module as a host does and compares each call with the reference; %s is the rows.
const mathDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { CanonEvalError, root, root32, power, cube, andOf, orOf, xorOf, notOf, shl, shr } from "./features/a/a.js";

const fns = { root, root32, power, andOf, orOf, xorOf, notOf, shl, shr };
const rows = %s;

test("sqrt, pow and the bit functions give the reference values and codes", () => {
  for (const row of rows) {
    let got, code = "";
    try {
      got = fns[row.fn](...row.args);
    } catch (e) {
      if (!(e instanceof CanonEvalError)) throw e;
      code = e.code;
    }
    const what = row.fn + "(" + row.args.join(", ") + ")";
    assert.equal(code, row.code, what);
    if (code === "") assert.ok(Object.is(got, row.want), what + " = " + got + ", want " + row.want);
  }
});
test("a literal exponent", () => {
  assert.equal(cube(3), 27);
  assert.equal(cube(-2), -8);
});
`

// STDLIB.md §2.2 (D-POWINT: right-to-left powering, never Math.pow; sqrt), §2.5 (D-BITS, D-BITS-TS: BigInt helpers, E4109 before the result, E8303 for an unsafe result, checked once on a variadic call, DECISIONS 596), CODEGEN.md §8.2: the module type-checks with both compilers, strict, its conformance file passes, and every edge value gives under node what the Go reference gives.
func TestMathBuiltinsRun(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	root := t.TempDir()
	paths := writeOutputs(t, root, rangeWorld(t, mathCase).generate(t))
	strictCheck(t, tc, paths)
	out := compile(t, tc, root, paths...)
	raw, err := json.Marshal(mathRows())
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, mathDriverIn), []byte(fmt.Sprintf(mathDriver, raw)))
	runTests(t, tc, out)
}

// STDLIB.md §2.2, D-POWINT, DECISIONS 596: the module never writes Math.pow or ** for pow, and the bit functions are helpers (and, or and xor one call over all their arguments), never JavaScript's operators (CONFORMANCE.md §4: the bound rule is TS-BOUNDS32's).
func TestMathBuiltinsGenerated(t *testing.T) {
	for _, o := range rangeWorld(t, mathCase).generate(t) {
		if strings.HasSuffix(o.Path, ".conformance.test.ts") {
			continue
		}
		module := string(o.Content)
		_, fns, found := strings.Cut(module, "\n/** The square root. */\nexport function")
		if !found {
			t.Fatal("the module has no root fn")
		}
		for _, bad := range []string{"Math.pow", " ** ", " & ", " | ", " ^ ", "~"} {
			if strings.Contains(fns, bad) {
				t.Errorf("the fns use %q", bad)
			}
		}
		for _, want := range []string{"return canonSqrt(x);", "return Math.fround(canonSqrt(x));", "return canonPow(x, n);", "return canonBitOr(a, b, c);", "return canonBitXor(a, b, c);", "return canonBitNot(a);", "return canonShiftLeft(a, n);", "return canonShiftRight(a, n);"} {
			if !strings.Contains(module, want) {
				t.Errorf("no %q", want)
			}
		}
	}
}
