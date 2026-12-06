import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  BadgeIdMembers, BadgeIdLiveMembers, badgeIdFromCode, rankIdFromCode, zoneIdFromCode, hugeIdFromCode, VoidIdMembers, voidIdFromCode,
  elementFromCode, parseBadges, parseHolder, decodeHolder,
} from "./coded_data/features/a/a.js";

const read = (file) => readFileSync(new URL("./coded_data/json/" + file, import.meta.url), "utf8");

function sweep(fromCode, pairs) {
  const want = new Map(pairs);
  const codes = pairs.map(([c]) => c);
  for (let c = Math.min(0, ...codes); c <= Math.max(...codes) + 1; c++) assert.equal(fromCode(c), want.get(c) ?? null, "code " + c);
}

test("in data mode a coded id has its members and <id>FromCode, as in baked mode (CODEGEN.md §5.3, DECISIONS 619, 620)", () => {
  sweep(badgeIdFromCode, [[4, "bronze"], [5, "silver"], [6, "gold"]]);
  sweep(rankIdFromCode, [[9, "high"], [-3, "low"], [2, "mid"]]);
  sweep(zoneIdFromCode, [[1000, "north"], [1, "south"]]);
  assert.equal(badgeIdFromCode(2.5), null);
  assert.equal(hugeIdFromCode(9007199254740993n), "far");
  assert.deepEqual([...BadgeIdMembers], ["bronze", "silver", "gold"]);
  assert.deepEqual([...BadgeIdLiveMembers], ["bronze", "gold"]);
  assert.deepEqual([...VoidIdMembers], []);
  assert.equal(voidIdFromCode(0), null);
  assert.equal(elementFromCode(3), "WATER");
});

test("the data decoders read coded refs and ids, refusing a key the id lacks (CODEGEN.md §5.3, §5.13)", () => {
  const badges = parseBadges(read("badges.json"));
  assert.equal(badges.find("gold").code, 6);
  assert.equal(badges.findByCode(5).id, "silver");
  const text = read("holder.json");
  const holder = parseHolder(text);
  assert.equal(holder.badge, "gold");
  assert.deepEqual([...holder.ranks], ["low", "high"]);
  assert.equal(holder.byZone.get("north"), 1);
  const doc = JSON.parse(text);
  const value = (v) => ({ ...doc, value: { ...doc.value, ...v } });
  assert.equal(decodeHolder(value({})).badge, "gold");
  assert.throws(() => decodeHolder(value({ badge: "nope" })), /value\.badge: unknown value nope/);
  assert.throws(() => decodeHolder(value({ ranks: ["low", "nope"] })), /value\.ranks\[1\]: unknown value nope/);
  assert.throws(() => decodeHolder(value({ byZone: { west: 1 } })), /unknown value west/);
  const rows = JSON.parse(read("badges.json"));
  rows.rows[0].$id = "nope";
  assert.throws(() => parseBadges(JSON.stringify(rows)), new Error("badges.json: rows[0].$id: unknown value nope"));
});

test("findByCode is the row of <id>FromCode's entry, with no index of its own; a row whose code is not its id's is refused, Go's text (CODEGEN.md §5.9)", () => {
  const badges = parseBadges(read("badges.json"));
  for (let c = 0; c <= 7; c++) {
    const id = badgeIdFromCode(c);
    assert.equal(badges.findByCode(c), id === null ? null : badges.find(id), "code " + c);
  }
  const doc = JSON.parse(read("badges.json"));
  doc.rows[2].code = 7;
  assert.throws(() => parseBadges(JSON.stringify(doc)), new Error("badges.json: rows[2].code: code 7 of gold is not its code 6"));
  const both = JSON.parse(read("badges.json"));
  both.rows[0].$id = "nope";
  both.rows[0].code = "x";
  assert.throws(() => parseBadges(JSON.stringify(both)), /^Error: badges\.json: rows\[0\]\.code: (?!code )/, "the row's fields before its id, as Go's loader");
  const order = JSON.parse(read("badges.json"));
  order.rows[0].code = 9;
  order.rows[2].$id = "bronze";
  assert.throws(() => parseBadges(JSON.stringify(order)), new Error("badges.json: rows[0].code: code 9 of bronze is not its code 4"));
});
