# Translated export fn: formulas

An `export fn` over runtime numbers is translated: the same body runs in Go, C++ and TypeScript,
and `canon build` writes a conformance test per target that holds each answer to the evaluator's
(CONFORMANCE.md §1). This page covers what translates, the way out when it does not, `Float32`,
the tests, and a recipe for porting a legacy formula so that every target equals the legacy
program on every input you captured. The surrounding targets are in `canon guide emit`.

## 1. What translates

| A translated body may use | Anything else |
|---|---|
| `let`, `var`, `if`/`else`, `match`, `for` over a range or a list, `break`, `continue`, `return` | `E9001` |
| `+ - * /` (and unary `-`) on `Int`, `Float`, `Float32`, `Duration`; `%` on integers; comparisons; `and` `or` `not` | `while`, recursion, lambdas |
| `Float(i)`, `Float32(i)`, `Int(f)`, `min`, `max`, `abs`, `clamp`, `floor`, `ceil`, `round`, `sqrt`, `pow` with an `Int` exponent, `bitAnd` `bitOr` `bitXor` `bitNot` `shiftLeft` `shiftRight` | `pow` with a `Float` exponent, `String(x)`, string methods |
| string templates `"{x}"` over `String`, integers, floats, enums, durations, with a format (`{pct:.2}`) | collections built in the body, list methods but `len()` |
| `??`, `== none`, optional parameters and locals | `load`, `fail`, `warn` |
| fields of a record parameter, `xs[i]`, `xs.len()`, key reads of a public `let` of the package | a record or ref value used other than through its fields |
| calls to other `export fn` of the package | calls to a function that is not exported |

`E9001` names the construct and its way out. Parameters are `Bool`, integers, `Float`, `Float32`,
`String`, `Duration`, enums, optionals and lists of these, and records read through their fields
(`E9006` otherwise). A translated function that takes a record, or a method, must be called by a
`test` of its package: those calls are its vectors (`E9008`).

## 2. Lookup or translation

A function whose parameters are all finite (`Bool`, enums, `ref`s into a table, and, in a
package-level function, integers bounded on both sides) with at most 8 192 combinations is not
translated: the build computes it with the whole language and ships a table. A translated body may
call it. So the way out of an `E9001` is often to move the awkward step into a finite function:

```canon fragment
/// 11 cells computed at build time with a real exponent: generated code only reads the table.
export fn upgradeFlat(level: Int(0..=10)) -> Int {
  return Int(pow(Float(level), 1.2))
}
```

`pow` with a `Float` exponent is `E9001` in a translated body, and fine here. With more than 8 192
combinations and no way to translate the body, the function is `E9002`: narrow a range or split
it.

## 3. Float32

A `Float32` operation is one binary32 (IEEE single precision, C's `float`) operation in every
target. Two `Float32` operands compute in binary32; a mixed pair computes in `Float`. A literal in a
`Float32` context is a binary32 literal. Write `Float32` wherever the legacy code says `float`,
`Float` where it says `double`:

| Legacy C++ | Canon |
|---|---|
| `float` (a variable, a constant, a table of floats) | `Float32` |
| `double` | `Float` |
| `(int)x` (truncates toward zero) | `Int(x)` |
| `(float)i` | `Float32(i)` |
| `a * b + c` on floats | the same, each operation rounded to binary32, never fused |

Go, C++ and TypeScript give the same bits whatever the contraction setting: no fused multiply-add,
no extended precision. A C++ build with fast-math (`/fp:fast` included) is refused with `#error`, and
a conformance run calls `canon::FloatEnvironmentFault()` first.

## 4. Conformance tests

Each translated function gets a table of vectors and a loop that calls the target's function on
each:

| Target | File | Run by |
|---|---|---|
| Go | `<package>_conformance_test.go` | `go test` |
| C++ | `<name>_conformance.gen.cpp`, `Run<P>Conformance()` returns the failures | your test suite |
| TypeScript | `<name>.conformance.test.ts` | the `node` test runner on the compiled output |

The vectors, in order: every call of the function made by a `test` of its package, then generated
ones. A generated vector takes each parameter from its test values, `0`, `1`, `-1`, the type's
ends, the ends of its refinement and one step either side, and the values the body reads, plus
extra edges where the body has `Float32` arithmetic, `Float(i)`, `Float32(i)`, `pow` or bit
operations. A parameter keeps at most 16 of its test arguments as candidates; a function keeps at
most 4 096 generated vectors; test calls and fusion vectors are never capped. A vector outside a
refinement expects its error code.

Link the production program with the same floating-point flags as the conformance run: the test
proves only the program it runs in (CONFORMANCE.md §5).

## 5. Port a legacy formula with captured vectors

The worked project holds two formulas of a legacy client: an upgrade's price in `float`, and an
effect scale in `int`. Its `project.canon` gives the Go output a module path. To run `go test` on
the output, its folder needs a `go.mod` naming that module; `canon` does not write one. The fence
is a minimal project; `examples/project.canon` declares the same `guide_go` root among many others.

```canon project.canon
project guide {
  canon: "0.2"
  languages: [en, fr]
  roots {
    guide_go: "guide/legacyformula/out/go"
  }
  go_module {
    guide_go: "example.com/legacyformula"
  }
}
```

1. **Find the copy whose numbers are authoritative**: the server's rule, not a display copy. List
   its inputs, every constant and every table it reads. Two copies that disagree: port the
   authoritative one and report the other.
2. **Capture vectors.** A small driver calls the legacy function and prints one line per input,
   `expect f(a, b) == v`. Inputs: the domain's edges (0, the bounds, sentinels), every table row,
   and seeded random values. Print integers in decimal, `double` with `%.17g`, `float` with
   `%.9g`. Build the driver with the flags below.
   ```text
   g++, clang++:  -O2 -ffp-contract=off          (x86-32 also: -msse2 -mfpmath=sse)
   MSVC:          /O2 /fp:precise /arch:SSE2
   ```
3. **Write the function in the legacy's precision**: `float` becomes `Float32` operands, `double`
   becomes `Float`, `(int)x` becomes `Int(x)`, `(float)i` becomes `Float32(i)`. An indexed table
   becomes a table read by key, or a lookup (section 2).

```canon guide/legacyformula/price.canon
/// Two formulas of a legacy client, ported: an upgrade's price and an effect's scale. Each is
/// written in the precision of the legacy code, so every target gives the legacy's answer.
/// `canon guide formulas` walks through it.
package guide.legacyformula

/// The price of an upgraded item. Every operation is binary32 (`float` in the legacy), which
/// matters: `upgradedPrice(45, 9)` is 252, where binary64 arithmetic gives 251.
export fn upgradedPrice(price: Int(0..=4_294_967_294), upgrade: Int(0..=10)) -> Int {
  if upgrade == 0 { return price }
  let p = Float32(price)
  return Int(p + p * (0.1 + Float32(upgrade * upgrade) / 18.0))
}

/// An effect scaled by `effect` percent, rounded half away from zero; effect 0 and the sentinel
/// -1 pass unchanged. Integer only: the domain keeps the C++'s 32-bit product exact.
export fn scaleEffect(value: Int(-6_000_000..=6_000_000), effect: Int(0..=255)) -> Int {
  if effect == 0 or value == -1 { return value }
  let scaled = value * (100 + effect)
  return (scaled + (if scaled >= 0 { 50 } else { -50 })) / 100
}

emit go { out: "out/go/", package: "legacyformula", mode: baked }
emit cpp { out: "out/cpp/", mode: baked }
emit ts { out: "out/legacyformula.generated.ts" }
```

4. **Paste the lines into `test` blocks**, a few hundred lines each. The file below is a
   selection of the lines printed by `examples/features/formulas/legacy/capture.cpp`, reordered
   by function; never edit a printed line by hand:

```canon guide/legacyformula/captured.canon
// A selection of the lines printed by examples/features/formulas/legacy/capture.cpp, reordered
// by function: never edited by hand.
package guide.legacyformula

test "upgradedPrice matches the legacy client" {
  expect upgradedPrice(0, 1) == 0
  expect upgradedPrice(1, 2) == 1
  expect upgradedPrice(45, 9) == 252
  expect upgradedPrice(100, 4) == 198
  expect upgradedPrice(16777215, 5) == 41756624
  expect upgradedPrice(16777216, 6) == 52009368
  expect upgradedPrice(16777217, 7) == 64126248
  expect upgradedPrice(4294967294, 8) == 19995459584
  expect upgradedPrice(900, 1) == 1040
  expect upgradedPrice(2491543792, 0) == 2491543792
  expect upgradedPrice(498, 8) == 2318
  expect upgradedPrice(6722, 10) == 44738
}

test "scaleEffect matches the legacy client" {
  expect scaleEffect(0, 0) == 0
  expect scaleEffect(1, 40) == 1
  expect scaleEffect(-1, 80) == -1
  expect scaleEffect(50, 0) == 50
  expect scaleEffect(-50, 160) == -130
  expect scaleEffect(1234, 200) == 3702
  expect scaleEffect(6000000, 207) == 18420000
  expect scaleEffect(-6000000, 66) == -9960000
  expect scaleEffect(99, 3) == 102
  expect scaleEffect(-99, 119) == -217
  expect scaleEffect(-2730409, 225) == -8873829
  expect scaleEffect(3499300, 250) == 12247550
}
```

5. **`canon test`**: a failing `expect` is a legacy value the port does not reproduce; the
   table below says where to look.
6. **`canon build`**: the captured inputs are the conformance vectors (a test call comes before a
   generated vector, CONFORMANCE.md §6.4), so each target equals the legacy on every captured
   input.

```sh
canon test
canon build
```

## 6. When a captured value does not match

| Symptom | Cause and fix |
|---|---|
| off by 1 after `Int()` on a few percent of vectors | the legacy is `float`, the port is `Float`: `upgradedPrice(45, 9)` is 252 in binary32, 251 in binary64 |
| off only above 16 777 216 | `(float)int` rounds an integer that binary32 cannot hold: write `Float32(i)`, not `Float(i)` |
| off even with `Float32` | the legacy build is not IEEE (x87, `/fp:fast`, FMA): capture from an SSE2 build without contraction |
| the last printed digit of a text | `printf` rounds exact ties to even; `{x:.N}` rounds them away from zero |
| a captured value differs at a large input | the legacy's 32-bit `int` wrapped; Canon computes in 64 bits, so its value is the exact one: keep it; to refuse values past 32 bits, type the result `Int32` (`E3201`); or keep such inputs out of the domain |
| two legacy copies disagree | port the authoritative one and report the other |
| `expect` on a `Float` result passes where the bits differ | `expect` compares with IEEE `==`, so `-0.0` equals `0.0`; the conformance test compares bits |

## 7. Scale

- Every captured call stays a vector: the cap of 4 096 applies to generated vectors only.
- 5 000 captured calls add about 0.4 s to `canon check` and `canon test`, a little more to `canon build`.
- A test call spends `project.budget` like any evaluation; a very large capture needs a larger
  budget (`E4401`).
