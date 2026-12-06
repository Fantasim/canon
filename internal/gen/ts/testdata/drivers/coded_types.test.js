import { test } from "node:test";
import * as assert from "node:assert/strict";
import { BadgeIdMembers, BadgeIdLiveMembers, badgeIdFromCode, rankIdFromCode, hugeIdFromCode, voidIdFromCode, elementFromCode, decodeHolder, parseHolder } from "./coded_types/features/a/a.js";

const holder = (extra) => ({ badge: "gold", ranks: ["low"], byZone: { north: 1 }, ...extra });

test("in types mode a coded id is declared with its codes (CODEGEN.md §5.3, DECISIONS 619, 620)", () => {
  assert.deepEqual([...BadgeIdMembers], ["bronze", "silver", "gold"]);
  assert.deepEqual([...BadgeIdLiveMembers], ["bronze", "gold"]);
  for (let c = 0; c <= 7; c++) assert.equal(badgeIdFromCode(c), { 4: "bronze", 5: "silver", 6: "gold" }[c] ?? null);
  assert.equal(rankIdFromCode(-3), "low");
  assert.equal(hugeIdFromCode(1n), "near");
  assert.equal(voidIdFromCode(1), null);
  assert.equal(elementFromCode(1), "FIRE");
});

test("a types decoder refuses a coded ref's key the id lacks, as an enum member (CODEGEN.md §5.3, §5.13)", () => {
  const h = decodeHolder(holder());
  assert.equal(h.badge, "gold");
  assert.deepEqual([...h.ranks], ["low"]);
  assert.equal(parseHolder('{"badge": "silver"}').badge, "silver");
  assert.throws(() => decodeHolder(holder({ badge: "nope" })), new Error("Holder: $.badge: unknown value nope"));
  assert.throws(() => decodeHolder(holder({ badge: 4 })), new Error("Holder: $.badge: expected a string"));
  assert.throws(() => decodeHolder(holder({ ranks: ["low", "top"] })), new Error("Holder: $.ranks[1]: unknown value top"));
  assert.throws(() => decodeHolder(holder({ byZone: { west: 1 } })), /unknown value west/);
});
