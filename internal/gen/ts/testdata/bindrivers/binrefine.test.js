// CODEGEN.md §5.15 (TestBinaryRefine): data built before a refinement narrowed is refused by the reader generated after it.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { caseNamed, runCases, verdict } from "./bincases.js";

const m = await import("./p/features/p/p.js");

test("a level outside its refinement is refused, naming the byte, the record and field, the bound and the remedy", () => {
  const { bytes } = caseNamed(import.meta.url, "low");
  assert.match(verdict(m, "openLow", bytes).got, /^low\.cbin: byte \d+: Item\.level: expected a value in 1\.\.=10; rebuild the data$/);
});

test("a name past its bytes and a count past its bound are refused at their sites", () => {
  assert.match(verdict(m, "openLong", caseNamed(import.meta.url, "long").bytes).got, /^long\.cbin: byte \d+: Item\.name: /);
  assert.match(verdict(m, "openMany", caseNamed(import.meta.url, "many").bytes).got, /^many\.cbin: byte \d+: many: /);
});

test("each file's verdict is binwire.Verdict's in TypeScript mode, the good one accepted", async () => {
  assert.equal(verdict(m, "openOk", caseNamed(import.meta.url, "ok").bytes).got, "ok");
  assert.ok((await runCases(import.meta.url)) > 0);
});
