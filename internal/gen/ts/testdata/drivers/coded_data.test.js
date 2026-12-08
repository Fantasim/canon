import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import {
  BadgeIdMembers, BadgeIdLiveMembers, badgeIdFromCode, rankIdFromCode, zoneIdFromCode, hugeIdFromCode, VoidIdMembers, voidIdFromCode,
  elementFromCode, openBadges, openHolder,
} from "./coded_data/features/a/a.js";

const read = (file) => new Uint8Array(readFileSync(new URL("./coded_data/bin/" + file, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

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

test("the data readers read coded refs and ids (CODEGEN.md §5.3, §5.13)", () => {
  const badges = openBadges(read("badges.cbin"));
  assert.equal(badges.find("gold").code, 6);
  assert.equal(badges.findByCode(5).id, "silver");
  const holder = openHolder(read("holder.cbin"));
  assert.equal(holder.badge, "gold");
  assert.deepEqual([...holder.ranks], ["low", "high"]);
  assert.equal(holder.byZone.get("north"), 1);
  assert.throws(() => openHolder(flip(read("holder.cbin"))), /^Error: holder\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});

test("findByCode is the row of <id>FromCode's entry, with no index of its own (CODEGEN.md §5.9)", () => {
  const badges = openBadges(read("badges.cbin"));
  for (let c = 0; c <= 7; c++) {
    const id = badgeIdFromCode(c);
    assert.equal(badges.findByCode(c), id === null ? null : badges.find(id), "code " + c);
  }
  assert.throws(() => openBadges(flip(read("badges.cbin"))).all, /^Error: badges\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});
