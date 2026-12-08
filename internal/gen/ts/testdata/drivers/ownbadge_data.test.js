import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openHolders, openMine, openTheirs } from "./ownbadge_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./ownbadge_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("a package's own Badge and another package's Badge each read by their own reader (log-2026-10-06 \"TS reader names\")", () => {
  const h = openHolders(bytes("holders.cbin")).find("h");
  assert.deepEqual({ ...h.mine }, { name: "m", rank: 2 });
  assert.deepEqual({ ...h.theirs }, { label: "t", weight: 1 });
  assert.deepEqual({ ...openMine(bytes("mine.cbin")).find("gold") }, { id: "gold", retired: false, name: "Gold", rank: 0 });
  assert.deepEqual({ ...openTheirs(bytes("theirs.cbin")).find("Silver") }, { label: "Silver", weight: 0.5 });
  assert.throws(() => openHolders(flip(bytes("holders.cbin"))).all, /^Error: holders\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
