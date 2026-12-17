import { test } from "node:test";
import * as assert from "node:assert/strict";
import { decodeLookups } from "./features/a/a.js";

// CODEGEN.md §8.1, DECISIONS 631: an enum member, or a member by its code, is found in constant time. The package
// (enumindex_test.go) has `enum Big { m0, …, m39999 }`, `enum Coded @codes(UInt16) @json(codes) { c0 = 1, …,
// c39999 = 40000 }`, the small coded `enum Odd`, and `record Lookups`, whose fields are counts: {Big: Int}, coded:
// [Coded] and odd: [Odd]. A search of the members
// list costs about 800 M comparisons per decode here, some 30 s; a lookup in constant time, milliseconds.
const n = 40000;
const boundMs = 2000;

/** The milliseconds decodeLookups takes on json, and its result. */
function timed(json) {
  const start = performance.now();
  const v = decodeLookups(json);
  return [performance.now() - start, v];
}

test("a map of 40,000 keys over a 40,000-member enum decodes in under 2 s", () => {
  const counts = {};
  for (let i = 0; i < n; i++) counts["m" + i] = i;
  const [ms, v] = timed({ counts });
  assert.equal(v.counts.size, n);
  assert.equal(v.counts.get("m0"), 0);
  assert.equal(v.counts.get("m39999"), 39999);
  assert.ok(ms < boundMs, "decoding took " + Math.round(ms) + " ms");
});

test("a list of 40,000 codes of a 40,000-member coded enum decodes in under 2 s", () => {
  const coded = [];
  for (let i = 0; i < n; i++) coded.push(i + 1);
  const [ms, v] = timed({ coded });
  assert.equal(v.coded.length, n);
  assert.equal(v.coded[0], "c0");
  assert.equal(v.coded[n - 1], "c39999");
  assert.ok(ms < boundMs, "decoding took " + Math.round(ms) + " ms");
});

test("an unknown member or code is refused with its wire, as before (CODEGEN.md §5.13)", () => {
  assert.throws(() => decodeLookups({ counts: { nope: 1 } }), /^Error: Lookups: \$\.counts\.nope: unknown value nope$/);
  assert.throws(() => decodeLookups({ counts: { toString: 1 } }), /^Error: Lookups: \$\.counts\.toString: unknown value toString$/);
  assert.throws(() => decodeLookups({ counts: { m1: 1, M2: 2 } }), /^Error: Lookups: \$\.counts\.M2: unknown value M2$/);
  assert.throws(() => decodeLookups({ coded: [0] }), /^Error: Lookups: \$\.coded\[0\]: unknown value 0$/);
  assert.throws(() => decodeLookups({ coded: [1, 40001] }), /^Error: Lookups: \$\.coded\[1\]: unknown value 40001$/);
  assert.throws(() => decodeLookups({ coded: ["1"] }), /^Error: Lookups: \$\.coded\[0\]: expected an integer$/);
  assert.equal(decodeLookups({ counts: { m7: 3 } }).counts.get("m7"), 3);
  assert.equal(decodeLookups({ coded: [8] }).coded[0], "c7");
});

test("a code reads by value on the coded side: -0 is the code 0", () => {
  assert.deepEqual(decodeLookups({ odd: [-0, 0] }).odd, ["zero", "zero"]);
  assert.throws(() => decodeLookups({ coded: [-0] }), /^Error: Lookups: \$\.coded\[0\]: unknown value 0$/);
});

test("members named like Object.prototype's are found by their codes, and no other code finds one", () => {
  assert.deepEqual(decodeLookups({ odd: [1, 2, 3, 1] }).odd, ["constructor", "toString", "__proto__", "constructor"]);
  assert.throws(() => decodeLookups({ odd: [4] }), /^Error: Lookups: \$\.odd\[0\]: unknown value 4$/);
  assert.throws(() => decodeLookups({ odd: ["constructor"] }), /^Error: Lookups: \$\.odd\[0\]: expected an integer$/);
});
