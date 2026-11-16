import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// CONFORMANCE.md §2.2, §2.5: each run of control-cases.json calls a translated fn of the generated module and compares its result, or the code and message of the CanonEvalError it throws.
const runs = JSON.parse(readFileSync(new URL("./control-cases.json", import.meta.url), "utf8"));
const module = await import("./" + runs[0].module);

for (const run of runs) {
  test(run.fn + " " + run.name, () => {
    let got, code = "", message = "";
    try {
      got = module[run.fn](...run.args);
    } catch (e) {
      if (!(e instanceof module.CanonEvalError)) throw e;
      code = e.code;
      message = e.message;
    }
    assert.equal(code, run.code);
    if (run.message !== "") assert.equal(message, run.message);
    if (code === "") assert.equal(got, run.want);
  });
}
