import { test } from "node:test";
import * as assert from "node:assert/strict";
import * as m from "./coded_open/features/a/a.js";
import { BadgeIdMembers, BadgeIdLiveMembers, BadgeIdCodes, isBadgeIdKnown, badgeIdFromCode, rankIdFromCode, elementFromCode, isElementKnown, decodeHolder } from "./coded_open/features/a/a.js";

const holder = (extra) => ({ badge: "gold", ranks: ["low"], byZone: { north: 1 }, ...extra });

test("an opened coded id keeps its tables, keyed by Known, with is<Id>Known and <id>FromCode (CODEGEN.md §5.3, DECISIONS 362, 619)", () => {
  assert.deepEqual([...BadgeIdMembers], ["bronze", "silver", "gold"]);
  assert.deepEqual([...BadgeIdLiveMembers], ["bronze", "gold"]);
  assert.equal(BadgeIdCodes.silver, 5);
  assert.equal(isBadgeIdKnown("gold"), true);
  assert.equal(isBadgeIdKnown("platinum"), false);
  assert.equal(isBadgeIdKnown("toString"), false);
  for (let c = 0; c <= 7; c++) assert.equal(badgeIdFromCode(c), { 4: "bronze", 5: "silver", 6: "gold" }[c] ?? null);
  assert.equal("badgeIdName" in m, false);
  assert.equal(elementFromCode(9), "EARTH");
  assert.equal(elementFromCode(2), null);
  assert.equal(isElementKnown("FIRE"), true);
});

test("a decoder keeps a key an opened id lacks, and still refuses one a closed id lacks (CODEGEN.md §5.2, §5.3, §5.13)", () => {
  assert.equal(decodeHolder(holder({ badge: "platinum" })).badge, "platinum");
  assert.equal(isBadgeIdKnown(decodeHolder(holder({ badge: "platinum" })).badge), false);
  assert.throws(() => decodeHolder(holder({ badge: 4 })), new Error("Holder: $.badge: expected a string"));
  assert.throws(() => decodeHolder(holder({ ranks: ["top"] })), new Error("Holder: $.ranks[0]: unknown value top"));
});
