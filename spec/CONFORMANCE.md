# Canon conformance tests

Version: **0.1 (draft)**, companion to [SPEC.md](../SPEC.md) §9.4 and §15.6. Normative.

An `export fn` with a runtime input is **translated** into Go, C++ and TypeScript (SPEC §9.4). This
document fixes what a translated function may contain, what the translation must compute (including
every error), how `canon check` and `canon build` pick the input vectors of the generated
conformance tests, and the test files themselves. Names, files and the pure-function shape come from
[CODEGEN.md](CODEGEN.md) §5.10.

"Must" and "is an error" are requirements on the compiler. Codes are listed in
[§8](#8-diagnostics).

---

## Contents

1. [Principle](#1-principle)
2. [What a translated function may contain](#2-what-a-translated-function-may-contain)
3. [Operations and their errors](#3-operations-and-their-errors)
4. [TypeScript integers](#4-typescript-integers)
5. [Float exactness](#5-float-exactness)
6. [Vector selection](#6-vector-selection)
7. [Test files](#7-test-files)
8. [Diagnostics](#8-diagnostics)
9. [Binary data readers](#9-binary-data-readers)

---

## 1. Principle

- The Canon evaluator is the reference. A translation is correct when, for every input, it
  returns the value the evaluator returns, or signals the error the evaluator reports, with the
  same code.
- Each Canon operation of the body becomes **exactly one** call of a checked helper (§3), in the
  evaluator's order. So the first error of a translation is the evaluator's first error.
- The translation is emitted once, as a **pure function** of the fields it reads, its
  parameters and the baked values it reads by key. The public method and the conformance test both call it (SPEC §9.4, GO-02).
- A test compares codes, never messages.
- The C target translates no function (CODEGEN.md §8a, `E8019` `CTranslatedFn`, DECISIONS 730); its integer-parameter
  lookups check their arguments as §2.3 does.

---

## 2. What a translated function may contain

### 2.1 Signature

| | Allowed | Otherwise |
|---|---|---|
| parameters | scalars (`Bool`, every integer type, `Float`, `Float32`, `String`, `Duration`, enums); `T?` and `[T]` of a scalar `T`; a record, `R?` or a variant (*structured*, read as `self` is, §2.3) | `E9006`: a map or a dependent map (`map`); `[T]?` or a list of anything else, keyed lists included (`list`, DECISIONS 526); a `ref` (`ref`); `V?`, assets, tables, other dependent types (`param`) |
| return type | scalars and `ref T` (as its key), a record of §2.6, and optionals of these | `E9004` |
| refinements | ranges on numbers and durations; sized integers; `Float32`; a list parameter's element count; the same on a returned record's fields | `E9007` (`where`, regex, `String` length) |

`E9006` names its way out for each kind (ERRORS.md). A structured parameter of another package is
read through its public getters, as is the rest of a path of `self` that enters another package's record. A parameter `E9006` refuses is the function's finding: its uses in the body report nothing more (TYPES.md §1).

A translated method, and a translated function with a structured parameter, must be called by at
least one `test` of its package: the calls give the conformance test its receivers and structured
values (`E9008`, §6.1).

Only a code emit (`go`, `cpp` in a mode other than `defines`, `ts`; a `cpp` emit whose mode `check` refused does not count, DECISIONS 700) translates a function, so
vectors, `E9008` and `E9009` apply only to a package with at least one of them. A package emitted only to `json` or `view` has no
translated function and no conformance file (§7.1).

### 2.2 The portable subset

SPEC §9.4 lists the constructs. Precisely:

- **Statements:** `let` and `var`, with or without a written type; assignment to a `var` (`x = e`,
  `x += e`, `x -= e`, `x *= e`, `x /= e`; `x op= e` is `x = x op e`, `x` read first, EVALUATION.md
  §4.1); `if` / `else if` / `else`; `match` and `for` (§2.5); `break`, `continue`; `return`. Every
  path returns. A written type and every assignment convert the value to the local's type as a
  storage point does (EVALUATION.md §4.3): its sized type or `Duration` range (`E3201`), its
  `Float32` rounding (`E3202`), its range refinement (`E3204`). A `var` without a written type has
  its initializer's type, refinement included (TYPES.md §12.7): after `var x = n` with `n:
  Int(0..=10)`, `x = x + 100` is `E3204`. A `var`, or a `let` with a written type, whose type carries a
  refinement no translation checks (`where`, a regex, a length, an asset) is `E9001`, and so is one
  whose type is a list with a refined or sized element type (`let xs: [Int(0..=9)] = ys`, `var xs:
  [Int8] = ys`): elements are checked only for a list parameter, on entry (§2.3); a `let`
  without a written type stores nothing and is never refused for its type (DECISIONS 575).
- **Expressions:** literals of the allowed types (a duration literal is its millisecond count); `if
  … else …` expressions; `and`, `or`, `not`; `none`; `??` on any optional value; `== none` and `!=
  none` (on a value never none, a parameter, a local or a read folds to its constant, and any other
  operand is `E9001` `construct`: folding it would drop its own errors; DECISIONS 590); an optional
  local; `match` expressions (§2.5).
- **Arithmetic:** `+ - * /` and unary `-` on integers, `Float`, `Float32` and `Duration`, and `%` on integers, as typed by
  TYPES.md (`Duration * Int`, `Int * Duration`, `Duration / Int`, `Duration / Duration → Float`; two `Float32`s compute in binary32, a mixed pair in `Float`, TYPES.md §7.3);
  every integer type computes as `Int` (TYP-03).
- **Comparisons:** `== != < <= > >=` on numbers and durations; `==` and `!=` on `Bool`, `String`
  and enums; `< <= > >=` on `ordered` enums; `is` on a variant-typed path of `self` (the pure
  function receives the case kind).
- **Functions:** `Float(x)`, `Float32(x)`, `Int(f)`, `min`, `max` (two or more arguments), `abs`, `clamp`,
  `floor`, `ceil`, `round`, `sqrt`, `pow` with an `Int` exponent, `bitAnd`, `bitOr`, `bitXor` (two or more arguments), `bitNot`, `shiftLeft`, `shiftRight`.
- **Templates:** `"…{x}…"` where every `x` is a `String`, an integer, an enum (written by its Canon name), a `Bool` (`true` or `false`), a `ref` into a public table `let` (its key), a `Float`, a `Float32` or a `Duration`, written in its canonical text (STDLIB.md §9.1–§9.3; a `Float32` by its static type, with binary32 digits); an integer or a float of either width may carry any format spec of STDLIB.md §9.5. Every step of that text is defined on the exact value, so each target writes the evaluator's bytes (§3).
- **Reads:** paths of `self` and of each structured parameter through record fields, optional records
  and cases, ending on a scalar, a list of scalars or a variant; a precomputed method read like a
  field; an optional record path compared with `none` is read as its presence (`false` where an optional step
  is none or a case step does not hold, §2.3); enum members. A list
  is read only with no optional step: one read through an optional step or a case, narrowed or not,
  is `E9006` `read` (DECISIONS 526, 590).
- **Lists:** `xs.len()` and `xs[i]` (§3) on a list parameter or read; `for x in xs` (§2.5)
- **Records:** a record literal or a record path of `self` or of a structured parameter, as the
  returned value or a field of one (§2.6)
- **Calls** to other export fns of the same package: a translated one that does not lead back to the
  caller (its pure function is called; recursion, direct or through other translated functions, is
  `E9001`, §2.5), a precomputed method of `self` (its value is a constant of the receiver, read like a
  field: a vector takes it from the evaluator, as it takes the fields), a lookup function
  (called; it is baked data; an integer argument is checked as its parameter declares, CODEGEN.md §5.10);
  arguments of the allowed scalar, optional and list types, a list argument's element type being the
  parameter's exactly, up to refinements: the same scalar type, width and signedness, or the same
  enum (converting a list is computation over it: `E9001` `list`, at the argument, as anywhere a
  list value meets a type of another element: an `if`, `match` or `??` branch, a `let` or `var` with
  a written type, an assignment); the element's range and the list's count may differ, the
  callee checking them on entry (§2.3); never a record, variant or ref value.
- **Key reads** of a public top-level `let` of the same package whose type is a `table`, a keyed list or a map with `String`, integer or enum keys (531): `c[k]` followed by `.f` steps through fields that are neither optional, refs nor collections, ending in a value of the allowed types (a missing key is `E4002`, STDLIB.md §5, §6); `c.get(k)`, or `c.find(k)` on a table or keyed list, followed by `?.f` and `.f` steps and closed by `?? d`, which is `d` when the key or a step is absent; `c.hasKey(k)` on a table or keyed list, `c.contains(k)` and `k in c` on a map. `k` is an expression of the key type (an `if`, `match` or `??` giving one included, though `in` checks it as the optional key). Only a `baked` emit holds the value (TypeScript `embedded` too): a `data` emit is `E8013`, a `types` emit `E8014`, a baked emit whose `values` leaves `c` out `E8019` (CODEGEN.md §5.10). Another package's value, or a `local` one, is `E9001`. A key read whose path steps through a `@ts(bigint)` field, or into a keyed list whose key field is `@ts(bigint)`, is `E9006` `bigintRead` outside a `@ts(bigint)` function (595).

Everything else is `E9001`, naming the construct: `while`, a `for` over anything but a range written
in its header or a list parameter or read, element assignment (`x[i] = e`), an expression statement
(a `match` arm's included), a pattern binding a name (`c(x)`), recursion, lambdas, comprehensions,
collection literals, indexing other than a list's `xs[i]` and the key reads above, every collection
method but a list's `len()` (a list's others: `list`), every string and graph method, a record,
variant or ref value used other than through its fields, returned or copied (`record`), `x!`,
`String(x)`, `pow` with a `Float` exponent, ordering on `String`, calls to non-exported functions,
`load`, `fail`, `warn`, `E.members`, `F(a).members` and `F(a).typeName` (TYPES.md §4.3, DECISIONS
306). These are exactly the constructs whose behaviour differs across targets or needs a runtime
library.

The way out is the build: an `export fn` whose parameters are all finite (SPEC §9.4: `Bool`, enums, refs into a table and, at package level, integers bounded on both sides) and hold at most 8,192 combinations is computed at build time with the whole language, `pow` with a real exponent and collections included, and ships as a lookup table, which a translated body may call (DECISIONS 305, 414, 529). Logic that needs a construct above over runtime values stays outside translated functions.

### 2.3 The pure function

Its parameters, in order: one per distinct path the body reads, of `self` (field declaration order,
depth first; `self_` prefixed when the name equals a declared parameter's or a structured read's),
then of each structured parameter in parameter order (`<param>_<path>`; the parameter itself
`<param>`), then the other declared parameters. A read whose name a local or a parameter of the body already takes is refused (`E9001` `name`): rename the local or the parameter. A read whose name another read takes (`self.a_b` and `self.a.b`) is refused (`E9001` `readName`): rename one of the fields they read. These two are judged only when the body has no other refusal, so they appear on a later run, once the others are fixed.
Types: every integer is `int64` / `int64_t` / `number`; `Float` is `float64` / `double` / `number` and `Float32` is `float32` / `float` / `number` (a binary32 value); `Duration` is milliseconds in `int64` / `int64_t` / `number`; `String` is
`string` / `std::string_view` / `string`; enums are the enum type. An optional read `T?` is `(x T,
xOk bool)` in Go, `std::optional<T>` in C++, `T | null` in TS. `[T]` is `rt.List[T]` /
`const std::vector<T>&` / `ReadonlyArray<T>`, `T` the getter element type; `T?` is `(x T, xOk bool)`
/ `std::optional<T>` / `T | null`; a presence read is `bool`/`bool`/`boolean`, `false` where an
optional step is none or a case step does not hold; a read through an optional step or a case is
optional.

**On entry**, for each parameter in order:

1. representability: in TypeScript, every integer parameter, integer read (of `self` or of a
   structured parameter) and integer element of a list parameter must be a safe integer (`E8303`,
   §4); in every target a `Float` or `Float32` parameter or list element must be finite (`E4104`); in
   TypeScript, which has one number type, a `Float32` parameter of the pure function, a read
   included, is first rounded to binary32 (`canonFround`), and is `E4104` when that is not finite
   (DECISIONS 588);
2. the declared parameter's sized type (`E3201`; for a `Duration`, the range ±9 223 372 036 854 ms
   of TYPES.md §7.2, also `E3201`), then its range refinement (`E3204`), the order in which
   EVALUATION.md §4.3 checks a stored value. A list parameter is checked element by element, each
   element's sized type then its range refinement, then the list's element count refinement
   (`E3204`); an optional parameter is checked only when present. Values read from `self` or from a
   structured parameter are not checked: they were validated at build time. An enum a `types` emit
   opens is the exception (a decoder keeps a member the build does not know), so a translated
   function never takes or reads one (`E8019` `OpenEnumFn`, DECISIONS 365).

Reads come first, then the declared parameters, in order. The order is per parameter: one parameter
passes steps 1 and 2 before the next is checked. The Go, C++ and TypeScript translations and the
evaluator's TS mode (§4) all follow it (DECISIONS 311).

**On exit**, the result's sized type or `Duration` range (`E3201`) and range refinement (`E3204`)
are checked; a `Float` value returned as a `Float32` result is rounded to nearest-even binary32, and one that overflows is `E3202`; a `Float32` value is returned as it is; a sized result is narrowed after the check. The public method converts its arguments to the pure types (sized integers widen, Go `time.Duration`
becomes `rt.DurationToMs(d)`) and converts the result back; the public function of a package-level fn split only for its result (CODEGEN.md §5.10, DECISIONS 644) takes the pure types and passes them unconverted, converting only the result.

**Width conversions.** A float passed, returned or bound where the other width is expected converts as TYPES.md §6.2 says, at that point, in evaluation order: a `Float` argument of a `Float32` parameter of a called translated or lookup function is rounded (`ToFloat32`, `E3202`) at the argument, before the next argument is evaluated and before the call, and the callee's entry checks the rest (DECISIONS 587); a `Float32` widens explicitly (`float64(x)`, `static_cast<double>(x)`, nothing in TypeScript).

**Evaluation order.** Left to right, operands before their operator; `and`, `or`, `??` and `if`
evaluate only the branch taken. Go and TypeScript evaluate call arguments left to right. C++ does
not, so a C++ helper call with two or more arguments that can signal an error binds those arguments
to `const` locals first, in order:

```cpp
const int64_t t1 = canon::MulInt(a, b);
const int64_t t2 = canon::DivInt(c, d);
return canon::AddInt(t1, t2);
```

### 2.4 Signalling errors

| Target | The translation | The public method |
|---|---|---|
| Go | panics with `*rt.EvalError{Code, Message}` (`rt.Fail`) | lets the panic propagate |
| C++ | calls `canon::OnEvalError(code, message)`; if the handler returns, the helper returns `0` / `0.0` and the function carries on, starting no loop from then on (DECISIONS 19, 586) | returns whatever the function returns |
| TS | throws `CanonEvalError` (`.code`) | lets it propagate |

A key read whose key is absent signals `E4002`; in C++, if the handler returns, it yields its type's zero (`false`, `0`, `0.0`, `""`, the enum's first member, `0` ms) and the function carries on; a type with no zero (an empty enum) aborts there, as a lookup over an empty enum does. A lookup's integer argument outside its domain signals `E3201` or `E3204`; in C++, if the handler returns, the lookup reads the cell of the parameter's lower bound (CODEGEN.md §5.10).

The default C++ handler prints the error and calls `std::abort()`. A runtime installs its own with
`canon::SetEvalErrorHandler` (for example to log, count, and use the fallback value).

### 2.5 Control flow

Generated code has neither a step budget nor a call-depth limit (EVALUATION.md §3.3, §12), so a
translated function ends by construction and in bounded time: its loops are bounded `for`s, it never
recurses, and it has no `while`.

- **`match`** on an enum, a `Bool`, an optional of these, or a variant-typed read of `self` or of a
  structured parameter (§2.3; the pure function receives the case kind, as for `is`; DECISIONS 438).
  A pattern binding a name (`c(x)`; `c(_)` binds none) is `E9001`. A `match` on an optional tests
  presence first: when the value is absent the arm covering `none`, or `_`, runs; otherwise the
  value is matched as below. Exhaustiveness is TYPES.md §12.6's. Each target writes a `switch`
  (CODEGEN.md §5.10): one `case` label per member or case an arm names, in the arm's order, and the
  `_` arm as `default`. A `match` without `_` ends with a `default` that signals `E8304`: every
  member has its `case`, and every enum value a translated function holds is a member (parameters
  and reads take members only; literals, lookups and translated calls return members), so only a
  value made outside Canon (a C++ cast, a Go conversion of an `@codes` integer, an untyped
  TypeScript caller) reaches it, never a vector. A `match` on a `Bool` is written as an `if`. An arm
  that covers nothing (`W3601`) is not written.
- **`for`** over a range written in its header: `for i in a..b` runs its body for `i` = `a`,
  `a + 1`, …, `b − 1`; `for i in a..=b` up to `b`, and is `E4101` before its first iteration when
  `b` is the largest `Int` (TYPES.md §13.3). `a` and `b` are evaluated once, `a` first; when `a ≥ b`
  (`a > b` for `..=`) the body never runs. `i` is an `Int`, a fresh binding per iteration; `_` binds
  none. `for x in xs` over a list parameter or read runs its body once per element, in order, over
  the list as it was on entry.
- **Bounded work.** A `for`'s count is `max(0, hi − lo)` (`hi − lo + 1` for `..=`), where `lo` is
  the least value `a` can take and `hi` the largest value `b` can take: an integer literal is its
  value; a parameter, a read of `self`, a `var` with a written type its values are checked against
  and a call of an export fn span their type (a sized type's range intersected with its range
  refinement; `Int`'s is int64's); a `var` without one spans its type joined with its initializer's
  span, since nothing checks that initializer; a `let` spans its value, within its written type; a loop variable spans its range; unary `-`, `+`, `-`, `*`, `min`, `max`
  and `clamp` combine their operands' spans; `if`, `match` and `??` span all their branches;
  anything else spans its type, and an overflow spans int64. A `for` does its count times one plus
  its body's work, a body the sum of its statements' (the larger of an `if`'s or a `match`'s
  branches), and a call of a translated function that function's whole work; the work of a `for`'s
  own bounds counts with it; a `for` over a list
  counts one (its length is the input's); `xs.len()` spans its element-count refinement, else 0 to
  int64's largest. A `for` that no other `for` encloses may do at most **1,000,000**: a conformance
  vector spends at least one step per iteration (EVALUATION.md §12.1) and at most 1,000,000 (§6.5),
  so a larger worst case could never be checked. More is `E9010`, at the `for`. Only the code a
  function runs counts, for this rule and for recursion: statements dropped after a `return`,
  `break` or `continue`, a `match` arm no value reaches, and the inside of a construct `E9001`
  refused (a `for` whose bound or iterable is refused, with its body) do not, the last being judged
  once the construct is written another way; a refused arm that never completes still ends its
  block. Work done outside any `for` has no static limit: it is the sum of its calls' work, each of
  whose loops is limited, and `E9009` (§6.5) meets it when a vector reaches it. The limit holds for
  the inputs the entry checks admit (§2.3) and for receivers and structured values Canon validated;
  a C++ error handler that returns carries on outside it, so once a check or an operation of a call,
  or of a function it calls, has signalled, that call starts no `for`: a loop already running finishes, its inner loops and
  every later loop run no iteration (DECISIONS 586).
- **`break`** ends the innermost `for`, and **`continue`** starts its next iteration, from inside a
  `match` arm too.
- **Recursion** between translated functions is `E9001`, at every call that leads back to its caller
  (lookups and precomputed reads of `self` are data, not calls): a deep translated call overflows
  the target's stack, Node.js's near 7,500 frames, before the evaluator's 10,000. Write the
  repetition as a `for`, or compute it at build time.
- **`while`** is `E9001`; its message names `for` as the way out.

The inside of a refused construct (a `while` body, an arm whose pattern binds a name, a declaration of an uncheckable type, a `for` whose bound or iterable is refused) counts for neither rule; `E9001` itself stays syntactic and is reported there (DECISIONS 578).

### 2.6 Records a translated function builds

A record type `R`, of this package or another, is **buildable** when every field is a scalar of
§2.1, an optional scalar, or a buildable record or an optional one, and no field reaches `R` again;
any other field type, an asset included, is `E9004` `field`. A field refined other than by a range or a sized type is
`E9007` `field`; a runtime input field is `E9004` `input`; a stored export fn (precomputed or over
finite parameters) is `E9004` `stored`, since the make hook takes its results; a `check` is `E9004`
`check`, since a record built at run time is never checked (a `warn` is allowed).

A translated function returns a buildable record, or an optional one, written as a record literal
(typed or not) or copied from a record path of `self` or of a structured parameter, only as the
returned value, a branch of a returned `if` expression, or a field of such a literal. A copy is
field by field: its leaves are reads, an optional sub-record is its presence then its fields, and it
checks nothing. Outside a `@ts(bigint)` function, a copied leaf or a written field that is `@ts(bigint)` is `E9006` `bigintRead`, as its read is (540, 595). A record bound by `let`, passed, compared, spread or selected from a literal is
`E9001` `record`, and so is a call's record result or a `match` arm holding a record where a record
is returned: neither is a literal nor a copy (DECISIONS 590); a literal omitting a field whose default is computed is `E9001` `default`.

The written fields are computed in the order written, each checked when written as a storage point
(EVALUATION.md §4.3): sized type or `Duration` range (`E3201`), `Float32` rounding (`E3202`), range
refinement (`E3204`); an optional field only when present. The record is then built through its make
hook (CODEGEN.md §5.14) in declaration order, an unwritten field taking its constant default: Go
`*R`, C++ `R` by value (`std::optional<R>` for `R?`), TypeScript a frozen object. No exit check
follows (EVALUATION.md §8.1). A record a hook builds keeps a zero id (CODEGEN.md §5.14).

---

## 3. Operations and their errors

The helpers are in `rt` (Go), `canon_runtime.h` (C++) and the TS helper block (CODEGEN.md §6.3,
§7.4, §8.2). The evaluator must implement the same semantics; STDLIB.md and EVALUATION.md are
expected to agree with this table.

| Canon | Result | Error | Go | C++ | TS |
|---|---|---|---|---|---|
| `a + b`, `a - b`, `a * b` (Int, Duration) | exact | `E4101` if outside int64 | `rt.AddInt` `SubInt` `MulInt` | `canon::AddInt` … | `canonAdd` … |
| `a / b` (Int, Duration / Int) | truncated toward zero | `E4102` if `b == 0`; `E4101` for `INT64_MIN / -1` | `rt.DivInt` | `canon::DivInt` | `canonDiv` |
| `a % b` | sign of `a`; `x % -1` is `0` | `E4102` if `b == 0` | `rt.ModInt` | `canon::ModInt` | `canonMod` |
| `-a`, `abs(a)` | | `E4101` for `INT64_MIN` | `rt.NegInt` `AbsInt` | `canon::NegInt` `AbsInt` | `canonNeg` `canonAbs` |
| `min`, `max` (Int, Duration) | | none | builtin `min` `max` | `canon::MinInt` `MaxInt` | `Math.min` `Math.max` |
| `clamp(x, lo, hi)` (Int, Duration) | `min(max(x, lo), hi)` | `E4108` if `lo > hi` | `rt.ClampInt` | `canon::ClampInt` | `canonClamp` |
| `a + b`, `a - b`, `a * b`, `a / b` (Float) | IEEE 754 double, round to nearest | `E4104` if the result is NaN or infinite (`x / 0.0` included) | `rt.AddFloat` … `DivFloat` | `canon::AddFloat` … | `canonF(a + b)` … |
| `-a`, `abs(a)` (Float) | exact | none | `rt.NegFloat` `AbsFloat` | `canon::NegFloat` `AbsFloat` | `-a`, `Math.abs` |
| `min`, `max` (Float) | `-0.0 < +0.0` | none | `rt.MinFloat` `MaxFloat` | `canon::MinFloat` `MaxFloat` | `canonMinF` `canonMaxF` |
| `clamp` (Float) | `min(max(x, lo), hi)` with the rule above | `E4108` if `lo > hi` | `rt.ClampFloat` | `canon::ClampFloat` | `canonClampF` |
| `a + b`, `a - b`, `a * b`, `a / b` (two `Float32`s) | the binary32 operation: computed in binary64 from the operands and rounded once to nearest-even binary32 (§5) | `E4104` if the result is NaN or rounds to an infinity, a zero divisor included | `rt.AddF32` `SubF32` `MulF32` `DivF32` | `canon::AddF32` `SubF32` `MulF32` `DivF32` | `canonFround(a + b)` … |
| `-a`, `abs(a)` (Float32) | exact | none | `rt.NegF32` `AbsF32` | `canon::NegFloat` `AbsFloat` on widened operands, then `static_cast<float>(…)` | `-a`, `Math.abs` |
| `min`, `max` (Float32) | `-0.0 < +0.0` | none | `rt.MinF32` `MaxF32` | `canon::MinFloat` `MaxFloat` on widened operands, then `static_cast<float>(…)` | `canonMinF` `canonMaxF` |
| `clamp` (Float32) | as for `Float` | `E4108` if `lo > hi` | `rt.ClampF32` | `canon::ClampFloat` on widened operands, then `static_cast<float>(…)` | `canonClampF` |
| `sqrt(f)` (Float) | IEEE 754 square root, correctly rounded | `E4104` if `f < 0` | `rt.SqrtFloat` | `canon::SqrtFloat` | `canonSqrt` |
| `sqrt(f)` (Float32) | the binary64 root rounded once to binary32 (STDLIB.md §2.2) | `E4104` if `f < 0` | `float32(rt.SqrtFloat(float64(x)))` | `static_cast<float>(canon::SqrtFloat(x))` | `Math.fround(canonSqrt(x))` |
| `pow(f, n)` (`Int` `n`) | STDLIB.md §2.2's right-to-left powering | `E4104` if the result is infinite | `rt.PowFloat` | `canon::PowFloat` | `canonPow` |
| `bitAnd`, `bitOr`, `bitXor`, `bitNot` | two's complement over 64 bits; Go and C++ nest the two-argument helpers left to right, TypeScript makes one variadic call checked once (596) | none (TS: `E8303` when not safe) | `rt.BitAnd` `BitOr` `BitXor` `BitNot` | `canon::BitAnd` `BitOr` `BitXor` `BitNot` | `canonBitAnd` `canonBitOr` `canonBitXor` `canonBitNot`, or JS `&` `\|` `^` `~` (§4) |
| `shiftLeft(x, n)`, `shiftRight(x, n)` | STDLIB.md §2.5 | `E4109` unless `0 ≤ n ≤ 63` | `rt.ShiftLeft` `ShiftRight` | `canon::ShiftLeft` `ShiftRight` | `canonShiftLeft` `canonShiftRight`, or JS `<<` `>>` (§4) |
| `Float32(i)` | nearest binary32, ties to even, rounded once | none | `float32(i)` | `static_cast<float>(i)` | `Math.fround(i)` |
| `Float32(f)` (a `Float`) | nearest binary32, ties to even | `E4104` if it rounds to an infinity | `rt.Float32Of` | `canon::Float32Of` | `canonFround` |
| `Float(x)` of a `Float32`, a `Float32` operand of a mixed operation | exact | none | `float64(x)` | `static_cast<double>(x)` | `x` |
| `Float(i)` | nearest double (ties to even) | none | `rt.IntToFloat` | `canon::IntToFloat` | the number itself |
| `Int(f)` | truncated toward zero | `E4103` unless `-2^63 <= f < 2^63` | `rt.FloatToInt` | `canon::FloatToInt` | `canonToInt` |
| `floor(f)`, `ceil(f)` | | `E4103` as `Int(f)` | `rt.FloorFloat` `CeilFloat` | `canon::FloorFloat` `CeilFloat` | `canonFloor` `canonCeil` |
| `round(f)` | half away from zero | `E4103` as `Int(f)` | `rt.RoundFloat` | `canon::RoundFloat` | `canonRound` |
| `d1 / d2` (Duration) | `Float(d1) / Float(d2)` | `E4102` if `d2 == 0`; `E4104` | `rt.DivDuration` | `canon::DivDuration` | `canonDivDuration` |
| comparisons | IEEE for Float, and for two `Float32`s on their binary32 values (`-0.0 == 0.0`); enum order by declaration | none | native; an `ordered` enum without `@codes` compares `Position()` | native | native (enums through the file's private `<E>Index`, CODEGEN.md §5.2) |
| `x ?? y`, `and`, `or`, `not`, `if` | short-circuit | none | native | native | native |
| template | concatenation of the text of STDLIB.md §9: integers in decimal, enums by Canon name, `Float` and `Float32` in canonical form (§9.2; binary32 digits for a static `Float32`), `Duration` as a literal (§9.3), format specs as §9.5, `Bool` as `true`/`false`, a table `ref` as its key | none | `strconv.FormatInt`, `String()`, `rt.FloatText` `Float32Text` `FixedText` (a `Float32` widened exactly) `IntText` `HexText` `FormatSpec` `DurationText`, `strconv.FormatBool`, the id's `String()` (a baked or coded id; `string(r)` for a `string` id, CODEGEN.md §5.3) | `std::to_string`, `ToName`, `canon::FloatText` `FixedText` `IntText` `HexText` `FormatSpec` `DurationText`, `"true"`/`"false"`, `ToWire` (an enum id; a `std::string` id is its own text, CODEGEN.md §5.3) | `String(n)`, `<E>Names`, `String(x)`, `canonF32Text` `canonFixed` `canonIntFixed` `canonHex` `canonSpec` `canonDurationText` (in a `@ts(bigint)` function `canonIntFixedBig` `canonHexBig` `canonDurationTextBig`), `String(b)`, the id |
| sized type or `Duration` range of a parameter or result | | `E3201` | `rt.CheckIntWidth` | `canon::CheckIntWidth` | `canonCheckWidth` |
| range refinement of a parameter or result | | `E3204` | `rt.CheckIntRange` `CheckFloatRange` | `canon::CheckIntRange` `CheckFloatRange` | `canonCheckRange` |
| range refinement of a `Float32` parameter or result | its bounds binary32 values (TYPES.md §7.4), `..b` checking the binary32 just below `b` | `E3204` | `rt.CheckF32Range` | `static_cast<float>(canon::CheckFloatRange(x, lo, hi))`, the bounds written with binary64 digits | `canonCheckRange`, the bounds written with binary64 digits |
| `xs[i]` | element `i`; negative counts from the end (STDLIB.md §4.1) | `E4002` unless `-len ≤ i < len` | `rt.Index(xs, i)`, the element then `int64(…)` for a sized integer, `rt.DurationToMs(…)` for a `Duration` | `canon::At(xs, i)`, the element widened (`static_cast<int64_t>(…)` for a sized integer, `.count()` for a `Duration`) | `canonAt(xs, i)` |
| key read, key absent | | `E4002` | `rt.KeyNotFound` | `canon::KeyNotFound` | `canonKeyNotFound` |
| `xs.len()` | the element count | none | `int64(xs.Len())` | `static_cast<int64_t>(xs.size())` | `xs.length` |
| a field of a returned record (§2.6) | checked as a parameter is | `E3201`, `E3202`, `E3204` | `rt.CheckIntWidth`, `rt.ToFloat32`, `rt.CheckIntRange` `CheckFloatRange` | `canon::CheckIntWidth`, `canon::ToFloat32`, `canon::CheckIntRange` `CheckFloatRange` | `canonCheckWidth`, `canonF32`, `canonCheckRange` |
| a list's element count | | `E3204` | `rt.CheckIntRange` on the length | `canon::CheckIntRange` on the length | `canonCheckRange` on the length |
| a `Float` where a `Float32` is expected (a store, an argument, a result, a branch) | nearest-even binary32 | `E3202` on overflow | `rt.ToFloat32` | `canon::ToFloat32` | `canonF32` |
| `Float` argument | | `E4104` if not finite | `rt.CheckFloatArg` | `canon::CheckFloatArg` | `canonF` |
| `Float32` argument | in TypeScript, first rounded to binary32 (§2.3) | `E4104` if not finite | `rt.CheckF32Arg` | `canon::CheckF32Arg` | `canonFround` |

Notes:

- The codes of range checks are TYPES.md's: `E3201` for a sized integer type, `E3204` for a range
  refinement, `E3202` for a non-finite or `Float32`-overflowing stored value.
- `min` and `max` on `Float` order `-0.0` before `+0.0`, as STDLIB.md §2.2 states.
- Durations compute in int64 milliseconds (overflow `E4101`, as for `Int`); a stored `Duration`
  is limited to ±9 223 372 036 854 ms (TYPES.md §7.2), which the entry and exit checks enforce with
  `CheckIntWidth` (§2.3).
- `%` is defined on integers only (TYPES.md §7.1); on `Float` or `Duration` it is `E3007`, so no translation computes a float remainder.

---

## 4. TypeScript integers

TypeScript computes integers as `number`. A value outside ±(2⁵³−1) cannot be represented exactly,
so the TS translation signals **`E8303`** where the other targets compute or signal `E4101`:

- every integer parameter, read and list element is checked on entry (§2.3);
- every integer-producing helper checks its result with `Number.isSafeInteger` (`canonInt`);
  `-0` is normalized to `0`;
- `canonDiv` and `canonMod` compute through `BigInt`, so their result is exact;
- an `Int` literal of the body outside ±(2⁵³−1) is refused in a package with a `ts` emit (`E8101` `literal`, CODEGEN.md §4.1), unless the function has `@ts(bigint)` or the literal is an operand of a comparison whose other operand is not such a literal: TypeScript would read it as its nearest double, and an expectation written as that double cannot tell (541);
- `Int(f)`, `floor`, `ceil` and `round` signal `E4103` first when `f` is outside int64, then
  `E8303` when the result is not safe.
- **Bit functions.** Outside a `@ts(bigint)` function each goes through a `BigInt` helper (`canonBitAnd` … `canonShiftRight`): the count is checked first (`E4109`), the 64-bit pattern computed (`BigInt.asIntN(64, …)` after `<<` only), the result left through `canonInt` (`E8303`); `bitAnd`, `bitOr` and `bitXor` are one variadic call (`canonBitXor(a, b, c)`), reducing every argument in `BigInt` and checking only the final result, as the evaluator's TS mode does (596). JavaScript's `&`, `|`, `^`, `~`, `>>`, `<<` are written instead where each integer expression's bound (an inclusive interval or none) proves int32 operands: a literal `v` is `[v, v]`; a declared parameter or a read of `self` its sized type's range (`Int8`…`UInt32`) intersected with its range refinement (`a..b` as `a..=b−1`), none if a side is open; a `let` its value's bound; `-e` `[−hi, −lo]` when `lo` exceeds the smallest `Int`; `if`/`else` and `??` the hull of both sides; `bitAnd`, `bitOr`, `bitXor` of int32-bounded arguments `[−2^31, 2^31−1]`; `bitNot(e)` `[−hi−1, −lo−1]`; `shiftRight(x, n)` with both bounded and `n` in 0..63 `[min(lo_x, 0), max(hi_x, 0)]`; `shiftLeft(x, n)` with `x` in int32 and `n` in 0..31 `[min(lo·2^lo_n, lo·2^hi_n), max(hi·2^lo_n, hi·2^hi_n)]`; anything else none. `&`, `|`, `^`, `~` need every argument in int32, `>>` `x` in int32 and `n` in 0..31, `<<` also its bound in int32; each form is parenthesized. `pow` halves `|n|` with `Math.floor(m / 2)`; it never uses `Math.pow` or `**`.

Each vector therefore has a **TS expectation**, computed by the evaluator in *TS mode*: the same
evaluation, where every integer parameter, every integer read from `self`, and the exact result of
every integer operation (including those that would overflow int64) is checked against
±(2⁵³−1) right after the operation's own checks, and the first failure is `E8303`. A vector whose
inputs are not safe integers expects `E8303` in TS, unless an earlier parameter fails first (§2.3,
DECISIONS 311). In TS test files, an input outside the safe
range is written as its nearest double, in ECMAScript `Number::toString` form
(`9223372036854776000`, `-9223372036854776000`).

**`@ts(bigint)` functions** (CODEGEN.md §4.1). A translated function with `@ts(bigint)` computes every integer and `Duration` as a `bigint` with the other targets' semantics: overflow is `E4101` (the `…Big` helpers compare with the `Int` range), never `E8303`. Values cross between the two forms only at its edges: an integer read from a number field (of `self`, a structured parameter or a copied record's leaf), a number function's result, a lookup or precomputed result without `@ts(bigint)` enter as `BigInt(canonInt(x))`, `E8303` unless safe (a TS number cannot hold an unsafe integer exactly; 597); an integer passed to a number function, checked at the argument as it is evaluated (before the next argument and the call, as a float width is, 587), an integer written to a number field of a record it builds or copies (before that field's `E3201`/`E3204`), or a bigint function's result returned to a number caller, leaves through `canonNum` (`E8303` unless safe); a key read with a bigint key crosses nothing (an unsafe key matches no safe key: absent). Its parameters are checked on entry against their sized type or `Duration` range, plain `Int` against the `Int` range (`E3201`), then their refinement (`E3204`). In TS mode the evaluator runs such a function with no `E8303` check of its own and checks only these crossings. In every function, a copied record's integer leaves are reads (§2.6), checked on entry; a record compared only with `none` is a presence read, not a read of its leaves. Its TS test file writes integer and `Duration` inputs and expectations as exact `bigint` literals (`-9223372036854775808n`).

A call from a translated function to a lookup with an integer parameter checks that argument first for `E8303`, then its sized type and range (§2.3), as the lookup's own entry does; the evaluator's TS mode does the same (530).

---

## 5. Float exactness

Results must be **bit-identical** to the evaluator's (CNF-03):

- Comparison: Go `math.Float64bits(got) == math.Float64bits(want)`, C++ `std::memcmp` of the two
  `double`s, TS `Object.is(got, want)`. So `-0.0` and `0.0` differ.
- **One rounding per operation.** Every Canon operation is one IEEE 754 operation, in binary64 for
  `Float` and in binary32 for `Float32` (the `Float32` bullet below), rounded to nearest, ties to
  even: no fused multiply-add, no extended precision, no reassociation. The runtimes guarantee it by
  construction, whatever the consumer's contraction setting (`-ffp-contract`, `/fp:contract`,
  `GOARCH`, `GOAMD64`):
  - Go: each helper that multiplies rounds its product with an explicit conversion,
    `CheckFloat(float64(a * b))`. The Go specification lets an implementation fuse an unconverted
    product into a later sum, which Go does on arm64, loong64, ppc64le, riscv64, s390x and on amd64
    with `GOAMD64=v3`; the conversion forbids it.
  - C++: each helper that multiplies stores its product in a `volatile` local before any other use,
    so no compiler, flag or pragma can fuse it (GCC fuses across statements by default in C++ on
    targets with FMA; MSVC before Visual Studio 2022 contracts under `/fp:precise`). Under Clang the
    helpers are compiled under `#pragma float_control(precise, on)`, so `-fassociative-math`,
    `-freciprocal-math` and `-fno-signed-zeros` do not reach them.
  - TypeScript: ECMAScript rounds every Number operation; no engine fuses.
  - `pow`'s steps are multiplications and one division, never a sum, so no contraction applies;
    `sqrt` is one operation.
  - §6.3.1's fusion vectors make a build that contracts a product into a sum, or keeps a product
    wider than its type, fail its conformance test.
- **What a C++ build keeps.** IEEE arithmetic, rounding to nearest at run time, and subnormal
  numbers. `canon_runtime.h` stops the compile with `#error` when the compiler announces a
  relaxation: `__FAST_MATH__` (`-ffast-math`, `-Ofast`), `__FINITE_MATH_ONLY__`
  (`-ffinite-math-only`), `__ASSOCIATIVE_MATH__`, `__RECIPROCAL_MATH__`, `__NO_SIGNED_ZEROS__`
  (GCC's `-funsafe-math-optimizations` and its parts), `_M_FP_FAST` (MSVC `/fp:fast`), and excess
  precision (`FLT_EVAL_METHOD` other than 0 or 1; MSVC `_M_IX86_FP` below 2: a 32-bit x86 build uses
  `-msse2 -mfpmath=sse` or `/arch:SSE2`).
- **What no macro announces is checked at run time.** Linking with `-ffast-math` or
  `-funsafe-math-optimizations` makes some toolchains flush subnormal numbers for the whole
  program, and a program can change the rounding mode. `canon::FloatEnvironmentFault()` detects
  both, and a product fused into a sum, and every C++ conformance run calls it first (§7.2). A
  conformance test proves only the program it runs in: link the production program with the same
  floating-point options.
- Float literals in vectors are written as ECMAScript `Number::toString` gives them (the shortest
  text that reads back exactly), with `.0` appended to an integral value in C++ and Go, and
  `-0.0` for negative zero. All three compilers read decimal literals correctly rounded.
- A `Float32` operation is one binary32 operation (TYPES.md §7.3). Every helper computes it in binary64 from the exact operands and rounds once to binary32; for `+ - * /` and the square root this equals the binary32 operation, since 53 ≥ 2·24 + 2 (S. Figueroa, "When is double rounding innocuous?", 1995). The narrowing is an explicit conversion made after the result is checked (`float32(x)`, `static_cast<float>(x)`, `Math.fround(x)`): Go may hold a `float32` result in a wider format and may fuse operations unless an explicit conversion rounds, and leaves an overflowing non-constant conversion implementation-dependent (Go specification, *Conversions*, *Floating-point operators*); C++ leaves an out-of-range conversion and a zero divisor undefined. `Float32` values are `float32` / `float` / `number` in every signature; a literal is the shortest binary32 digits with `f` in C++, a typed `float32` constant in Go, and the shortest binary64 digits of its binary32 value in TypeScript (an exact `number`). Results compare as binary32 bit patterns (Go `math.Float32bits`, C++ `std::memcmp` of the two `float`s, TS `Object.is`). A vector writes a `Float32` input or expected value the same way: the shortest decimal that rounds to it as binary32 in Go and C++ (C++ with `f`), the shortest that rounds to it as binary64 in TypeScript.
- Binary32 subnormals are values: a consumer must not run translated code with flush-to-zero or denormals-are-zero modes.

---

## 6. Vector selection

For each translated function `F`, and each lookup with an integer parameter (its entry checks and its index are generated code: a vector inside its domain expects its stage-E cell, one outside it its entry check's code; 530) whose parameters include no `ref` and whose result has a §7.2 form: a scalar, an enum, a `ref` (compared as its key, §2.1), an optional of these, or a record of such fields, none `@ts(bigint)`; a lookup returning a list, map, table, variant, case or literal union, or a record holding one, gets no vectors and no conformance test, though it is still written (594), with parameters `p1 … pn` (CNF-01). All sets are deduplicated
by value (floats by bit pattern).

### 6.1 Structured inputs

The **structured inputs** of `F` are its receiver (methods) and its structured parameters (§2.1). Each call of `F` made while running the package's `test` blocks, outside the worlds of package subjects, which are not built here (EVALUATION.md §10.5), in evaluation order, gives one **tuple**: its receiver and each structured argument, each **projected** on the paths the body reads of it (§2.3). Distinct tuples are kept in first-seen order; none is synthesised. A function with no structured input (no receiver and no structured parameter) has one tuple, the empty one, whether or not a test calls it. Structured parameters have no candidates. A method, or a function with a structured parameter, that no test calls is `E9008` (`receiver`, else `param`, naming its first structured parameter in declaration order; both at the function's name, DECISIONS 592). When a test of the package stopped (EVALUATION.md §10.4: a hard error or a poisoned read outside every `expect`, silenced by taint or not, §7.1–§7.3; or its package's budget running out during it, in an `expect` too, or before it, §12.2), the call may lie past the stop, so the finding is `stopped` instead, naming the first such test in declaration order: its cause is `canon test`'s to report, since check and build show no test finding. A package with a test the checker left broken (an error finding in it) reports no `E9008` at all: that error is reported, and the call may lie in the broken test (log-2026-09-24). A function another code refuses (§2.2, §2.5) has no body and no vectors, so it gets no `E9008` either (DECISIONS 571). `canon check` and `canon build` both run the tests to collect these calls, and only for that. Each package's tests run as `canon test <pkg>` runs them: values forced afresh, never reusing stage A's, per-package counters of `project.budget` steps (EVALUATION.md §12.2), in declaration order. None of their findings is reported, and the calls made before any stop are kept (EVALUATION.md §1). A call whose tuple reads a precomputed method that fails there (an error code or a limit, on a value built only in a test) gives no tuple and no vector, but still counts as a call for `E9008`; `canon test` reports the failure. Likewise, decided by the value, a call whose receiver's projected `Float32` read holds a float that is no binary32 value gives no tuple, and a call whose argument at a `Float32` parameter holds one gives no test vector (§6.4); both still count as calls for `E9008` (DECISIONS 587).

### 6.2 Candidate values of one parameter, for one tuple `r`

Let `τ` be the parameter's type, `[lo, hi]` its type range (int64 for `Int`, the sized range,
±9 223 372 036 854 for `Duration`, ±1.7976931348623157e308 for `Float`, ±3.4028234663852886e38
for `Float32`) and `R` its refinement range if any (for integers and durations, inclusive bounds:
for `a..b`, the upper bound is `b − 1`). For a float, `pred(b)` and `succ(b)` are the
representable values adjacent to `b` in the parameter's type (binary64 for `Float`, binary32 for
`Float32`: `math.Nextafter`, `math.Nextafter32`).

| `τ` | Candidates |
|---|---|
| integers, `Duration` | its test values ∪ {0, 1, −1, lo, hi} ∪ {b−1, b, b+1 for each finite bound b of R} ∪ {v−1, v, v+1 for each value v read from `r` by the body, the elements of read lists included, with the same kind (integer values for integer parameters, durations for duration parameters)} ∪, for an integer parameter, {the first and the last key, in entry order, of each same-package value the body reads by key with integer keys} |
| `Float`, `Float32` | its test values ∪ {0.0, −0.0, 0.1, −0.1, 1.0, −1.0, 0.5, −0.5, 1e300, −1e300, lo, hi} ∪ {pred(b), b, succ(b) for each finite bound b of R, the exclusive upper bound of `..b` included} ∪ {v−1, v, v+1 for each `Float` value v read from `r` by the body, the elements of read lists included}, rounded to `float` for `Float32` |
| `Bool` | false, true |
| enum | every member, in declaration order, retired ones included |
| `String` | "" ∪ its test values ∪ {the first and the last key, in entry order, of each same-package value the body reads by key with `String` keys} |
| `T?` (a scalar `T`) | none ∪ the candidates of T |
| `[T]` | the test lists ∪ {[]} ∪ the one-element lists of T's candidates ∪ {[false, true]} for Bool ∪ {[lo, lo], [hi, hi]} for a numeric T (an integer type, `Float` or `Float32`; not `Duration`) ∪, per finite bound b of the element-count refinement with b + 1 ≤ 64, lists of b−1, b, b+1 copies of T's zero clamped into T's refinement (negative lengths dropped; past 64 the count's edge is left to the test lists and the one-element lists, so no list's size depends on a bound alone; DECISIONS 592). A test list's elements are not T's test values |

Then:

1. drop candidates outside `[lo, hi]` and non-finite floats (values outside the refinement stay:
   they expect `E3204`);
2. sort: `none` first; numbers ascending (−0.0 before 0.0), strings by bytes, enums by
   declaration order, false before true; lists by length then element by element, deduplicated by
   elements (floats by bits).

**Test values.** A parameter's test values are its distinct test arguments, sorted as step 2 sorts, those of every recorded test call included, a call §6.1 skips for a failing precomputed read and a call §6.4 gives no vector among them, step 1 dropping the ones outside `[lo, hi]` (DECISIONS 587); past 16, keep the values at positions ⌊i·(d−1)/15⌋ for i = 0..15. Every test call still gives its own vector (§6.4). A structured parameter has no candidates: its values are the tuple's (§6.1).

### 6.2.1 Operation edges

A function's body adds candidates at the edges of the operations it holds, found by a walk of the body:

| Body contains | Added to | Values |
|---|---|---|
| a bit builtin | every integer parameter | −2³², −2³¹−1, −2³¹, 2³¹−1, 2³¹, 2³²−1, 2³², and 31, 32, 63, 64 (shift counts; JavaScript's 32-bit traps) |
| `Float(i)` / `Float32(i)` on an integer | every integer parameter | ±(2²⁴+1), ±(2⁵³+1), ±(2⁵³+2²⁹+1) (it rounds once to binary32 as 2⁵³+2³⁰, but through binary64 first as 2⁵³: a toolchain rounding twice is caught) |
| `Float32` arithmetic | every `Float32` parameter | ±1.401298464324817e−45, ±1.1754943508222875e−38, ±16777216, ±16777218, ±0.3333333432674408 |
| `pow` with an `Int` exponent | every integer parameter | 2, 3 |
| `sqrt` | every `Float` parameter | 2.0 |
| a `Float` interpolated in a template | every `Float` and `Float32` parameter | ±0.125, ±2.5, ±2.675, ±1e−6, ±1e−7, ±1e21, ±1.5e21, ±999999999999999900000 |

Values outside `[lo, hi]` are dropped by §6.2's step 1. "Integer parameter" means a parameter of an integer type (not `Int?`, `[Int]` or `Duration`), "`Float`" binary64 only; a row holds when the function's own body contains the operation (a called function's body adds to that function); `Float32` arithmetic is `+`, `−`, `*`, `/` and unary `−` on two `Float32`s. A lookup's body adds nothing: its candidates take no read, key or edge of it, and it has no fusion vector (§6.3.1); its vectors read its table (§6).

### 6.3 Combining parameters

With lists `L1 … Ln` for tuple `r` (the non-structured parameters; with none, the tuple alone is the vector):

- If `|L1| × … × |Ln| ≤ 256`: the full cartesian product, in lexicographic order (`p1` varies
  slowest).
- Otherwise, pairwise coverage, built deterministically:

```
V = []
covered = {}
for i in 0 … n−1:
  for j in i+1 … n−1:
    for a in 0 … |Li|−1:
      for b in 0 … |Lj|−1:
        if (i, a, j, b) in covered: continue
        v[k] = Lk[len(V) mod |Lk|] for every k
        v[i] = Li[a]; v[j] = Lj[b]
        append v to V
        add every pair (k, index of v[k], l, index of v[l]), k < l, to covered
sort V lexicographically, deduplicate
```

With a single parameter, the product is the list itself.

A function's generated vectors, all tuples together, stop at 4,096: each tuple's combined vectors are appended in §6.1 order, and the rest are dropped once 4,096 are kept. Test vectors and fusion vectors are not counted and are always kept.

### 6.3.1 Fusion vectors

For each `x*y+z`, `z+x*y`, `x*y−z` or `z−x*y` on `Float` or `Float32` operands whose `x`, `y`, `z` are declared parameters, a vector sets `x = y = s` and `z = −t` (for `+`) or `+t` (for `−`): binary64 `s = 1+2^−30`, `t = 1+2^−29`; binary32 `s = 1+2^−13`, `t = 1+2^−12`; other parameters (the receiver and structured parameters included) from the first test vector, else from the first generated tuple's, else the candidate closest to 0 (+0.0 before −0.0, −1 before 1; an optional takes its closest number, `none` for a non-number; first member, `false`, `""`); not capped. "Declared parameters" are direct reads of three parameters at the operation's width (not a `let` holding a product); a shape whose `z` is `x` or `y` gets no vector.

### 6.4 Order and deduplication

1. **Test vectors**: every test call of `F`, in evaluation order, as (projected structured inputs, arguments), but a call whose argument at a `Float32` parameter, or whose receiver's projected `Float32` read, holds a float that is no binary32 value: it gives no vector, and still counts for `E9008` (§6.1; DECISIONS 587).
2. Then, for each tuple in §6.1 order, its generated vectors (§6.3).
3. A vector equal to an earlier one (same projected structured inputs, same arguments) is dropped.
4. Then the fusion vectors, in body order; rule 3 applies to them.

A list's key is its length then its elements' keys; a projection's key is its read values' keys.

### 6.5 Expected results

Each vector is evaluated by the evaluator: the result, or the code of the first error; a lookup's vector inside its domain takes its stage-E cell instead, never re-evaluated (§6, 530). The TS
expectation is computed in TS mode (§4). Both are written into the test files.

**Step cap.** These evaluations never spend the project budget (EVALUATION.md §2.3). Each vector has
its own budget of **1 000 000 steps**, counted as EVALUATION.md §12.1 says, and the call-depth limit
of EVALUATION.md §3.3; a value first forced during a vector's evaluation is charged to that vector.
The TypeScript-mode evaluation of a vector (§4) reads each path of the receiver and of a structured
parameter once, on entry, and rereads it in the body for free: where it completes it may spend more
steps than the native one (a path under a branch not taken) or fewer (a path reread in a loop). A
link only a narrowed use takes (a `.` past `none`, a case the value does not hold) ends the entry
read there, unchecked. The native evaluation runs first, and a vector it cannot finish is `E9009`.
A vector that exhausts either (a loop nest whose iterations spend more than the cap, §2.5, or a
lookup or precomputed method whose evaluation nests past the depth limit) is not an expected
outcome: it is `E9009` at the function, and `canon check` and `canon build` fail, because the
translation's result on it is unchecked. A function refused by another code of §8 has no vectors. Neither has a function that reaches
one, directly or through translated calls (a lookup is data): its vectors would only repeat the
refusal as `E9009` (DECISIONS 579). A translated function holding a `c[k]` read of an enum with no member, or calling one, gets no vectors: every call signals `E4002`, after which C++ has no value to carry on with (DECISIONS 594).
Each vector cut short is its own `E9009`; the function's
other vectors still run, and the function keeps no vectors.
E9009 names the vector's inputs and its way out.

### 6.6 Worked example: `Potion.healFor`

`export fn healFor(self, missingHp: Int) -> Int { return min(heal, max(missingHp, 0)) }`, with
the three test calls on `{ heal: 500, … }`:

- receivers: one, `(heal: 500)`;
- candidates of `missingHp`: tests {200, 9000, −5} ∪ {0, 1, −1, INT64_MIN, INT64_MAX} ∪ no
  refinement ∪ {499, 500, 501} (from `heal`); sorted: INT64_MIN, −5, −1, 0, 1, 200, 499, 500, 501,
  9000, INT64_MAX;
- vectors: the three test vectors, then the generated ones without the duplicates.

| # | heal | missingHp | Go, C++ | TS |
|---|---|---|---|---|
| 1 | 500 | 200 | 200 | 200 |
| 2 | 500 | 9000 | 500 | 500 |
| 3 | 500 | −5 | 0 | 0 |
| 4 | 500 | INT64_MIN | 0 | `E8303` |
| 5 | 500 | −1 | 0 | 0 |
| 6 | 500 | 0 | 0 | 0 |
| 7 | 500 | 1 | 1 | 1 |
| 8 | 500 | 499 | 499 | 499 |
| 9 | 500 | 500 | 500 | 500 |
| 10 | 500 | 501 | 500 | 500 |
| 11 | 500 | INT64_MAX | 500 | `E8303` |

With a refined parameter, `export fn damageAt(self, level: Int(1..=150)) -> Int { return heal *
level / 100 }` and one test call `p.damageAt(10)`:

| heal | level | Go, C++ | TS |
|---|---|---|---|
| 500 | 10 | 50 | 50 |
| 500 | INT64_MIN | `E3204` | `E8303` |
| 500 | −1 | `E3204` | `E3204` |
| 500 | 0 | `E3204` | `E3204` |
| 500 | 1 | 5 | 5 |
| 500 | 2 | 10 | 10 |
| 500 | 149 | 745 | 745 |
| 500 | 150 | 750 | 750 |
| 500 | 151 | `E3204` | `E3204` |
| 500 | 499, 500, 501 | `E3204` | `E3204` |
| 500 | INT64_MAX | `E3204` | `E8303` |

---

## 7. Test files

### 7.1 Files and entry points

| Target | File (CODEGEN.md §2.3) | Entry point | Run by |
|---|---|---|---|
| Go | `<gopkg>_conformance_test.go`, in the generated package | `func Test<T><Fn>Conformance(t *testing.T)` per function (`TestPotionHealForConformance`); package-level: `Test<Fn>Conformance` | `go test` |
| C++ | `<last>_conformance.gen.cpp` | `int <namespace>::conformance::Run<P>Conformance()`, declared in `<last>.gen.h`; returns the number of failures and prints each to stderr | the runtime's test suite: `assert(Run<P>Conformance() == 0)` |
| TS | `<last>.conformance.test.ts`, next to the emitted `.ts` | one `test("<T>.<fn> conformance", …)` per function (`node:test`) | `node --test` on the compiled output (imports use `.js` specifiers, CODEGEN.md §2.8) |

They are ordinary generated files: `canon build --check` fails when one is stale. A function without vectors, of any kind, is written all the same and has no conformance test; a package none of whose functions has vectors writes no conformance file (DECISIONS 594).

Canon's own tests run every example's conformance files: Go with `go test -race` (also built with `GOAMD64=v3`), C++ with g++ and clang++ at `-O2 -march=x86-64-v3` and each compiler's default contraction (Clang also at `-ffp-contract=fast`), TypeScript compiled by tsc 5.0 and run by `node --test`. C++ at `-march=x86-64-v3` on x86-64 hosts, run only where the CPU has AVX2 and FMA; elsewhere `-O2` with host defaults.

### 7.2 Content

Each file contains, per function in declaration order, one table of vectors (the reads of `self` and of the structured parameters, the other arguments, expected value, expected code; the code is empty when a value is expected) and a loop
that calls the **pure** function on each vector:

- a vector passes when the signalled code equals the expected code and, if no code is expected,
  the value is equal (floats bitwise, §5);
- the failure message is `<T>.<fn>(<name>=<value>, …) = <got> [<code>], canon says <want> [<code>]`;
  C++ prefixes it with `<package>: ` (`pipeline: Potion.healFor(…)`), because every package's
  `Run<P>Conformance` prints to the same stderr, while Go and TS report through their test
  runner, which names the package;
- C++ installs a capturing handler with `canon::SetEvalErrorHandler` for the duration of the run
  and restores the previous one; integer limits are written `canon::kIntMin` / `canon::kIntMax`;
- C++ first calls `canon::FloatEnvironmentFault()`, after installing its handler; a fault counts as
  one failure, printed `<package>: float environment: <fault>` (§5).
- C++ declares each table `constexpr`, its rows holding only members that initialize as constants at no cost: integers, `double`, `float`, `bool`, enum members, the expected code as a `const char*`, a `String` input or an expected `String` as a `const char*` and its byte length, an optional input as a presence `bool` and its value, and a list input as the offset and length of its elements in a per-input `constexpr` array `k<Fn><Input>Pool` (`<Fn>` the stem of the function's vector table: the class's name then the function's in upper camel case for a method (`PotionHealFor`), the function's alone for a package function; `<Input>` the input's field of the vector struct, first letter upper-cased), its elements written as a vector's members are (a `String` as its `const char*` and length), one placeholder when every list is empty; the loop builds from it a `std::vector` of the getter element type (a `String` element copied into a `std::string`) (a `std::string_view` built from a literal measures it in the constant evaluation, and clang stops past about 56,000 rows); the loop builds each view and list before the call.
- A list input is Go `rt.MakeList([]T{…})`, C++ a `std::vector<T>` the loop builds from its pool, TypeScript `[…]`, printed `[e1, e2]` in messages, each element as the target prints that scalar elsewhere.
- A record result is compared field by field: one column per scalar field, depth first in declaration order, an optional sub-record as its presence then its fields, read through its getters (TypeScript: properties), floats bitwise (§5); an optional result is its presence then its value; the failure message is `<T>.<fn>(<name>=<value>, …).<field> = <got>, canon says <want>`. Two messages are each target's, as built (their alignment is owed): a code that differs is Go `<T>.<fn>(…) fails with "<got>", canon says "<want>"`, C++ `<package>: <T>.<fn>(…) [<got>], canon says [<want>]`, TypeScript `assert.equal` on the codes with the message `<T>.<fn>(…)`; a presence that differs (an optional sub-record, or an optional result) is Go `<T>.<fn>(…).<field> is present = <got>, canon says <want>`, C++ and TypeScript the message above with `true` or `false`, and the fields under an optional sub-record are compared only where it is present: Go where the result's is, C++ where both are, TypeScript where the expected one is (its first failed assertion ends the test).
- A test calls the function under test qualified (C++ `::<ns>::<fn>`; TypeScript, when the file declares its name, through an import alias `<fn>$`; a Go split pure is escaped instead, CODEGEN.md §5.10), so a function renamed like a name the file binds still compiles. A lookup with vectors (§6, 594) is called through its public function, not a pure one, and its result taken as a translated function's of the same type would return it: a `String` as a string, a `Duration` in milliseconds, as its key (§2.1; another package's ref through its key getter), an optional as its presence then its value, a record column by column as above, a `ref` field as its key and an optional `ref` field as its presence then its key.
- Go catches the panic with a generated `canonCatch` helper; limits are `math.MinInt64` /
  `math.MaxInt64`;
- TS catches `CanonEvalError` and uses the TS expectation.

A structured result's columns are `<want>` (a scalar), `<want>Ok` then `<want>` (an optional scalar), `<want>1`, `<want>2`… in sequence order (a record), an optional record's `<want>Ok` first.

The Go and C++ files of the pipeline example are goldens:
`examples/pipeline/expected/go/potions_conformance_test.go` and
`examples/pipeline/expected/pipeline_conformance.gen.cpp`. The TS template, for the same package
with the `damageAt` example added (verified: compiled by `tsc` 5.9 with `strict`, run by `node --test` on Node 24):

```ts
// GENERATED by canon from pipeline/. DO NOT EDIT.
// Conformance vectors of package pipeline, computed by the Canon evaluator.
import { test } from "node:test";
import * as assert from "node:assert/strict";
import { $potionDamageAt, $potionHealFor, CanonEvalError } from "./generated.js";

function canonCatch<T>(f: () => T): [T | undefined, string] {
  try {
    return [f(), ""];
  } catch (e) {
    if (e instanceof CanonEvalError) return [undefined, e.code];
    throw e;
  }
}

test("Potion.healFor conformance", () => {
  const vectors: ReadonlyArray<readonly [number, number, number, string]> = [
    [500, 200, 200, ""],
    [500, 9000, 500, ""],
    [500, -5, 0, ""],
    [500, -9223372036854776000, 0, "E8303"],
    [500, -1, 0, ""],
    [500, 0, 0, ""],
    [500, 1, 1, ""],
    [500, 499, 499, ""],
    [500, 500, 500, ""],
    [500, 501, 500, ""],
    [500, 9223372036854776000, 0, "E8303"],
  ];
  for (const [heal, missingHp, want, code] of vectors) {
    const [got, gotCode] = canonCatch(() => $potionHealFor(heal, missingHp));
    assert.equal(gotCode, code, `Potion.healFor(heal=${heal}, missingHp=${missingHp})`);
    if (code === "") assert.ok(Object.is(got, want), `Potion.healFor(heal=${heal}, missingHp=${missingHp}) = ${got}, canon says ${want}`);
  }
});

test("Potion.damageAt conformance", () => {
  const vectors: ReadonlyArray<readonly [number, number, number, string]> = [
    [500, 10, 50, ""],
    [500, -9223372036854776000, 0, "E8303"],
    [500, -1, 0, "E3204"],
    [500, 0, 0, "E3204"],
    [500, 1, 5, ""],
    [500, 2, 10, ""],
    [500, 149, 745, ""],
    [500, 150, 750, ""],
    [500, 151, 0, "E3204"],
    [500, 499, 0, "E3204"],
    [500, 500, 0, "E3204"],
    [500, 501, 0, "E3204"],
    [500, 9223372036854776000, 0, "E8303"],
  ];
  for (const [heal, level, want, code] of vectors) {
    const [got, gotCode] = canonCatch(() => $potionDamageAt(heal, level));
    assert.equal(gotCode, code, `Potion.damageAt(heal=${heal}, level=${level})`);
    if (code === "") assert.ok(Object.is(got, want), `Potion.damageAt(heal=${heal}, level=${level}) = ${got}, canon says ${want}`);
  }
});
```

---

## 8. Diagnostics

Messages (templates and typed arguments) are defined only in [ERRORS.md](ERRORS.md), the single
source of diagnostics (DECISIONS 27); this table says when each code fires.

| Code | Severity | Trigger |
|---|---|---|
| E9001 | error | anything outside §2.2 and §2.5 |
| E9002 | error | an export fn over finite parameters with more than 8,192 combinations that cannot be translated (a `ref` parameter, or a refused translation) |
| E9004 | error | §2.1, §2.6 |
| E9006 | error | §2.1, `@ts(bigint)` included |
| E9007 | error | `where`, regex or length on a parameter, a result or a returned record's field |
| E9008 | error | §6.1 (a method, or a function with a structured parameter) |
| E9009 | error | §6.5 step cap |
| E9010 | error | a for that can do more than 1,000,000 units of work (§2.5) |

Codes signalled at runtime by translated code, and checked by the tests: `E3201`, `E3202`,
`E3204` (TYPES.md), `E4002`, `E4101`–`E4104` (EVALUATION.md), `E4108`, `E4109` (STDLIB.md), `E8303`
(CODEGEN.md §12) and `E8304` (CODEGEN.md §5.10). The single catalogue is [ERRORS.md](ERRORS.md).

---

## 9. Binary data readers

### 9.1 Verdicts

On a file, a binary data reader (BINARY.md §6) gives a **verdict**: the value's verdict dump
(§9.2), or the text of its first failure (`E8154`, BINARY.md §6.5). `binwire.Verdict` is the
reference, given the set of tables whose closed ids the reader holds (BINARY.md §6.3). Go, C++ and C
readers and `canon decode` give its strict verdict; a TypeScript reader, given the whole file or
every chunk in ascending order, gives its TypeScript-mode verdict (`tsUnsafe`, and BINARY.md §6.4's
readings).

### 9.2 The verdict dump

The verdict dump of a file is, one per line: each row's dump, in row order; for kinds 2 and 3, a
line `K:` and then each key's dump on a line of its own, in row order (a coded table's key is its
entry's key, a `String`, never its code; a keyed list keyed by a `ref` prints the bare leaf key's dump, without `@`); for kind 3, one line `R:` followed by one character per
row, in row order, `1` for a retired row and `0` otherwise, with no space (`R:0010`); for a file
with package functions, a line `$fns ` followed by each stored package function's dump in
declaration order (a function's result dump, or `F[` … `]` for a lookup, never prefixed by `?`), each followed by a space. A value's dump:

| Value | Dump |
|---|---|
| `Bool` | `T`, `F` |
| integer | decimal, `-` when negative; `Duration`: the milliseconds then `ms` |
| `Float`, `Float32` | `f` and its 16 or 8 lowercase hex digits: the IEEE bit pattern as an unsigned integer, most significant digit first (`1.0` is `f3ff0000000000000`) |
| `String`, asset | `s` and its bytes in lowercase hex (`s` for `""`) |
| enum | `#` and its ordinal |
| ref | `@` and its key's dump (a coded ref: its entry's key, a `String`) |
| record, case fields | `{`, each written field's dump followed by one space (`~` for `none`; a `bits` field is `B` and each member's `#ordinal,` in code order), then, only when the record has stored functions, `\|` and each stored function's dump in declaration order followed by one space (one without parameters: its result's dump; one with parameters: its lookup), then `}`; a lookup is `F[`, then for each parameter in order its domain followed by `;` (enum and `Bool`: the count; integer: `lo:count`; ref: each key's dump followed by `,`), then its cells each followed by a space, then `]` |
| variant | `<` case ordinal `>` then the case's fields |
| optional outside a record | `~`, or `?` and the value |
| list, keyed list | `[`, each element followed by a space (an optional element `~` or `?` and its value), `]` |
| nested table | `T[`, each entry as its key's dump, `!` when retired, `:`, its record, a space, `]` |
| map | `M[`, each entry as key `=` value and a space, in file order, `]` |
| literal union | `L` and the selector as the file writes it (1 for the first literal), or `U` and the base's dump |
| dependent value | `D`, the arm's index among the arms that are not `Never`, then the value |

A reader writes the dump through its public API alone: getters, positions of enum members and
cases, a dependent value's branch, a map in file order, a lookup's domain and cells. The C driver writes it through CODEGEN.md §8a's accessors (an enum member's position through the generated member table, a method's cells through `<Fn>Cell` for every member of its domain), with no accessor added for drivers. A driver that
prints a verdict prints `== <path>`, then `OK` and the dump's lines, or `ERR <text>`, the text on
one line with a backslash written `\\`, a line feed `\n` and a carriage return `\r`.

### 9.3 Vector files

`internal/binwire/testdata/vectors` holds BINARY.md §11's source and four values beside it: two that the
hostile set's ties need (`vec.probe`, `coded.awards`) and two of 300 rows, whose second chunk a wrong key
or code damages (`vec.squares`, `vec.marks`); the compiler writes their fourteen `.cbin` files,
the ten of §11 with §11's SHA-256. `hostile/` holds files `canon`'s test harness writes by
mutating them, never typed. `expected/verdicts.txt` lists, for each file, `== <path> <value> held=<tables>`
(the path under the project's directory, the value as `<package>.<let>`, and the held set its
verdicts assume, as `<package>.<let>` names joined by `,`, empty for none) then its strict
verdict, given that held set: `OK` and its dump lines, or `ERR` and its text with `file` =
`<let>.cbin`; where a TypeScript reader's verdict differs, one more line `TS:` follows with it
(`TS: ERR <text>` or `TS: OK`, the dump being the same). Any implementation checks itself by
reading each file with its reader of `<value>` and comparing its verdict.

### 9.4 Canon's own tests

Canon's tests run the vector files, the acceptance package's binary files and hostile set, and
deterministic mutants of them through `binwire.Verdict` and the generated Go, C++, TypeScript and C
readers of each value, compared verdict by verdict (IMPLEMENTATION-PLAN.md §7.7). The corpus reaches
every `E8154` variant of BINARY.md §6 as a first failure, and each tie §6 orders.
