// BINARY.md §6.3 (TestBinaryDirected, TestBinarySelfCoded, TestBinaryLetPath): each directed mutation of a file the build wrote is refused, or accepted, as binwire.Verdict does, its text equal, in TypeScript mode.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { runCases } from "./bincases.js";

test("a ref outside its held table, a code field, a tag byte, a bits mask, a case, a retired bit past the rows, a coded ref into its own file and a let-path ref are read or refused as binwire.Verdict reads or refuses them", async () => {
  assert.ok((await runCases(import.meta.url)) > 0);
});
