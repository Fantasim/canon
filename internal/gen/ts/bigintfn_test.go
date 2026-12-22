package tsgen_test

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// bigintFnSrc holds a stored method and a translated package fn, each annotated where its slot says.
const bigintFnSrc = `/// Bigint fns.
package a

/// A wallet.
record Wallet {
  /// Its balance.
  balance: Int

  /// Doubled.
  %s
  export fn twice(self) -> Int { return balance * 2 }
}

/// Adds one.
%s
export fn inc(x: Int) -> Int { return x + 1 }

test "w" {
  let w: Wallet = { balance: 1 }
  expect inc(w.balance) == 2
}

emit ts { out: "@features/a/a.ts" }
`

// CODEGEN.md §4.1, §5.10 (DECISIONS 540 (D-TSBIGFN), 581): a ts emit of a package holding an export fn with @ts(bigint), a package fn or a method, translated or stored, writes its bigint form: the translated fn takes and returns bigints and computes through the …Big helpers, the stored method's property is a bigint; without the annotation the same package writes numbers.
func TestBigintFnWritten(t *testing.T) {
	const big = "@ts(bigint)"
	cases := []bigintCase{
		{"translated package fn", "", big, []string{"export function inc(x: bigint): bigint {", "x = canonCheckIntBig(x);", "return canonAddBig(x, 1n);", "readonly twice: number;"}},
		{"stored method", big, "", []string{"export function inc(x: number): number {", "return canonAdd(x, 1);", "readonly twice: bigint;"}},
		{"plain", "", "", []string{"export function inc(x: number): number {", "readonly twice: number;"}},
	}
	for _, c := range cases {
		src := fmt.Sprintf(bigintFnSrc, c.method, c.fn)
		w := buildWorld(t, []txtar.File{{Name: "a/a.canon", Data: []byte(src)}})
		if all, n := w.findings(t); n > 0 {
			t.Fatalf("%s: %v", c.name, all)
		}
		for _, p := range w.pkgs {
			for _, e := range p.Emits {
				checkWritten(t, c, w, p, e)
			}
		}
	}
}

// bigintCase annotates the method, the package fn or neither; want are lines of the module.
type bigintCase struct {
	name, method, fn string
	want             []string
}

// checkWritten generates e of p and requires each wanted line in its module.
func checkWritten(t *testing.T, c bigintCase, w *world, p *ir.Package, e *ir.Emit) {
	t.Helper()
	files, err := tsgen.Generate(ir.CopyOf(w.proj, p, e), e)
	if err != nil || len(files) == 0 {
		t.Fatalf("%s: %d files, error %v", c.name, len(files), err)
	}
	module := string(files[0].Content)
	for _, line := range c.want {
		if !strings.Contains(module, line) {
			t.Errorf("%s: no %q in\n%s", c.name, line, module)
		}
	}
}

// f32Row is one argument of the generated f32 and the binary32 it must give, as a decimal string and a number.
type f32Row struct {
	X    string  `json:"x"`
	Want float64 `json:"want"`
}

// f32Exact is the binary32 nearest x, ties to even, rounded once from the exact integer: math/big's, independent of the host's conversion.
func f32Exact(x int64) float64 {
	f, _ := new(big.Float).SetInt64(x).Float32()
	return float64(f)
}

// f32Values are the integers where rounding through the nearest double first differs or could: 2^60+2^36+1, ±(2^53+2^29+1), every power of two, and at each top bit 24..62 the tie between two binary32 values, below and above it by one, an odd tie, and the same with a sticky bit past 53 bits; the Int edges; each negated.
func f32Values() []int64 {
	vals := []int64{0, 1, 1<<60 + 1<<36 + 1, 1<<53 + 1<<29 + 1, math.MaxInt64, math.MinInt64, math.MinInt64 + 1}
	for p := 0; p < 63; p++ {
		vals = append(vals, int64(1)<<p)
	}
	for p := 24; p < 63; p++ {
		tie := int64(1)<<p + int64(1)<<(p-24)
		odd := tie + int64(1)<<(p-23)
		vals = append(vals, tie, tie-1, tie+1, odd, odd-1, odd+1)
	}
	n := len(vals)
	for _, v := range vals[:n] {
		if v != math.MinInt64 {
			vals = append(vals, -v)
		}
	}
	return vals
}

// f32Driver calls the generated f32 on each row and requires the reference binary32 bit for bit.
const f32Driver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { f32 } from "./features/a/a.js";

const rows = %s;

test("Float32 of a bigint is rounded once (canonF32OfBig)", () => {
  for (const row of rows) {
    const got = f32(BigInt(row.x));
    assert.ok(Object.is(got, row.want), "f32(" + row.x + ") = " + got + ", want " + row.want);
  }
});
`

// CONFORMANCE.md §3 (Float32(i): the nearest binary32, ties to even, rounded once), DECISIONS 540 (D-TSBIGFN), 320: Float32 of an Int in a @ts(bigint) fn goes through canonF32OfBig, never Math.fround(Number(i)), which rounds twice past 2^53; the module type-checks with both compilers, its conformance file passes the evaluator's vectors (ties past 2^53 among them), and every tie, sticky bit and edge gives under node what math/big's single rounding gives.
func TestBigintFloat32Runs(t *testing.T) {
	t.Parallel()
	outs := rangeWorld(t, "bigint_f32").generate(t)
	for _, o := range outs {
		if strings.HasSuffix(o.Path, "a.ts") && !strings.Contains(string(o.Content), "return canonF32OfBig(x);") {
			t.Errorf("%s: Float32(x) is not canonF32OfBig(x)", o.Path)
		}
	}
	var rows []f32Row
	for _, v := range f32Values() {
		rows = append(rows, f32Row{X: strconv.FormatInt(v, 10), Want: f32Exact(v)})
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	tc := tsc.Find(t)
	root := t.TempDir()
	paths := writeOutputs(t, root, outs)
	strictCheck(t, tc, paths)
	out := compile(t, tc, root, paths...)
	writeFile(t, filepath.Join(out, "f32"+testSuffix), []byte(fmt.Sprintf(f32Driver, raw)))
	runTests(t, tc, out)
}
