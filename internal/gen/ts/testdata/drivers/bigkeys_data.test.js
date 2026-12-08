import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openRs } from "./bigkeys_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./bigkeys_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("open reads bigint refs and keys past 2^53 exactly, as baked writes them (DECISIONS 278)", () => {
  const rs = openRs(bytes("rs.cbin"));
  const a = rs.find(9007199254740993n);
  assert.equal(a.n, 9007199254740993n);
  assert.equal(a.next, 9007199254740993n);
  assert.equal(rs.find(a.next), a);
  assert.equal(rs.find(rs.find(1n).next), a);
  assert.deepEqual([...a.m], [[9007199254740995n, 1n]]);
  assert.deepEqual([...a.l], [9007199254740997n]);
  assert.equal(a.mx, 9007199254740999n);
  assert.deepEqual([...a.w], [[1n, 2]]);
  assert.equal(rs.find(1n).mx, null);
  assert.throws(() => openRs(flip(bytes("rs.cbin"))).all, /^Error: rs\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
