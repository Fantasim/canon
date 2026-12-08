import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openStatuses } from "./stable_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./stable_data/bin/" + name, import.meta.url)));

test("the data reader returns the lookups over the rows read (CODEGEN.md §5.9, DECISIONS 369)", () => {
  const statuses = openStatuses(bytes("statuses.cbin"));
  assert.equal(statuses.findByCode(1).id, "open");
  assert.equal(statuses.findByTag("STALE").retired, true);
  assert.equal(statuses.findByCode(3), null);
  assert.equal(statuses.findByTag("closed"), null);
});
