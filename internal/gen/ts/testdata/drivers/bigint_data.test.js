import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openVaults } from "./bigint_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./bigint_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("data mode reads a record's stored @ts(bigint) methods exactly past 2^53, a Duration as bigint milliseconds (DECISIONS 540, 581)", () => {
  const vs = openVaults(bytes("vaults.cbin"));
  const big = vs.find("big");
  assert.equal(big.doubled, 2305843009213693952n);
  assert.equal(big.per.low, 1152921504606846976n);
  assert.equal(big.per.high, 4611686018427387904n);
  assert.equal(big.waited, 3000n);
  assert.deepEqual([...big.pair], [1152921504606846976n, null]);
  const small = vs.find("small");
  assert.equal(small.doubled, 6n);
  assert.equal(small.waited, 6000n);
  assert.throws(() => openVaults(flip(bytes("vaults.cbin"))).all, /^Error: vaults\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
