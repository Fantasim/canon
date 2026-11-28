import { test } from "node:test";
import * as assert from "node:assert/strict";
import { attackAfter, upgradeMultiplier, rarityRate, ascensionRate, upgradeFlat, requiredLevel, upgradedPrice, scaleEffect, expText, SlotMembers, RarityMembers } from "./features/formulas/expected/formulas/out/formulas.generated.js";

// The legacy tables, written out here beside the driver (ADR-0027 §13.2): percent per upgrade level for a weapon and for the other slots.
const weaponPct = [0, 2, 4, 6, 8, 10, 13, 16, 19, 21, 24];
const otherPct = [0, 2, 4, 6, 8, 10, 12, 14, 16, 18, 20];
const gear = (slot, upgrade, rarity, ascension, flags) => ({ attackLow: 20, attackHigh: 30, slot, upgrade, rarity, ascension, flags });

test("formulas: the multiplier of every level and slot is the binary32 quotient (D-F32ARITH)", () => {
  for (const slot of SlotMembers) {
    for (let level = 1; level <= 10; level++) {
      const pct = slot === "weapon" ? weaponPct[level] : otherPct[level];
      assert.equal(upgradeMultiplier(0, slot, level), Math.fround((100 + pct) / 100), slot + " " + level);
      assert.equal(upgradeMultiplier(1, slot, level), 0, "expired " + slot + " " + level);
    }
    assert.equal(upgradeMultiplier(0, slot, 0), 1);
  }
});

test("formulas: the rate tables hold binary32 values", () => {
  assert.deepEqual(RarityMembers.map((r) => rarityRate(r)), [1, 1.1, 1.2, 1.35, 1.5].map(Math.fround));
  assert.deepEqual([1, 2, 3, 4, 5, 6].map((l) => ascensionRate(l)), [1.05, 1.1, 1.15, 1.2, 1.3, 1.5].map(Math.fround));
  assert.deepEqual([...Array(11).keys()].map((l) => upgradeFlat(l)), [0, 1, 2, 3, 5, 6, 8, 10, 12, 13, 15]);
});

test("formulas: the public attackAfter wrapper flattens the record (the generated conformance calls the flat form)", () => {
  // 20 * 1.05f is a binary32 tie that rounds to 21; binary64 truncates to 20.
  assert.equal(attackAfter(gear("weapon", 0, "common", 1, 0), 20), 21);
  assert.equal(Math.trunc(20 * Math.fround(1.05)), 20);
  assert.equal(attackAfter(gear("helmet", 10, "common", 0, 0), 100), 135);
  assert.equal(attackAfter(gear("weapon", 3, "common", 0, 1), 100), 3);
  assert.equal(attackAfter(gear("weapon", 0, "fine", 0, 0), 100), 110);
});

test("formulas: an optional parameter and result, an integer-only formula and a Float32 template", () => {
  assert.equal(requiredLevel(null, "whole"), null);
  assert.equal(requiredLevel(5, "minus10"), 0);
  assert.equal(requiredLevel(1005, "minus5"), 1005);
  assert.equal(requiredLevel(100, "minus10"), 90);
  assert.equal(scaleEffect(1234, 15), 1419);
  assert.equal(scaleEffect(-1234, 15), -1419);
  assert.equal(expText(1, 3), "33.33%");
  assert.equal(expText(9998, 10000), "99.98%");
  assert.equal(expText(9999, 10000), "MAX");
});

test("formulas: every operation of the price is binary32, which binary64 gets wrong by one", () => {
  assert.equal(upgradedPrice(45, 9), 252);
  assert.equal(Math.trunc(45 + 45 * (0.1 + 81 / 18)), 251);
  assert.equal(upgradedPrice(45, 0), 45);
  assert.equal(upgradedPrice(16777217, 1), 19387006);
});
