import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openZones, openBands, openMoods, openMedals, openStart, openPerks, openShelf } from "./shared_data/features/world/world.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./shared_data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("rows of another package's record read by this file's own reader, with this package's ids (CODEGEN.md §2.8, §5.9, DECISIONS 323)", () => {
  const bands = openBands(bytes("bands.cbin"));
  const low = bands.find("low");
  assert.deepEqual([low.id, low.retired, low.status, low.width], ["low", false, "open", 4]);
  assert.deepEqual([...low.weights], [["open", 2], ["held", 1]]);
  assert.deepEqual({ ...low.statusFor }, { gold: "open", mood: "shut" });
  assert.equal(bands.find("old").retired, true);
  assert.ok(Object.isFrozen(bands.find("low")));
  const medals = openMedals(bytes("medals.cbin"));
  assert.deepEqual(medals.all.map((m) => [m.id, m.retired, m.label]), [["bronze", false, "Bronze"], ["tin", true, "Tin"]]);
  const moods = openMoods(bytes("moods.cbin"));
  assert.deepEqual(moods.all.map((m) => [m.id, m.retired, m.label]), [["calm", false, "Calm"], ["grim", true, "Grim"]]);
  const start = openStart(bytes("start.cbin"));
  assert.equal("id" in start, false);
  assert.equal(start.width, 1);
});

test("a table field, a variant and dependent values of another package's types (CODEGEN.md §2.8, §5.6)", () => {
  const z = openZones(bytes("zones.cbin")).find("forest");
  assert.deepEqual(z.markers.map((m) => [m.id, m.retired, m.code]), [["gate", false, "g"], ["well", true, "w"]]);
  assert.deepEqual({ ...z.reward }, { kind: "coins", amount: 3 });
  assert.deepEqual({ ...z.effect.bonus }, { branch: "gold", value: 2 });
  assert.deepEqual({ ...openPerks(bytes("perks.cbin")).find("rich").bonus }, { branch: "gold", value: 7 });
  const shelf = openShelf(bytes("shelf.cbin"));
  assert.deepEqual(shelf.slots.map((m) => [m.id, m.retired, m.code]), [["top", false, "t"], ["low", true, "l"]]);
});

test("a file of another package's class is refused at a changed byte, naming this file (CODEGEN.md §2.8, BINARY.md §6.1)", () => {
  assert.throws(() => openBands(flip(bytes("bands.cbin"))).all, /^Error: bands\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
  assert.throws(() => openZones(flip(bytes("zones.cbin"))).all, /^Error: zones\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
