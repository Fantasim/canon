// The cases a Go test wrote beside its driver (CODEGEN.md §8.3, BINARY.md §6.4): each case's bytes opened by its
// data-mode module, a table's or keyed list's rows all read; the refusal's text, or "ok", is the verdict
// binwire.Verdict gives in TypeScript mode; the file the build wrote equals its baked copy, row for row; a case's object at
// its path has its keys, in order.
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// plain is a value as plain data: a map's entries, a container's rows, an object's own properties, so that two modules' values compare.
function plain(v) {
  if (v instanceof Map) return { map: [...v].map(([k, x]) => [plain(k), plain(x)]) };
  if (Array.isArray(v)) return v.map(plain);
  if (v !== null && typeof v === "object") {
    if (typeof v.at === "function" && "all" in v) return { rows: plain(v.all) };
    return Object.fromEntries(Object.keys(v).map((k) => [k, plain(v[k])]));
  }
  return v;
}

// verdict is what opening bytes with the opener of module m, then reading every row, gives: "ok" and the value, or the refusal's text.
export function verdict(m, open, bytes) {
  try {
    const value = m[open](bytes);
    if (typeof value.attach === "function") void value.all;
    return { got: "ok", value };
  } catch (e) {
    return { got: e instanceof Error ? e.message : String(e) };
  }
}

// runCases runs every case of the cases file beside the driver at url.
export async function runCases(url) {
  const cases = JSON.parse(readFileSync(new URL("./cases.json", url), "utf8"));
  const blob = readFileSync(new URL("./cases.bin", url));
  for (const c of cases) {
    if (c.open === "") continue; // a text a driver reads by name, no file
    const m = await import(new URL(c.module, url).href);
    const { got, value } = verdict(m, c.open, new Uint8Array(blob.subarray(c.at, c.at + c.len)));
    assert.equal(got, c.want, c.name);
    if (c.keys !== undefined) assert.deepEqual(Object.keys(c.path.reduce((x, step) => x[step], value)), c.keys, c.name);
    if (c.baked !== undefined && got === "ok") {
      const baked = (await import(new URL(c.baked, url).href))[c.value];
      assert.deepEqual(plain(value), plain(baked), c.name);
      assert.ok(Object.isFrozen(typeof value.attach === "function" ? value.all[0] ?? {} : value), c.name);
    }
  }
  return cases.length;
}

// caseNamed is the case of that name of the cases file beside the driver at url: its verdict text and its bytes.
export function caseNamed(url, name) {
  const cases = JSON.parse(readFileSync(new URL("./cases.json", url), "utf8"));
  const blob = readFileSync(new URL("./cases.bin", url));
  const c = cases.find((x) => x.name === name);
  assert.ok(c !== undefined, name);
  return { want: c.want, bytes: new Uint8Array(blob.subarray(c.at, c.at + c.len)) };
}
