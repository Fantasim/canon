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
  // the file holds a lookup's cells by increasing key (BINARY.md §6.3), not in entry order.
  assert.deepEqual(Object.keys(band.bonus), ["high", "low"]);
});

test("a stored result of an optional type is none when the file holds none (WIRE.md §5.4, §5.11)", () => {
  assert.equal(openZone(bytes("zone.cbin")).band.extra, null);
});

test("a changed byte is refused, naming the file (BINARY.md §6.1)", () => {
  assert.throws(() => openZone(flip(bytes("zone.cbin"))), /^Error: zone\.cbin: /);
});
