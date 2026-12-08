import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openHs } from "./fieldless/features/a/a.js";

test("a fieldless case with an export fn is read with its stored result (CODEGEN.md §5.5)", () => {
  const hs = openHs(new Uint8Array(readFileSync(new URL("./fieldless/bin/hs.cbin", import.meta.url))));
  assert.deepEqual({ ...hs.find("a").s }, { kind: "point", atOrigin: true });
  assert.deepEqual({ ...hs.find("b").s }, { kind: "circle", r: 1 });
});
