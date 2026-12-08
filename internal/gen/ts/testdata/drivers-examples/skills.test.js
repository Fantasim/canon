import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openSkills, roundHalf, addInt, divInt } from "./features/ts/expected/ts/out/skills.generated.js";

const bytes = new Uint8Array(readFileSync(new URL("./features/ts/expected/ts/out/skills.cbin", import.meta.url)));

test("features.ts: the data file opens, a bigint field included", () => {
  const skills = openSkills(bytes);
  assert.equal(skills.length, 3);
  assert.equal(skills.find("cleave").serial, 9007199254740993n);
  assert.equal(skills.find("slash").serial, 0n);
  assert.equal(skills.find("slash").next, "cleave");
  assert.equal(skills.find("slash").weights.get("fire"), 2);
  assert.deepEqual({ ...skills.find("cleave").reward }, { kind: "gold", amount: 500 });
  assert.deepEqual({ ...skills.find("storm").reward }, { kind: "item", define: "II_STORM", count: 3 });
  assert.equal(skills.find("cleave").note, "area");
  assert.equal(skills.find("storm").rarity, "epic");
});

test("features.ts: a changed byte is refused, naming the file (BINARY.md §6.1)", () => {
  const bad = bytes.slice();
  bad[bad.length - 1] ^= 1;
  assert.throws(() => openSkills(bad).all, /^Error: skills\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});

test("features.ts: translated fns signal the evaluator's codes (CONFORMANCE.md §3, §4)", () => {
  const code = (f) => {
    try {
      f();
    } catch (e) {
      return e.code;
    }
    return "";
  };
  assert.equal(addInt(9007199254740990, 1), 9007199254740991);
  assert.equal(code(() => addInt(9007199254740991, 1)), "E8303");
  assert.equal(code(() => divInt(1, 0)), "E4102");
  assert.equal(divInt(-7, 2), -3);
  assert.equal(roundHalf(-2.5), -3);
  assert.equal(code(() => roundHalf(1e300)), "E4103");
});
