import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as a from "./nestref_data/features/nrd/nrd.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./nestref_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

// a ref keyed by a ref reads as its chain's leaf: an enum's member, a @json(codes) enum's code, a string, an integer, a table id (DECISIONS 456, WIRE.md §5.8, §5.9).
const chains = [
  { name: "ew", open: a.openHew, tables: [a.openEw1, a.openEw2, a.openEw3], key: "z2" },
  { name: "ec", open: a.openHec, tables: [a.openEc1, a.openEc2, a.openEc3], key: "alpha" },
  { name: "st", open: a.openHst, tables: [a.openSt1, a.openSt2, a.openSt3], key: "q" },
  { name: "in", open: a.openHin, tables: [a.openIn1, a.openIn2, a.openIn3], key: 20 },
  { name: "tb", open: a.openHtb, tables: [a.openTb1, a.openTb2, a.openTb3], key: "sword" },
];

for (const c of chains) {
  test(`${c.name}: the file's own leaf wire loads (DECISIONS 456)`, () => {
    const h = c.open(bytes("h" + c.name + ".cbin"));
    const key = c.key;
    assert.equal(h.f2, key);
    assert.equal(h.f3, key);
    assert.deepEqual([...h.fm.keys()], [key]);
    const [one, two, three] = c.tables.map((p, i) => p(bytes(c.name + (i + 1) + ".cbin")));
    for (const t of [one, two, three]) {
      assert.equal(t.length, 2);
    }
    assert.notEqual(two.find(h.f2), null);
    assert.notEqual(three.find(h.f3), null);
    assert.notEqual(three.find(h.fl[0]), null);
    assert.equal(three.find(h.ev).shape, "count");
    assert.equal(two.find(h.ev2).shape, "place");
    assert.deepEqual({ ...h.param }, { branch: "count", value: 3 });
    assert.deepEqual({ ...h.param2 }, { branch: "place", value: "x" });
  });
}

test("a ref chain's file is checked whole: a changed byte is refused (WIRE.md §5.8, BINARY.md §6.1)", () => {
  assert.throws(() => a.openHew(flip(bytes("hew.cbin"))), /^Error: hew\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
