import { test } from "node:test";
import * as assert from "node:assert/strict";
import { decodePin } from "./coded_foreign/features/a/a.js";
import { TierIdMembers, tierIdFromCode } from "./coded_foreign/features/own/own.js";

test("a ref into another package's coded table is its coded id, checked by a types decoder (CODEGEN.md §5.3, §5.8, §5.13)", () => {
  assert.deepEqual([...TierIdMembers], ["gold", "tin"]);
  assert.equal(tierIdFromCode(7), "gold");
  assert.equal(decodePin({ tier: "tin", more: ["gold"] }).tier, "tin");
  assert.throws(() => decodePin({ tier: "lead" }), new Error("Pin: $.tier: unknown value lead"));
  assert.throws(() => decodePin({ tier: "gold", more: ["lead"] }), new Error("Pin: $.more[0]: unknown value lead"));
});
