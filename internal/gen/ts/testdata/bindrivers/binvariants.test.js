// BINARY.md §6.3 (TestBinaryDirected): each directed mutation of a file the build wrote is refused with the text binwire.Verdict gives it in TypeScript mode.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { runCases } from "./bincases.js";

test("a ref outside its held table, a code field, a tag byte, a bits mask, a case and a retired bit past the rows are refused as binwire.Verdict refuses them", async () => {
  assert.ok((await runCases(import.meta.url)) > 0);
});
