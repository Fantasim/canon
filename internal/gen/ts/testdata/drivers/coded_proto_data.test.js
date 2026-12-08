import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openBadges, openHolder } from "./coded_proto_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./coded_proto_data/bin/" + name, import.meta.url)));

test("the data readers read __proto__ as a coded entry, an enum member and a field (CODEGEN.md §8.2, §5.9)", () => {
  const badges = openBadges(bytes("badges.cbin"));
  assert.equal(badges.find("__proto__").code, 5);
  assert.equal(badges.findByCode(5).id, "__proto__");
  const h = openHolder(bytes("holder.cbin"));
  assert.equal(h.badge, "__proto__");
  assert.equal(h.element, "__proto__");
  assert.equal(Object.getOwnPropertyDescriptor(h, "__proto__").value, 7);
});
