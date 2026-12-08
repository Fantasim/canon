import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openSkills, openStatuses, openObjective, openMarks } from "./data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./data/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("skills open: every wire form", () => {
  const skills = openSkills(bytes("skills.cbin"));
  assert.equal(skills.length, 2);
  const f = skills.find("fireball");
  assert.equal(f.reqMp, 12);
  assert.equal(f.reqFp, 0);
  assert.equal(f.element, "FIRE");
  assert.deepEqual([...f.flags], ["tradable", "soulbound"]);
  assert.equal(f.twoHanded, false);
  assert.equal(f.side, "both");
  assert.equal(f.castTime, 2000);
  assert.equal(f.kind.kind, "weapon");
  assert.equal(f.kind.attack, 5);
  assert.equal(f.kind.affinity, null);
  assert.equal(f.isFree, false);
  assert.deepEqual({ ...f.resist }, { FIRE: 1, WATER: 2, WIND: 3 });
  const a = skills.find("aegis");
  assert.equal(a.side, "RIGHT");
  assert.equal(a.element, null);
  assert.equal(a.castTime, null);
  assert.equal(a.isFree, true);
  assert.deepEqual({ ...a.kind }, { kind: "armor", defense: 3 });
  assert.deepEqual(a.goals.map((g) => ({ ...g })), [
    { goal: "kill", target: { branch: "kill", value: "wolf" } },
    { goal: "visit", target: null },
  ]);
  assert.equal(skills.at(1), a);
  assert.equal(skills.find("nobody"), null);
});

test("opened values are read-only", () => {
  const f = openSkills(bytes("skills.cbin")).find("fireball");
  assert.ok(Object.isFrozen(f));
  assert.ok(Object.isFrozen(f.flags));
  assert.ok(Object.isFrozen(f.kind));
  assert.throws(() => f.weights.set("FIRE", 1), TypeError);
  assert.throws(() => f.counts.clear(), TypeError);
});

test("a table keeps retired rows and finds by id", () => {
  const statuses = openStatuses(bytes("statuses.cbin"));
  assert.equal(statuses.length, 3);
  assert.equal(statuses.at(0).id, "open");
  assert.deepEqual([...statuses.find("open").next], ["closed"]);
  assert.equal(statuses.find("stale").retired, true);
  assert.equal(statuses.find("open").retired, false);
});

test("a record value", () => {
  const o = openObjective(bytes("objective.cbin"));
  assert.equal(o.goal, "collect");
  assert.deepEqual({ ...o.target }, { branch: "collect", value: 3 });
});

test("a changed byte is refused, naming the file (BINARY.md §6.1, CODEGEN.md §5.13)", () => {
  assert.throws(() => openSkills(flip(bytes("skills.cbin"))).all, /^Error: skills\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
  assert.throws(() => openObjective(flip(bytes("objective.cbin"))), /^Error: objective\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});

test("open reads the file exactly (CODEGEN.md §8.1, DECISIONS 278)", () => {
  const skills = openSkills(bytes("skills.cbin"));
  assert.equal(skills.find("fireball").castTime, 2000);
  assert.deepEqual([...skills.find("fireball").counts.keys()], [3, 1, 2]);
  assert.deepEqual([...openStatuses(bytes("statuses.cbin")).all.map((s) => s.id)], ["open", "closed", "stale"]);
  assert.equal(openObjective(bytes("objective.cbin")).goal, "collect");
});

test("none markers read as none, a bigint past 2^53 exactly (WIRE.md §5.4)", () => {
  const marks = openMarks(bytes("marks.cbin"));
  const none = marks.find("none");
  assert.deepEqual([none.half, none.minus, none.big], [null, null, null]);
  const set = marks.find("set");
  assert.deepEqual([set.half, set.minus, set.big], [1.5, 2, 9007199254740993n]);
});
