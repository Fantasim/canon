import { test } from "node:test";
import * as assert from "node:assert/strict";
import {
  BadgeIdCodes, BadgeIdMembers, BadgeIdLiveMembers, badgeIdFromCode, RankIdMembers, RankIdLiveMembers, rankIdFromCode,
  ZoneIdMembers, zoneIdFromCode, HugeIdCodes, hugeIdFromCode, VoidIdMembers, VoidIdLiveMembers, voidIdFromCode,
  ElementCodes, elementFromCode, badges, holder,
} from "./coded_embedded/features/a/a.js";

// sweep asks fromCode every code from min(0, the smallest) to the largest plus one: each entry's code finds it, any other none.
function sweep(fromCode, pairs) {
  const want = new Map(pairs);
  const codes = pairs.map(([c]) => c);
  for (let c = Math.min(0, ...codes); c <= Math.max(...codes) + 1; c++) assert.equal(fromCode(c), want.get(c) ?? null, "code " + c);
}

test("<id>FromCode finds every entry by its code, retired ones included, in each strategy's shape (CODEGEN.md §5.2, §5.3, DECISIONS 620)", () => {
  sweep(badgeIdFromCode, [[4, "bronze"], [5, "silver"], [6, "gold"]]);
  sweep(rankIdFromCode, [[9, "high"], [-3, "low"], [2, "mid"]]);
  sweep(zoneIdFromCode, [[1000, "north"], [1, "south"]]);
  assert.equal(badgeIdFromCode(2.5), null);
  assert.equal(badgeIdFromCode(4.5), null);
  assert.equal(badgeIdFromCode(NaN), null);
});

test("Members are the entries in entry order, Object.keys of Codes; LiveMembers leave the retired out (CODEGEN.md §5.3, §8.2, DECISIONS 395)", () => {
  assert.deepEqual([...BadgeIdMembers], ["bronze", "silver", "gold"]);
  assert.deepEqual([...BadgeIdLiveMembers], ["bronze", "gold"]);
  assert.deepEqual([...RankIdMembers], ["high", "low", "mid"]);
  assert.deepEqual([...RankIdLiveMembers], ["high", "low", "mid"]);
  assert.deepEqual([...ZoneIdMembers], ["north", "south"]);
  assert.deepEqual({ ...BadgeIdCodes }, { bronze: 4, silver: 5, gold: 6 });
  assert.ok(Object.isFrozen(BadgeIdCodes) && Object.isFrozen(BadgeIdMembers) && Object.isFrozen(BadgeIdLiveMembers));
});

test("a @ts(bigint) code field makes every code a bigint, looked up as one (CODEGEN.md §5.2, §5.3)", () => {
  assert.equal(HugeIdCodes.far, 9007199254740993n);
  assert.equal(hugeIdFromCode(9007199254740993n), "far");
  assert.equal(hugeIdFromCode(9007199254740992n), null);
  assert.equal(hugeIdFromCode(1n), "near");
  assert.equal(hugeIdFromCode(2n), null);
});

test("an empty coded table has an id with no member (CODEGEN.md §5.3)", () => {
  assert.deepEqual([...VoidIdMembers], []);
  assert.deepEqual([...VoidIdLiveMembers], []);
  for (let c = 0; c <= 256; c++) assert.equal(voidIdFromCode(c), null);
});

test("an @codes enum's <e>FromCode finds every member by its code, retired ones included (CODEGEN.md §5.2, DECISIONS 620)", () => {
  sweep(elementFromCode, Object.entries(ElementCodes).map(([k, c]) => [c, k]));
  assert.equal(elementFromCode(9), "EARTH");
  assert.equal(elementFromCode(2), null);
});

test("refs into a coded table are its keys; findByCode is the row of the entry holding the code (CODEGEN.md §5.8, §5.9)", () => {
  assert.equal(holder.badge, "gold");
  assert.deepEqual([...holder.ranks], ["low", "high"]);
  assert.equal(badges.find("silver").retired, true);
  for (let c = 0; c <= 7; c++) {
    const id = badgeIdFromCode(c);
    assert.equal(badges.findByCode(c), id === null ? null : badges.find(id), "code " + c);
  }
});
