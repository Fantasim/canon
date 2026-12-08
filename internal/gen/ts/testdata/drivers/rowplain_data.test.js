import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openPs, openSingle, openQs } from "./rowplain_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./rowplain_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("a reader gives $id only in table position (CODEGEN.md §5.4)", () => {
  const single = openSingle(bytes("single.cbin"));
  assert.deepEqual({ ...single }, { x: 5 });
  assert.equal("id" in single, false);
  const ps = openPs(bytes("ps.cbin"));
  assert.deepEqual({ ...ps.find("p1") }, { id: "p1", retired: false, x: 1 });
  assert.equal(ps.find("p2").retired, true);
  const q = openQs(bytes("qs.cbin")).find("a");
  assert.deepEqual({ ...q.inner }, { x: 3 });
  assert.equal("id" in q.inner, false);
  assert.deepEqual(q.slots.map((s) => ({ ...s })), [{ id: "s1", retired: false, x: 4 }]);
  assert.throws(() => openPs(flip(bytes("ps.cbin"))).all, /^Error: ps\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
