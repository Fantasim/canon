package tsgen_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// entryDriver calls every fn of the Float32 fixture that takes a Float32, and every method that reads one, twice: with numbers that are no binary32 value, and with their Math.fround. h is a host number for a Float32 parameter, f a Float, i an Int, t true, e the enum member low.
// {{refused}} is the code of a refused range.
const entryDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import * as m from "./features/a/a.js";

const hosts = Array.from({ length: 300 }, (_, i) => Math.sin(i + 1) * 10 ** ((i % 9) - 4)).concat([0.1, 0.3, 1 / 3, 16777217.1, 1e-8]);
const fns = {
  add32: "hh", sub32: "hh", mul32: "hh", div32: "hh", mixed: "hf", mixedFirst: "fh", withLit: "h", withInt: "h",
  withLitArith: "h", cmp: "hh", cmpMixed: "hf", neg32: "h", abs32: "h", min32: "hh", max32: "hh", clamp32: "hhh",
  minLit: "hf", widen: "h", retFloat: "h", lets: "hf", compound: "hf", accum: "hi", pickIf: "thf", pickIf32: "thf", pickMatch: "ehf",
  square: "h", refined: "h", id32: "h", tenth: "h", below: "h",
};
const methods = ["pairSame", "pairWidenOpt", "pairRoundOpt", "pairLit", "pairSum"];

const outcome = (f, args) => {
  assert.equal(typeof f, "function");
  try {
    return { v: f(...args), c: "" };
  } catch (e) {
    return { v: 0, c: e.code };
  }
};
const same = (got, want, what) => assert.ok(Object.is(got.v, want.v) && got.c === want.c, what + ": " + JSON.stringify(got) + " is not " + JSON.stringify(want));
const arg = { h: (r, h) => r(h), f: () => 0.5, i: () => 3, t: () => true, e: () => "low" };

const place = [(i, p) => hosts[(i + p * 7) % hosts.length], (i, p) => (p % 2 === 0 ? hosts[i] : Math.fround(hosts[i])), (i, p) => (p % 2 === 1 ? hosts[i] : Math.fround(hosts[i]))];
for (const [name, kinds] of Object.entries(fns)) {
  test(name + ": a Float32 parameter is rounded on entry", () => {
    for (const at of place) {
      for (let i = 0; i < hosts.length; i++) {
        const call = (r) => outcome(m[name], [...kinds].map((k, p) => arg[k](r, at(i, p))));
        same(call((x) => x), call(Math.fround), name + "(" + hosts[i] + ")");
      }
    }
  });
}
// a host number just beyond a bound that rounds onto it is inside the range (rounded before the check, DECISIONS 588)
test("a range is checked on the rounded number", () => {
  assert.equal(m.tenth(0.100000004), Math.fround(0.1));
  assert.equal(m.below(0.999999965), 2 * Math.fround(0.999999965));
  assert.throws(() => m.below(0.999999975), (e) => e.code === "{{refused}}");
});
for (const name of methods) {
  test(name + ": a Float32 field and parameter are rounded on entry", () => {
    for (const h of hosts) {
      for (const [i, oa] of [null, null, null, null, null, null, null, null, ...hosts.slice(0, 40)].entries()) {
        const k = hosts[(hosts.indexOf(h) + i * 5) % hosts.length];
        const call = (r) => outcome(m[name], [{ a: r(h), b: 2, oa: oa === null ? null : r(oa), ob: null }, r(k)]);
        const host = outcome(m[name], [{ a: h, b: 2, oa, ob: null }, k]);
        same(host, call(Math.fround), name + "(" + h + ", " + oa + ")");
      }
    }
  });
}
`

// DECISIONS 588: every Float32 parameter of a package fn, and every Float32 field and parameter of a method, is rounded to binary32 on entry: a call with a host number gives the outcome (value or error code) of the call with its binary32 value, for every fn of the fixture.
func TestFloat32EntryRoundsEveryParameter(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	files := float32Output(t)
	out := compile(t, tc, files.root, files.paths...)
	driver := strings.ReplaceAll(entryDriver, "{{refused}}", string(diag.E3204.Def().Code))
	writeFile(t, filepath.Join(out, "entry"+testSuffix), []byte(driver))
	runTests(t, tc, out)
}
