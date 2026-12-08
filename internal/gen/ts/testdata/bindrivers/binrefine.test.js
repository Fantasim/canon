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

const opener = (name) => "open" + name[0].toUpperCase() + name.slice(1);
const refusal = (name) => verdict(m, opener(name), caseNamed(import.meta.url, name).bytes).got;

test("a stored result and a lookup cell outside their bounds, below and above, are refused at their sites", () => {
  for (const name of ["scoreHi", "scoreLo"]) {
    assert.match(refusal(name), new RegExp("^" + name + "\\.cbin: byte \\d+: Score\\.\\$score: expected a value in 0\\.\\.=9; rebuild the data$"), name);
  }
  for (const name of ["rankHi", "rankLo"]) {
    assert.match(refusal(name), new RegExp("^" + name + "\\.cbin: byte \\d+: Rank\\.\\$rank\\(\\): expected a value in 1\\.\\.=6; rebuild the data$"), name);
  }
});

test("an element failing its refinement that repeats a key is refused for the refinement", () => {
  assert.match(verdict(m, "openHolder", caseNamed(import.meta.url, "holder").bytes).got, /^holder\.cbin: byte \d+: Elem\.w: expected a value in 1\.\.=10; rebuild the data$/);
});

test("each file's verdict is binwire.Verdict's in TypeScript mode, the good one accepted", async () => {
  assert.equal(verdict(m, "openOk", caseNamed(import.meta.url, "ok").bytes).got, "ok");
  assert.ok((await runCases(import.meta.url)) > 0);
});
