import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openRows } from "./letpath_reader/features/lrd/lrd.js";
import { decodeBox } from "./letpath_reader/features/lrt/lrt.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./letpath_reader/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("a let-path ref is a key only for a data file's reader, own or in another package's class; the file is checked whole (CODEGEN.md §5.8, §2.8)", () => {
  const rows = openRows(bytes("rows.cbin"));
  assert.equal(rows.find("r").t, "x");
  assert.equal(rows.find("r").c.t, "y");
  assert.throws(() => openRows(flip(bytes("rows.cbin"))).all, /^Error: rows\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});

test("a types file's decoder of another package's class reads its let-path keys unchecked (CODEGEN.md §5.8)", () => {
  assert.equal(decodeBox({ c: { p: "q", t: "zz", k: "zz", s: "zz" } }).c.t, "zz");
  assert.throws(() => decodeBox({ c: { p: "zz", t: "y", k: "d", s: "b" } }), /c\.p: no entry zz$/);
});
