import { test } from "node:test";
import * as assert from "node:assert/strict";
import { badgeIdFromCode, elementFromCode, decodeHolder, parseHolder } from "./coded_proto_types/features/a/a.js";

test("a types decoder reads __proto__ as a coded key, an enum member and a field (CODEGEN.md §8.2, §5.13)", () => {
  assert.equal(badgeIdFromCode(5), "__proto__");
  assert.equal(elementFromCode(3), "__proto__");
  const text = '{"badge": "__proto__", "element": "__proto__", "__proto__": 9}';
  for (const h of [parseHolder(text), decodeHolder(JSON.parse(text))]) {
    assert.equal(h.badge, "__proto__");
    assert.equal(h.element, "__proto__");
    assert.equal(Object.getOwnPropertyDescriptor(h, "__proto__").value, 9);
  }
  assert.throws(() => parseHolder('{"badge": "constructor", "element": "FIRE", "__proto__": 1}'), new Error("Holder: $.badge: unknown value constructor"));
});
