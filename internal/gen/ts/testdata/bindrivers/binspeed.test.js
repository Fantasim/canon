// CODEGEN.md §8.3 (Bytes), ADR-0028 §10.4 (TestBinarySpeedPaths): a keyed list whose keys and strings are ASCII of every
// length up to 33 bytes, or not ASCII, is read by its key and by its position; the Go test wrote the keys and strings.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { caseNamed } from "./bincases.js";

const m = await import("./p/features/p/p.js");
const cases = JSON.parse(readFileSync(new URL("./cases.json", import.meta.url), "utf8"));
const spec = cases.find((c) => c.name === "speed");
const names = m.openNames(caseNamed(import.meta.url, "names").bytes);

test("every key is found, in place or encoded, and its row holds its string", () => {
  assert.equal(names.length, spec.keys.length);
  spec.keys.forEach((id, i) => {
    const row = names.find(id);
    assert.ok(row !== null, id);
    assert.equal(row.id, id);
    assert.equal(row.s, spec.path[i]);
    assert.equal(names.at(names.indexOf(id)), row);
  });
});

test("a key that a stored key is a prefix of, or extends, is not found", () => {
  for (const id of spec.keys) {
    for (const other of [id + "q", id.slice(0, -1) + "Q", id.slice(0, -1), "q" + id, ""]) {
      if (!other.isWellFormed() || spec.keys.includes(other)) continue; // a half of a surrogate pair is U+FFFD, a stored key
      assert.equal(names.find(other), null, JSON.stringify(other));
      assert.equal(names.indexOf(other), -1, JSON.stringify(other));
    }
  }
});

test("a lone surrogate is encoded as U+FFFD, the bytes the file holds", () => {
  assert.equal(names.find("\ud800").id, "�");
  assert.equal(names.find("k\ud800").id, "k�");
});
