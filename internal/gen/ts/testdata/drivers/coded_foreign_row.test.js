import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openMedals, medalIdFromCode } from "./coded_foreign_row/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./coded_foreign_row/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("a coded table of another package's record reads its rows under this package's coded id (CODEGEN.md §2.8, §5.3)", () => {
  const medals = openMedals(bytes("medals.cbin"));
  assert.equal(medals.find("gold").name, "G");
  assert.equal(medals.findByCode(1).id, "tin");
  assert.equal(medalIdFromCode(3), "gold");
  assert.throws(() => openMedals(flip(bytes("medals.cbin"))).all, /^Error: medals\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
