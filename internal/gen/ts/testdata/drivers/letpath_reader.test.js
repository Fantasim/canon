import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { parseRows } from "./letpath_reader/features/lrd/lrd.js";
import { decodeBox } from "./letpath_reader/features/lrt/lrt.js";

const good = readFileSync(new URL("./letpath_reader/json/rows.json", import.meta.url), "utf8");

// Each case replaces one key with zz: the field, then what the load gives.
const cases = [
  ["p", '"p": "p"', "rows.json: rows[0].p: no entry zz"],
  ["t", '"t": "x"', null],
  ["k", '"k": "c"', null],
  ["s", '"s": "a"', null],
  ["c.p", '"p": "q"', "rows.json: rows[0].c.p: no entry zz"],
  ["c.t", '"t": "y"', null],
  ["c.k", '"k": "d"', null],
  ["c.s", '"s": "b"', null],
];

test("a let-path ref is a key only for a data file's loader, own or in another package's class; the plain table ref keeps its check (CODEGEN.md §5.8, §2.8)", () => {
  assert.equal(parseRows(good).find("r").t, "x");
  for (const [field, from, err] of cases) {
    assert.ok(good.includes(from), field);
    const text = good.replace(from, from.replace(/"[^"]*"$/, '"zz"'));
    if (err === null) {
      assert.doesNotThrow(() => parseRows(text), field);
    } else {
      assert.throws(() => parseRows(text), { message: err }, field);
    }
  }
});

test("a types file's decoder of another package's class reads its let-path keys unchecked (CODEGEN.md §5.8)", () => {
  assert.equal(decodeBox({ c: { p: "q", t: "zz", k: "zz", s: "zz" } }).c.t, "zz");
  assert.throws(() => decodeBox({ c: { p: "zz", t: "y", k: "d", s: "b" } }), /c\.p: no entry zz$/);
});
