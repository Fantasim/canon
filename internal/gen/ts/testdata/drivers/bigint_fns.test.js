import { test } from "node:test";
import * as assert from "node:assert/strict";
import {
  CanonEvalError, accounts, accountScaled, accountViaDoubled, accountOrFive, accountViaSlow, accountViaPairs, spareTwice, spares, accountViaTwice, accountLineOf, accountCopied, accountMarked,
  mulDiv, limit, limits, tierCap, keepOf, viaNarrow, growBack, viaSmall, viaCap, rateOf, vaultOf, later, ratio, mixed,
  sized, shown, sumAll, upTo, maybe,
} from "./bigint_fns/features/a/a.js";

function code(f) {
  try {
    f();
    return "";
  } catch (e) {
    if (e instanceof CanonEvalError) return e.code;
    throw e;
  }
}

const P53 = 2n ** 53n;
const P60 = 2n ** 60n;
const [rich, wide] = accounts;

test("every kind of @ts(bigint) fn computes past 2^53 exactly (DECISIONS 540, 581)", () => {
  assert.equal(mulDiv(2n ** 40n, 2n ** 20n, 2n ** 10n), 1125899906842624n);
  assert.equal(mulDiv(3037000499n, 3037000499n, 1n), 9223372030926249001n);
  assert.equal(code(() => mulDiv(2n ** 62n, 2n, 1n)), "E4101");
  assert.equal(accountScaled(rich, 7n), 8070450532247933n);
  assert.equal(limit(), 9007199254740993n);
  assert.deepEqual([...limits()], [9007199254740995n, null]);
  assert.equal(rich.doubled, 2n * P60);
  assert.equal(rich.per.low, P60);
  assert.equal(rich.per.high, 2n * P60);
  assert.equal(tierCap(-2n), 4611686018427387902n);
  assert.equal(tierCap(3n), 4611686018427387907n);
  assert.equal(code(() => tierCap(4n)), "E3204");
  assert.equal(code(() => tierCap(2n ** 63n)), "E3201");
  const line = accountLineOf(rich, 2n);
  assert.deepEqual([line.amount, line.cents, line.wait], [6, 2n * P60, 2000]);
  assert.equal(upTo(10n, 2n ** 56n), 3963167672086036480n);
  assert.equal(maybe(3037000499n), 9223372030926249001n);
  assert.equal(maybe(0n), null);
  assert.equal(shown(2n ** 31n, 2n ** 31n), "4611686018427387904!");
  assert.equal(sumAll([2n ** 62n, 2n ** 62n - 1n]), 2n ** 63n - 1n);
  assert.equal(code(() => sumAll([2n ** 62n, 2n ** 62n])), "E4101");
  assert.equal(code(() => sumAll([2n ** 63n])), "E3201");
});

test("Duration positions are bigint milliseconds, checked against the Duration range (ADR-0027 §11.1)", () => {
  assert.equal(later(9223372036854n, 1000n), 9223372036854n);
  assert.equal(code(() => later(9223372036855n, 1n)), "E3201");
  assert.equal(code(() => later(9223372036854n, 2000n)), "E3201");
  assert.equal(ratio(3n, 2n), 1.5);
  assert.equal(code(() => ratio(1n, 0n)), "E4102");
});

test("the built-ins of a @ts(bigint) fn give Int's values (ADR-0027 §11.1)", () => {
  assert.equal(mixed(2n ** 40n, -7n, -2.5), 9895604649950n);
  assert.equal(sized(100n, 9n), 109n);
  assert.equal(code(() => sized(32767n, 9n)), "E3201");
  assert.equal(code(() => sized(32768n, 0n)), "E3201");
  assert.equal(code(() => sized(1n, 10n)), "E3204");
});

test("values cross between numbers and bigints only at a @ts(bigint) fn's edges (CONFORMANCE.md §4, DECISIONS 597)", () => {
  // a number field read entering bigints: safe, then unsafe (E8303 on entry)
  assert.equal(accountScaled(wide, 1n), 1099511627776n);
  assert.equal(code(() => accountScaled({ ...rich, balance: 2 ** 60 }, 7n)), "E8303");
  assert.equal(code(() => accountScaled({ ...rich, bonus: 2 ** 60 }, 7n)), "E8303");
  // a number method's result entering bigints, exact past 2^53 once inside
  assert.equal(accountViaTwice(wide, 4096n), 9007199254740992n);
  // a bigint method's result read by a number fn: safe, then unsafe
  assert.equal(accountViaDoubled(wide, 1), 11);
  assert.equal(code(() => accountViaDoubled(rich, 1)), "E8303");
  // a public number method reading a @ts(bigint) method passes its result as a number, none staying none (DECISIONS 597)
  assert.equal(accountOrFive(wide, 2), 10);
  assert.equal(accountOrFive(rich, 2), 4);
  assert.equal(code(() => accountOrFive({ ...rich, ow: 2n ** 60n }, 1)), "E8303");
  assert.equal(accountViaSlow(wide, 2), 6000);
  assert.equal(accountViaPairs(wide, 1), 1099511627782);
  assert.equal(code(() => accountViaPairs(rich, 0)), "E8303");
  assert.equal(spareTwice(null, 1), 7);
  assert.equal(spareTwice(spares[0], 2), 12);
  assert.equal(code(() => spareTwice(spares[1], 1)), "E8303");
  // an argument to a number fn, checked where it is written: before the next argument's and the callee's checks
  assert.equal(keepOf(P53 - 1n), P53 - 1n);
  assert.equal(code(() => keepOf(P53)), "E8303");
  assert.equal(code(() => keepOf(-P53)), "E8303");
  assert.equal(viaNarrow(5n, 3n), 14n);
  assert.equal(code(() => viaNarrow(200n, 2n)), "E3201");
  assert.equal(code(() => viaNarrow(200n, 2n ** 30n)), "E8303");
  // a bigint fn's result returned to a number caller
  assert.equal(growBack(2 ** 42), 2 ** 52 + 1);
  assert.equal(code(() => growBack(2 ** 43)), "E8303");
  // a number lookup's result entering bigints, its argument leaving them
  assert.equal(viaSmall(3n), 90n);
  assert.equal(code(() => viaSmall(4n)), "E3204");
  assert.equal(code(() => viaSmall(P53)), "E8303");
  // a bigint lookup called from numbers
  assert.equal(code(() => viaCap(0)), "E8303");
  assert.equal(code(() => viaCap(9)), "E3204");
  // a bigint key crosses nothing: an unsafe key matches no safe one
  assert.equal(rateOf(1n), 7n);
  assert.equal(rateOf(P53 + 1n), -1n);
  assert.equal(rateOf(3n), -1n);
  assert.equal(vaultOf(9007199254740993n), 2n ** 62n);
  assert.equal(vaultOf(9007199254740992n), 0n);
  // a number field of a record a bigint fn builds: canonNum before the field's own checks
  assert.equal(code(() => accountLineOf(wide, 2n ** 13n)), "E8303");
  assert.equal(code(() => accountLineOf(wide, -(2n ** 13n))), "E8303");
  assert.equal(code(() => accountLineOf(wide, -1n)), "E3204");
  // a record copied by a bigint fn, and one it builds
  const copied = accountCopied(rich, 1n);
  assert.deepEqual([copied.amount, copied.cents, copied.wait], [1, P60, 0]);
  const built = accountCopied(rich, -3n);
  assert.deepEqual([built.amount, built.cents, built.wait], [0, -3n, 0]);
  // a number list read: its elements entering bigints, its index leaving them
  assert.equal(accountMarked(wide, 0n, 2n), 27021597764222974n);
  assert.equal(code(() => accountMarked(wide, P60, 1n)), "E4002");
  assert.equal(code(() => accountMarked({ ...wide, marks: [2 ** 60] }, 0n, 1n)), "E8303");
});
