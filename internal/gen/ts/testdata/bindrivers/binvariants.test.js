// BINARY.md §6.3 (TestBinaryDirected, TestBinarySelfCoded): each directed mutation of a file the build wrote is refused, or accepted, as binwire.Verdict does, its text equal, in TypeScript mode.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { runCases } from "./bincases.js";

test("a ref outside its held table, a code field, a tag byte, a bits mask, a case, a retired bit past the rows and a coded ref naming no row of its own file are refused as binwire.Verdict refuses them", async () => {
  assert.ok((await runCases(import.meta.url)) > 0);
});
