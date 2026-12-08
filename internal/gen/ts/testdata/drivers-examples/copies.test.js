import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openBadges } from "./features/copies/expected/copies/out/ts/copies.js";
import { ToneMembers } from "./features/copies/expected/copies/out/ts/base.js";
import { openBadges as sovOpen } from "./features/copies/expected/sovcommon/copies/ts/copies.js";

const read = (path) => new Uint8Array(readFileSync(new URL(path, import.meta.url)));
const bytes = read("./features/copies/expected/copies/out/data/badges.cbin");

test("copies: the data-mode copy reads the emitted file and imports the types-mode copy beside it (CODEGEN.md §2.1, §2.8)", () => {
  const badges = openBadges(bytes);
  assert.deepEqual(badges.all.map((b) => [b.id, b.tone]), [["gold", "red"], ["iron", "blue"]]);
  assert.ok(Object.isFrozen(badges.at(0)));
  assert.deepEqual([...ToneMembers], ["red", "blue"]);
  assert.equal(sovOpen(read("./features/copies/expected/sovcommon/copies/data/badges.cbin")).length, 2);
  const bad = bytes.slice();
  bad[bad.length - 1] ^= 1;
  assert.throws(() => openBadges(bad).all, /^Error: badges\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
