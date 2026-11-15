import { test } from "node:test";
import * as assert from "node:assert/strict";

// DECISIONS 547 (D-TSBRAND) (CODEGEN.md §8.2): `instanceof CanonEvalError` holds with the class of any generated module, for an error any generated file throws.
const a = await import("./brand/a.js");
const b = await import("./brand/b.js");

function thrownBy(fn) {
  try {
    fn(1, 0);
  } catch (e) {
    return e;
  }
  throw new Error("no error thrown");
}

const errors = { a: thrownBy(a.divA), b: thrownBy(b.divB) };
const classes = { a: a.CanonEvalError, b: b.CanonEvalError };

for (const thrower of ["a", "b"]) {
  for (const klass of ["a", "b"]) {
    test("error of " + thrower + " is an instance of the class of " + klass, () => {
      assert.equal(errors[thrower] instanceof classes[klass], true);
      assert.equal(errors[thrower].name, "CanonEvalError");
      assert.equal(errors[thrower].code, "E4102");
    });
  }
}

test("a forged Error named CanonEvalError is not an instance", () => {
  const forged = new Error("E4101: x");
  forged.name = "CanonEvalError";
  forged.code = "E4101";
  assert.equal(forged instanceof a.CanonEvalError, false);
  assert.equal(forged instanceof b.CanonEvalError, false);
});

test("a plain object, a null-prototype object and a number are not instances", () => {
  for (const x of [{}, Object.create(null), 7, null, undefined]) {
    assert.equal(x instanceof a.CanonEvalError, false);
    assert.equal(x instanceof b.CanonEvalError, false);
  }
});
