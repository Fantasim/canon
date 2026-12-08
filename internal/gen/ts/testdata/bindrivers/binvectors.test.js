// BINARY.md §11, CODEGEN.md §8.3 (TestBinaryVectors, TestBinaryDataCases): every case the Go test wrote, read as
// binwire.Verdict reads it in TypeScript mode.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { runCases } from "./bincases.js";

test("binary data files read as binwire.Verdict reads them, in TypeScript mode", async () => {
  assert.ok((await runCases(import.meta.url)) > 0);
});
