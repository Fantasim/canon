import { test } from "node:test";
import * as assert from "node:assert/strict";
import { BadgeIdCodes, BadgeIdMembers, badgeIdFromCode, ElementCodes, ElementNames, ElementMembers, elementFromCode, badges, holder } from "./coded_proto/features/a/a.js";

test("__proto__ is a key like any other in a coded id, an enum and a record (CODEGEN.md §8.2, §5.2, §5.3)", () => {
  assert.deepEqual([...BadgeIdMembers], ["bronze", "__proto__", "gold"]);
  assert.equal(Object.getOwnPropertyDescriptor(BadgeIdCodes, "__proto__").value, 5);
  assert.equal(badgeIdFromCode(5), "__proto__");
  assert.equal(badges.findByCode(5).id, "__proto__");
  assert.equal(badges.find("__proto__").code, 5);
  assert.deepEqual([...ElementMembers], ["FIRE", "__proto__"]);
  assert.equal(Object.getOwnPropertyDescriptor(ElementCodes, "__proto__").value, 3);
  assert.equal(Object.getOwnPropertyDescriptor(ElementNames, "__proto__").value, "__proto__");
  assert.equal(elementFromCode(3), "__proto__");
  assert.equal(holder.badge, "__proto__");
  assert.equal(holder.element, "__proto__");
  assert.equal(Object.getOwnPropertyDescriptor(holder, "__proto__").value, 7);
});
