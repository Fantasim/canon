// BINARY.md §6.4 (TestBinaryTSMode): a prefix, a record file without its chunk and a head fetch of the wrong length are refused with
// the texts binwire.Verdict gives in TypeScript mode, and every hostile file of the short values, whole or in a prefix, is read as it reads it.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { caseNamed, runCases, verdict } from "./bincases.js";

const m = await import("./p/features/p/p.js");

const refused = (name, open) => {
  const { want, bytes } = caseNamed(import.meta.url, name);
  assert.notEqual(want, "ok", name);
  assert.equal(verdict(m, open, bytes).got, want, name);
};

test("open given a prefix shorter than H is headShort", () => refused("headShort", "openLongkeys"));

test("a prefix that is not a multiple of 8 bytes is length", () => refused("length", "openRows"));

test("a record file given without its chunk is wholeFile", () => refused("wholeFile", "openOne"));

test("a stub fetchRange that returns the whole file for [0, 65,536) of a longer file makes canonFetchHead throw fetchLength", async () => {
  const { bytes } = caseNamed(import.meta.url, "longkeys");
  assert.ok(bytes.length > 65536);
  await assert.rejects(m.canonFetchHead(async () => bytes), { message: caseNamed(import.meta.url, "text.fetchLength").want });
});

test("a whole file read row by row, and each hostile mutant and prefix of it, gives binwire.Verdict's TypeScript-mode verdict", async () => {
  assert.ok((await runCases(import.meta.url)) > 0);
});
