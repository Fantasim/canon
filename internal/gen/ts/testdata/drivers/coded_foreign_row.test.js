import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseMedals, medalIdFromCode } from "./coded_foreign_row/features/a/a.js";

const text = readFileSync(new URL("./coded_foreign_row/json/medals.json", import.meta.url), "utf8");

test("a coded table of another package's record reads its rows under this package's coded id (CODEGEN.md §2.8, §5.3)", () => {
  const medals = parseMedals(text);
  assert.equal(medals.find("gold").name, "G");
  assert.equal(medals.findByCode(1).id, "tin");
  assert.equal(medalIdFromCode(3), "gold");
  const doc = JSON.parse(text);
  doc.rows[1].$id = "lead";
  assert.throws(() => parseMedals(JSON.stringify(doc)), /rows\[1\]\.\$id: unknown value lead/);
});
