import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openHolders } from "./local_names_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./local_names_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("packages named p and raw read through their imports, not the readers' own locals (CODEGEN.md §3.4)", () => {
  const h = openHolders(bytes("holders.cbin")).find("h");
  assert.deepEqual(h.tones, ["loud", "soft"]);
  assert.deepEqual([...h.weights], [["soft", 3]]);
  assert.deepEqual({ ...h.note }, { kind: "big", tones: ["soft"] });
  assert.deepEqual(h.notes.map((n) => n.kind), ["small"]);
  assert.deepEqual({ ...h.weight }, { soft: 1, loud: 2 });
  assert.throws(() => openHolders(flip(bytes("holders.cbin"))).all, /^Error: holders\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
