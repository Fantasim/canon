import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseBadges, parseHolder } from "./coded_proto_data/features/a/a.js";

const read = (file) => readFileSync(new URL("./coded_proto_data/json/" + file, import.meta.url), "utf8");

test("the data decoders read __proto__ as a coded entry, an enum member and a field (CODEGEN.md §8.2, §5.9)", () => {
  const badges = parseBadges(read("badges.json"));
  assert.equal(badges.find("__proto__").code, 5);
  assert.equal(badges.findByCode(5).id, "__proto__");
  const h = parseHolder(read("holder.json"));
  assert.equal(h.badge, "__proto__");
  assert.equal(h.element, "__proto__");
  assert.equal(Object.getOwnPropertyDescriptor(h, "__proto__").value, 7);
});
