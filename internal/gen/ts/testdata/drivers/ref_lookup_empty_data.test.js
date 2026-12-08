import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openZone } from "./ref_lookup_empty_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./ref_lookup_empty_data/bin/" + name, import.meta.url)));

test("a lookup over another package's empty table reads no cell (CODEGEN.md §5.10, log-2026-10-06 \"U5 re-verify\")", () => {
  const band = openZone(bytes("zone.cbin")).band;
  assert.equal(band.base, 3);
  assert.deepEqual({ ...band.bonus }, {});
});
