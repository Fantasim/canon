import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as baked from "./features/binary/expected/binary/out/ts/binary.js";
import * as web from "./features/binary/expected/binary_web/binary.js";
import { canonFetchHead } from "./features/binary/expected/binary_web/binary.js";

// ADR-0028 §10.2 (EX-BINARY), CODEGEN.md §8.3: the acceptance package's TypeScript data reader, behind a stub
// fetchRange that counts its requests; and the baked copy against the data copy, row for row.
const dir = "./features/binary/expected/binary/out/data/";
const read = (name) => new Uint8Array(readFileSync(new URL(dir + name + ".cbin", import.meta.url)));
const headBytes = 65536;
const lastRow = 3 * 256 + 17 - 1;

// stub is a fetchRange over bytes that records every request: [start, end, chunk].
function stub(bytes) {
  const requests = [];
  const fetchRange = async (start, end, chunk) => {
    requests.push([start, end, chunk]);
    return bytes.slice(start, end);
  };
  return { requests, fetchRange };
}

test("binary: a row by id costs the head and exactly one chunk: 2 requests (CODEGEN.md §8.3)", async () => {
  const { requests, fetchRange } = stub(read("big"));
  const big = web.openBig(await canonFetchHead(fetchRange));
  assert.equal(requests.length, 1);
  assert.deepEqual(requests[0], [0, headBytes, -1]);
  await big.load(fetchRange, [300]);
  assert.equal(requests.length, 2);
  const { start, end } = big.rangeOf(1);
  assert.deepEqual(requests[1], [start, end, 1]);
  const row = big.find(300);
  assert.equal(row.n, 300);
  assert.equal(requests.length, 2);
  assert.equal(big.attached(1), true);
  assert.equal(big.attached(2), false);
  assert.equal(big.attached(3), false);
  assert.equal(big.chunks, 4);
});

test("binary: a row of the last, partial chunk fetches the head and that chunk only; the same row again fetches nothing and is the same object; find(k) === at(i)", async () => {
  const bytes = read("big");
  const { requests, fetchRange } = stub(bytes);
  const big = web.openBig(await canonFetchHead(fetchRange));
  await big.load(fetchRange, [lastRow]);
  assert.equal(requests.length, 2);
  assert.equal(big.chunkOf(lastRow), 3);
  assert.deepEqual(requests[1], [big.rangeOf(3).start, big.rangeOf(3).end, 3]);
  assert.ok(big.rangeOf(3).end - big.rangeOf(3).start < big.rangeOf(2).end - big.rangeOf(2).start);
  const first = big.find(lastRow);
  assert.equal(first.n, lastRow);
  assert.equal(big.find(lastRow), first);
  assert.equal(big.at(big.indexOf(lastRow)), first);
  assert.equal(requests.length, 2);
  await big.load(fetchRange, [lastRow]);
  assert.equal(requests.length, 2);
  assert.equal(big.find(lastRow), first);
});

test("binary: a row of a chunk not attached throws E8154 notAttached; attach given the wrong length throws attachLength", async () => {
  const { requests, fetchRange } = stub(read("big"));
  const big = web.openBig(await canonFetchHead(fetchRange));
  assert.throws(() => big.at(600), /^Error: big\.cbin: chunk 2 \(bytes \d+ to \d+\) is not attached: fetch those bytes and attach\(2, bytes\) them, or await load\(fetchRange\) first$/);
  assert.throws(() => big.find(300), /^Error: big\.cbin: chunk 1 \(bytes \d+ to \d+\) is not attached: fetch those bytes and attach\(1, bytes\) them, or await load\(fetchRange\) first$/);
  assert.throws(() => big.attach(1, new Uint8Array(8)), /^Error: big\.cbin: chunk 1 is \d+ bytes, and attach was given 8: give it exactly rangeOf\(1\) of the file, uncompressed$/);
  assert.equal(requests.length, 1);
  assert.equal(big.attached(1), false);
});

test("binary: a server that ignores Range is refused by canonFetchHead (E8154 fetchLength)", async () => {
  const bytes = read("big");
  await assert.rejects(
    canonFetchHead(async () => bytes.slice(0, bytes.length - 8)),
    /^Error: .*: fetchRange\(0, 65536\) gave \d+ bytes: serve the file with Range requests and no content coding, or split it at deploy$/,
  );
});

// rows is every row of a table or keyed list, in file order.
const rows = (table) => table.all.map((r) => r);

// firstDiff is the path of the first field where a and b differ, or "" when they are equal: objects by their own keys,
// arrays by index, maps by entry order, everything else by Object.is.
function firstDiff(a, b, path) {
  if (a instanceof Map && b instanceof Map) {
    if (a.size !== b.size) return path + ".size";
    const [ea, eb] = [[...a], [...b]];
    for (let i = 0; i < ea.length; i++) {
      const d = firstDiff(ea[i][0], eb[i][0], `${path}{key ${i}}`) || firstDiff(ea[i][1], eb[i][1], `${path}{${String(ea[i][0])}}`);
      if (d) return d;
    }
    return "";
  }
  if (typeof a === "object" && a !== null && typeof b === "object" && b !== null) {
    const [ka, kb] = [Object.keys(a), Object.keys(b)];
    if (ka.length !== kb.length || ka.some((k, i) => k !== kb[i])) return `${path}.keys(${ka} | ${kb})`;
    for (const k of ka) {
      const d = firstDiff(a[k], b[k], Array.isArray(a) ? `${path}[${k}]` : `${path}.${k}`);
      if (d) return d;
    }
    return "";
  }
  return Object.is(a, b) ? "" : `${path}: ${String(a)} != ${String(b)}`;
}

test("binary: the baked copy and the data copy read the same data, row by row, field by field", () => {
  for (const [name, bakedTable, open] of [
    ["big", baked.big, web.openBig],
    ["capped", baked.capped, web.openCapped],
    ["levels", baked.levels, web.openLevels],
    ["items", baked.items, web.openItems],
  ]) {
    const data = open(read(name));
    assert.equal(data.length, bakedTable.length, name);
    assert.equal(firstDiff(rows(data), rows(bakedTable), name), "");
    for (let i = 0; i < data.length; i++) {
      assert.equal(data.at(i), data.find(data.at(i)[name === "items" ? "id" : name === "capped" ? "k" : "n"]), `${name}: find(k) === at(${i})`);
    }
  }
  assert.equal(firstDiff(web.openScalars(read("scalars")), baked.scalars, "scalars"), "");
  assert.equal(firstDiff(web.openTree(read("tree")), baked.tree, "tree"), "");
});

test("binary: a retired entry and a cross-package coded ref are read by key", () => {
  const items = web.openItems(read("items"));
  assert.equal(items.find("lost").retired, true);
  assert.equal(items.find("sword").badge, "champion");
  assert.equal(items.find("nothing"), null);
});
