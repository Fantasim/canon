import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openOs } from "./defaults_data/features/a/a.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./defaults_data/bin/" + name, import.meta.url)));

test("an absent key takes the default with its precomputed results (DECISIONS 278)", () => {
  const os = openOs(bytes("os.cbin"));
  assert.deepEqual({ ...os.find("b").p }, { x: 4, double: 8 });
  assert.deepEqual({ ...os.find("b").sh }, { kind: "circle", r: 2 });
  assert.deepEqual({ ...os.find("a").p }, { x: 1, double: 2 });
  assert.deepEqual({ ...os.find("a").sh }, { kind: "dot", area: 0 });
  assert.ok(Object.isFrozen(os.find("b").p));
});
