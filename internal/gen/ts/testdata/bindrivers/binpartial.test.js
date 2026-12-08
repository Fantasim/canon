// BINARY.md §6.4, CODEGEN.md §8.3 (R6, A20; TestBinaryPartial): a keyed list of 3×256+17 rows is opened from its head, read
// one chunk at a time through a stub fetchRange that records its calls, and every refusal's text is the text the Go test wrote.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { caseNamed } from "./bincases.js";

const head = 65536;
const m = await import("./p/features/p/p.js");

// serve is a fetchRange over file that records each call in calls.
const serve = (file, calls) => async (start, end, chunk) => {
  calls.push([start, end, chunk]);
  return file.slice(start, Math.min(end, file.length));
};

const opened = async (calls) => {
  const { bytes } = caseNamed(import.meta.url, "rows");
  const first = await m.canonFetchHead(serve(bytes, calls));
  return { bytes, rows: m.openRows(first.slice(0, m.canonHeadSize(first))) };
};

test("canonFetchHead makes one call, for [0, 65,536), when the head is at most 65,536 bytes", async () => {
  const calls = [];
  const { bytes } = caseNamed(import.meta.url, "rows");
  const first = await m.canonFetchHead(serve(bytes, calls));
  assert.deepEqual(calls, [[0, head, -1]]);
  assert.ok(m.canonHeadSize(first) <= head);
});

test("canonFetchHead makes a second call, for [65,536, H), for a longer head (3,000 long string keys)", async () => {
  const calls = [];
  const { bytes } = caseNamed(import.meta.url, "longkeys");
  const first = await m.canonFetchHead(serve(bytes, calls));
  const size = m.canonHeadSize(first);
  assert.ok(size > head);
  assert.deepEqual(calls, [[0, head, -1], [head, size, -1]]);
  assert.equal(first.length, size);
  assert.equal(m.openLongkeys(first).chunks, 12);
});

test("load with one key issues exactly one more call, for that chunk's range, with its number", async () => {
  const calls = [];
  const { bytes, rows } = await opened(calls);
  assert.equal(rows.chunks, 4);
  const before = calls.length;
  await rows.load(serve(bytes, calls), [300]);
  const r = rows.rangeOf(1);
  assert.deepEqual(calls.slice(before), [[r.start, r.end, 1]]);
  assert.equal(rows.find(300).id, 300);
});

test("find of another chunk's key throws the notAttached text", async () => {
  const { bytes, rows } = await opened([]);
  await rows.load(serve(bytes, []), [300]);
  assert.throws(() => rows.find(0), { message: caseNamed(import.meta.url, "text.notAttached").want });
});

test("attach with one byte too many throws the attachLength text; with a bit flipped, the chunkChecksum text", async () => {
  const { bytes, rows } = await opened([]);
  const r = rows.rangeOf(0);
  const long = new Uint8Array(r.end - r.start + 1);
  long.set(bytes.subarray(r.start, r.end));
  assert.throws(() => rows.attach(0, long), { message: caseNamed(import.meta.url, "text.attachLength").want });
  const flipped = caseNamed(import.meta.url, "flip3");
  const last = rows.rangeOf(3);
  assert.throws(() => rows.attach(3, flipped.bytes.slice(last.start, last.end)), { message: flipped.want });
  assert.equal(rows.attached(3), false);
});

test("identity holds after load of every chunk", async () => {
  const { bytes, rows } = await opened([]);
  await rows.load(serve(bytes, []));
  assert.equal(rows.length, 785);
  for (let i = 0; i < rows.length; i++) {
    assert.equal(rows.at(i), rows.all[i], "at " + i);
    assert.equal(rows.find(i), rows.at(i), "find " + i);
    assert.equal(rows.indexOf(i), i, "indexOf " + i);
  }
});
