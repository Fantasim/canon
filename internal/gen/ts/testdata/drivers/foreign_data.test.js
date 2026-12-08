import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openHs, openBadges, openBest } from "./foreign_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./foreign_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("another package's record reads through this file's own reader (DECISIONS 278, 323)", () => {
  assert.deepEqual({ ...openHs(bytes("hs.cbin")).find("h").b }, { label: "x", weight: 1 });
  const badges = openBadges(bytes("badges.cbin"));
  assert.equal(badges.find("gold").weight, 2.5);
  assert.deepEqual({ ...openBest(bytes("best.cbin")) }, { label: "best", weight: 1 });
  assert.throws(() => openBadges(flip(bytes("badges.cbin"))).all, /^Error: badges\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
