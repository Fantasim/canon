import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openZone } from "./ref_lookup_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./ref_lookup_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("a lookup over another package's table reads its cells by the owner's ids (CODEGEN.md §5.10, log-2026-10-06 \"U5 + 320 done\" G1)", () => {
  const band = openZone(bytes("zone.cbin")).band;
  assert.deepEqual({ ...band.bonus }, { low: 4, high: 5 });
  assert.deepEqual({ ...band.next }, { low: "high", high: "low" });
  // a lookup object is keyed in its domain's entry order (CODEGEN.md §5.10, §8.3).
  assert.deepEqual(Object.keys(band.bonus), ["low", "high"]);
});

test("a cell of an optional result is none where the fn gives none (WIRE.md §5.4, §5.11)", () => {
  const band = openZone(bytes("zone.cbin")).band;
  assert.equal(band.maybe.high, null);
  assert.equal(band.maybe.low, 3);
});

test("a stored result of an optional type is none when the file holds none (WIRE.md §5.4, §5.11)", () => {
  assert.equal(openZone(bytes("zone.cbin")).band.extra, null);
});

test("a changed byte is refused, naming the file (BINARY.md §6.1)", () => {
  assert.throws(() => openZone(flip(bytes("zone.cbin"))), /^Error: zone\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
