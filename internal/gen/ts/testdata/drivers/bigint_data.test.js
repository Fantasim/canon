import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseVaults } from "./bigint_data/features/a/a.js";

const text = readFileSync(new URL("./bigint_data/json/vaults.json", import.meta.url), "utf8");

test("data mode reads a record's stored @ts(bigint) methods exactly past 2^53, a Duration as bigint milliseconds (DECISIONS 540, 581)", () => {
  const vs = parseVaults(text);
  const big = vs.find("big");
  assert.equal(big.doubled, 2305843009213693952n);
  assert.equal(big.per.low, 1152921504606846976n);
  assert.equal(big.per.high, 4611686018427387904n);
  assert.equal(big.waited, 3000n);
  assert.deepEqual([...big.pair], [1152921504606846976n, null]);
  const small = vs.find("small");
  assert.equal(small.doubled, 6n);
  assert.equal(small.waited, 6000n);
  assert.throws(() => parseVaults(text.replace("2305843009213693952", "9223372036854775808")), /integer out of range/);
});
