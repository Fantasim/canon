package tsgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	float32Case    = "float32"
	conformanceEnd = "\n});"
	testOpen       = "test(\""
	testNameEnd    = " conformance\""
)

// float32Codes write the codes a vector holds: E4104 for an operation that is not finite at its width or a Float32(f) beyond binary32, E3202 for a Float rounded beyond binary32, E3204 for a refinement, E8303 for an integer outside TypeScript's safe range.
var float32Codes = strings.NewReplacer("@NOTFINITE@", string(diag.E4104.Def().Code), "@OVERFLOW@", string(diag.E3202.Def().Code), "@RANGE@", string(diag.E3204.Def().Code), "@SAFE@", string(diag.E8303.Def().Code))

// float32Row is a row the conformance file of testdata/ts/float32.txtar holds in the vectors of fn: the evaluator's value or code.
type float32Row struct{ rule, fn, row string }

// float32Rows are the evaluator's vectors the generated code must reproduce: binary32 overflow is E4104, a Float rounded at a store, return or branch is E3202, a refinement is a binary32 bound (E3204), and the rest are values (DECISIONS 534 (D-F32ARITH), 535 (D-F32BOUND), CONFORMANCE.md §3, §4, §5).
var float32Rows = []float32Row{
	{"DECISIONS 534 (R8)", "mul32", `[3.0000000054977558e+38, 3.0000000054977558e+38, 0, "@NOTFINITE@"]`},
	{"DECISIONS 534 (R8)", "mul32", `[-3.4028234663852886e+38, 0, -0, ""]`},
	{"DECISIONS 534 (R8)", "round32", `[1e+39, 0, "@NOTFINITE@"]`},
	{"DECISIONS 534 (R5)", "round32", `[3.4028235e+38, 3.4028234663852886e+38, ""]`},
	{"DECISIONS 534 (R8)", "retF32", `[1e+39, 0, "@OVERFLOW@"]`},
	{"DECISIONS 534 (R8)", "pickIf32", `[false, 1, 1e+39, 0, "@OVERFLOW@"]`},
	{"DECISIONS 534 (R8)", "caller", `[-1e+300, 0, "@OVERFLOW@"]`},
	{"DECISIONS 534 (R5)", "fromInt", `[1, 16777216, ""]`},
	{"DECISIONS 534 (R5)", "fromInt", `[2, 16777218, ""]`},
	{"DECISIONS 534 (R5, CONFORMANCE.md §4)", "fromBig", `[2, 0, "@SAFE@"]`},
	{"DECISIONS 534 (R5)", "halfway", `[0, 1, ""]`},
	{"DECISIONS 534 (R5)", "halfway", `[1.1920928955078125e-7, 1.000000238418579, ""]`},
	{"DECISIONS 535 (R10)", "refined", `[0.10000000149011612, 0, "@RANGE@"]`},
	{"DECISIONS 535 (R10)", "refined", `[0.0625, 0.1875, ""]`},
	{"DECISIONS 535 (R10)", "below", `[0.9999999403953552, 1.9999998807907104, ""]`},
	{"DECISIONS 535 (R10)", "below", `[1, 0, "@RANGE@"]`},
	{"DECISIONS 534 (R9)", "neg32", `[0, -0, ""]`},
	{"DECISIONS 534 (R9)", "neg32", `[-0, 0, ""]`},
}

// float32Code is a line the generated module holds, by the rule that writes it.
type float32Code struct{ rule, line string }

// float32Lines are the generated forms of the IR's Convert and BuiltinFloat32 and of one binary32 operation (DECISIONS 534 (D-F32ARITH), CONFORMANCE.md §3).
var float32Lines = []float32Code{
	{"DECISIONS 534 (R2): two Float32 are one binary32 operation", "return canonFround(a + b);"},
	{"DECISIONS 534 (R2): a Float32 with a Float widens, nothing in TypeScript", "return canonF(canonF(a + f) - canonF(canonF(f * a) / canonF(f + a)));"},
	{"DECISIONS 534 (R3): a literal takes the binary32 value", "return canonFround(canonFround(a + 0.10000000149011612) + canonFround(0.10000000149011612 - a));"},
	{"DECISIONS 534 (R3): literal arithmetic is binary32", "return canonFround(a * canonFround(1 / 3));"},
	{"DECISIONS 534 (R7): comparisons are native", "if ((a as number) === 0.10000000149011612) {"},
	{"DECISIONS 534 (R5): Float32(n) rounds once", "return Math.fround(canonAdd(n, 16777216));"},
	{"DECISIONS 534 (R5): Float32(f) fails beyond binary32", "return canonFround(f);"},
	{"DECISIONS 534 (R5): a Float returned as a Float32 rounds", "return canonF32(f);"},
	{"DECISIONS 534 (R5): a typed let rounds", "const y = canonF32(f);"},
	{"DECISIONS 534 (R5): a compound assignment rounds once", "x = canonF32(canonF(x + f));"},
	{"DECISIONS 534 (R5): a branch rounds", "return canonF32(f);"},
	{"DECISIONS 534 (R5): an argument rounds", "return canonF(square(canonF32(f)) + f);"},
	{"DECISIONS 534 (R5): a widening under ?? is the read", "return canonF((oa ?? canonF32(b)) + k);"},
	{"DECISIONS 534 (R5): a rounding under ?? converts the present value only", "const r = (ob === null ? null : canonF32(ob)) ?? a;"},
	{"DECISIONS 535 (R10): a store checks the range of a value already at its width", "return canonCheckRange(canonFround(x * 3), 0, 0.25);"},
	{"DECISIONS 535 (R10): an exclusive Float32 bound is the binary32 below it", "x = canonCheckRange(x, -1.7976931348623157e+308, 0.9999999403953552);"},
}

// float32Files are the generated module and conformance file of the fixture, the directory written and every path.
type float32Files struct {
	module, conformance, root string
	paths                     []string
}

// float32Output is the generated module and the conformance file of the fixture.
func float32Output(t *testing.T) float32Files {
	t.Helper()
	f := float32Files{root: t.TempDir()}
	f.paths = writeOutputs(t, f.root, rangeWorld(t, float32Case).generate(t))
	for _, p := range f.paths {
		if strings.HasSuffix(p, ".conformance.test.ts") {
			f.conformance = readFile(t, p)
		} else {
			f.module = readFile(t, p)
		}
	}
	return f
}

// vectorsOf is the table of vectors of fn in the conformance file.
func vectorsOf(conformance, fn string) string {
	_, rest, ok := strings.Cut(conformance, testOpen+fn+testNameEnd)
	if !ok {
		return ""
	}
	table, _, _ := strings.Cut(rest, conformanceEnd)
	return table
}

// DECISIONS 534 (D-F32ARITH), 535 (D-F32BOUND), CONFORMANCE.md §3: the fixture's generated code holds the binary32 forms of each operation and conversion, and its vectors (the evaluator's) hold the values and the codes each rule names.
func TestFloat32Generated(t *testing.T) {
	out := float32Output(t)
	module, conformance := out.module, out.conformance
	for _, c := range float32Lines {
		if !strings.Contains(module, c.line) {
			t.Errorf("%s: no %q", c.rule, c.line)
		}
	}
	for _, r := range float32Rows {
		if !strings.Contains(vectorsOf(conformance, r.fn), float32Codes.Replace(r.row)) {
			t.Errorf("%s: %s has no vector %s", r.rule, r.fn, r.row)
		}
	}
}

// DECISIONS 534 (D-F32ARITH), 535 (D-F32BOUND), CONFORMANCE.md §3, §4: the fixture type-checks with both compilers, strict, and its calls give under node the values and codes the evaluator gives: every operator on Float32 and Float, the six comparisons, unary minus, abs, min, max, clamp, Float32(n) and Float32(f), Float(x), each width conversion, refinements, subnormals, -0.0, the extremes and a loop accumulator.
func TestFloat32Runs(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	out := float32Output(t)
	strictCheck(t, tc, out.paths)
	runTests(t, tc, compile(t, tc, out.root, out.paths...))
}

// directDriver calls the generated module as a host does, with numbers that are no binary32 value; %[1]s is E4104 and %[2]s E3204.
const directDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { CanonEvalError, id32, tenth, pairSame } from "./features/a/a.js";

const code = (c) => (e) => e instanceof CanonEvalError && e.code === c;

test("a Float32 parameter is rounded on entry", () => {
  assert.ok(Object.is(id32(0.1), Math.fround(0.1)));
  assert.ok(Object.is(id32(-0), -0));
});
test("a number beyond binary32 is not finite", () => {
  assert.throws(() => id32(1e39), code("%[1]s"));
  assert.throws(() => id32(NaN), code("%[1]s"));
});
test("the range is checked after the rounding", () => {
  assert.ok(Object.is(tenth(0.1), Math.fround(0.1)));
  assert.throws(() => tenth(0.1000001), code("%[2]s"));
});
test("a method's parameter and a read of self are rounded", () => {
  const self = { a: 0.1, b: 2, oa: null, ob: null };
  assert.ok(Object.is(pairSame(self, 0), Math.fround(0.1)));
  assert.ok(Object.is(pairSame({ ...self, a: 0.5 }, 0.1), Math.fround(0.5 + Math.fround(0.1))));
});
`

// DECISIONS 588: TypeScript has one number type, so a host can pass 0.1 to a Float32 parameter; a package fn, a method and a read of self round it to binary32 on entry (E4104 when not finite), before the parameter's range is checked.
func TestFloat32EntryRounds(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	files := float32Output(t)
	out := compile(t, tc, files.root, files.paths...)
	driver := fmt.Sprintf(directDriver, diag.E4104.Def().Code, diag.E3204.Def().Code)
	writeFile(t, filepath.Join(out, "direct"+testSuffix), []byte(driver))
	runTests(t, tc, out)
}
