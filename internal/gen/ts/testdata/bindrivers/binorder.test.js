// BIN-24, D-BINVERDICT (TestBinaryOrder): where two faults meet, the TypeScript reader gives the first of BINARY.md
// §6's order, the text binwire.Verdict gives in TypeScript mode, each case pinned by the Go test; and bytes past
// 2^30 are `length` before any other check (§6.1 step 1).
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { runCases, verdict } from "./bincases.js";

test("two faults: the first in BINARY.md §6's order", async () => {
  assert.ok((await runCases(import.meta.url)) > 0);
});

test("a prefix longer than 2^30 bytes is length before notData", async () => {
  const m = await import("./o/features/o/o.js");
  const huge = new Uint8Array(32);
  Object.defineProperty(huge, "length", { value: 2 ** 30 + 8 });
  const { got } = verdict(m, "openElems", huge);
  assert.equal(got, "elems.cbin: 1073741832 bytes is no binary data file's length (a multiple of 8, at most 1073741824); rebuild or re-fetch the file");
  assert.ok(readdirSync(new URL(".", import.meta.url)).includes("cases.json"));
});

test("a head, then one chunk per load; a chunk not held and bytes of another length are refused; rows are kept", async () => {
  const m = await import("./o/features/o/o.js");
  const cases = JSON.parse(readFileSync(new URL("./cases.json", import.meta.url), "utf8"));
  const blob = readFileSync(new URL("./cases.bin", import.meta.url));
  const c = cases.find((x) => x.name === "many");
  const file = new Uint8Array(blob.subarray(c.at, c.at + c.len));
  const head = await m.canonFetchHead(async (start, end, chunk) => file.slice(start, Math.min(end, file.length)));
  const many = m.openMany(head.slice(0, m.canonHeadSize(head)));
  assert.equal(many.chunks, 2);
  const calls = [];
  const fetch = async (start, end, chunk) => {
    calls.push([start, end, chunk]);
    return file.slice(start, end);
  };
  await many.load(fetch, [300]);
  assert.deepEqual(calls, [[many.rangeOf(1).start, many.rangeOf(1).end, 1]]);
  const row = many.find(300);
  assert.equal(row.id, 300);
  assert.equal(many.find(300), many.at(300));
  assert.throws(() => many.find(0), (e) => e.message.startsWith("many.cbin: chunk 0 (bytes " + many.rangeOf(0).start + " to " + many.rangeOf(0).end + ") is not attached"));
  assert.throws(() => many.attach(0, file.slice(many.rangeOf(0).start, many.rangeOf(0).end + 1)), (e) => e.message.startsWith("many.cbin: chunk 0 is "));
  assert.throws(() => many.at(384), RangeError);
  await many.load(fetch);
  assert.equal(calls.length, 2);
  assert.equal(many.find(0), many.at(0));
  assert.equal(many.at(0), many.all[0]);
  assert.equal(many.all[300], row);
  assert.equal(many.indexOf(9999), -1);
  assert.equal(many.find(9999), null);
});
