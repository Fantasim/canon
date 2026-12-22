# Emit

`canon build` runs `check`; with no error in any loaded package it writes every `emit` output of
the selected packages and appends new stable ids to `canon.lock`. `emit view` is written even
with errors. Outputs are written atomically and only when their bytes change.

```canon project.canon
project demo {
  canon: "0.2"
  roots {
    gen: "gen"
    mirror: "mirror"
  }
  go_module {
    gen: "example.com/demo/gen"
    mirror: "example.com/demo/mirror"
  }
  out_templates {
    go: {
      gen: "{dir}"
      mirror: "go/{dir}"
    }
  }
}
```

```canon store/store.canon
package store

/// A product.
record Product {
  /// Shown name.
  name: String(1..)
  /// Price in cents.
  price: Int(0..)
  /// Units in one pack.
  pack: Int(1..) = 1

  /// No runtime input: computed at build time, emitted as a getter.
  export fn unitPrice(self) -> Int { return price / pack }

  /// A runtime input (an Int): the body is translated into each target, with a conformance test.
  export fn priceFor(self, count: Int) -> Int { return price * max(count, 0) }
}

let products: table Product = {
  pen { name: "Pen", price: 120 }
  ink { name: "Ink", price: 900, pack: 3 }
}

/// Finite inputs (an enum, a Bool, a ref into a table, a bounded integer): a lookup table.
export fn isCheap(p: ref products) -> Bool { return p.price < 500 }

test "priceFor counts whole units" {
  expect products.pen.priceFor(3) == 360
  expect products.pen.priceFor(-1) == 0
}

emit go { out: [gen, mirror], package: "store", mode: baked }
emit json { out: "@gen/data/" }
```

## Targets and options

| Target | `out` | Options |
|---|---|---|
| `go` | directory | `mode`, `package` (default: last element of `out`), `values`, `open` (`types` mode) |
| `cpp` | directory | `mode`, `namespace` (default: package path with `::`; not in `defines` mode), `values` (not in `defines` mode), `open` (`types` mode) |
| `c` | directory | `mode` (`baked`, default, or `types`), `values`, `prefix` (default: package path with `.` as `_`), `header` (`inline`, default, or `stable`): `canon guide c` |
| `ts` | a `.ts` file | `mode`, `values`, `open` (`types` mode) |
| `json` | a `.json` file (one value) or a directory (`<value>.json` each) | `values` |
| `bin` | a directory (`<value>.cbin` each) | `values` |
| `view` | a file | none |
| `text` | a directory | none (`## Text files`) |

- One emit of `json`, `bin`, `view` or `text` per package; several `go`, `cpp`, `c` or `ts` emits
  may differ in mode and options, never sharing an owning root (`E8002`); unknown option `E8003`; bad value `E8009`.
- `out` is `@root/...` or relative to the file; a list of paths writes one copy per entry. Every
  segment of the project-relative path an `out` resolves to uses only `A-Z a-z 0-9 . _ -`, else
  `E8009` `outChars`. That path includes the root's own path and, for an `out` with no root, the
  directory of the file holding the emit. An `out` that does not resolve is `E7001` alone. The
  path is written into `#include`s, Go imports and TypeScript import specifiers, which take no
  escapes.
- `out` may name a root instead of a path (`out: [gen, mirror]`): the path comes from the
  `out_templates` of `project.canon`, as in the project above (`go: { gen: "{dir}" }`), where
  `{dir}` is the package path as a directory (`store`, `items/vocab`) and `{dotted}` the package
  path as written. A root name with no template for this target is `E8009` `outTemplate`; a
  quoted string equal to a root name that has one is `E8009` `outQuoted` (write the name
  unquoted, or `"./<name>"` for the directory beside the file). An invalid target or template is
  `E1019` (a placeholder other than `{dir}` and `{dotted}`, a template starting with `@`, a
  path with an empty, `.` or `..` segment, a `ts` template not ending in `.ts`).
- A code target always emits every public type, enum, constant and `export fn` (a cpp emit in
  `defines` mode: only its `#define`s); `values` (default: every public `let`) selects values.
- A package whose types another package's output uses must emit the same target (`E8004`).
- Go needs `go_module` for the root holding `out` (`E8007`).
- `values: []` is refused (`E8009`): omit `values` for every value.
- Generated: `go` and `cpp` in `baked`, `data` and `types`, `cpp` in `defines` (its defines header
  alone), `c` in `baked` and `types`, `ts`, `json`, `bin`, `view`.
  `canon check` refuses what no generator builds, with a message naming the way out (`E8019`):
  `embedded` in Go and C++ (use `baked` or `data`); `data` and `embedded` in C (use `baked`);
  what C does not take (`canon guide c`); legacy C++ structs
  (`@cpp(struct:)`); a dependent value decided through an optional, a record parameter, a ref
  into a `@reload` value or a ref into an enclosing record's table field (decide it by an enum
  field of the same record, or by a ref into a let that is not `@reload`). Through any other ref
  it is generated: the ref's targets are known at build time, so the code holds a private table
  from the ref's key to the branch, and a key it lacks fails with `no branch for this value`.
- A `const` of an optional or a `ref` type is `E8019` in a go or cpp emit (`OptionalConstant`,
  `RefConstant`; TypeScript writes `T | null` or the key): make it a field of a record `let`. A
  `const` whose type holds a dependent type, in a list, a map or an optional too, is `E8019` in
  every code emit (`DependentConstant`): hold the value in a record field beside its
  discriminant, in a `let` of that record.
- Shared records: a record, variant, dependent type or table of another package is usable in
  values and data in every target and mode; do not copy the type. A package reached only through
  another's types needs the same emits in its imports. Still `E8019`: a foreign record whose ref
  the owner's loader resolves, and a lookup over a foreign table without an id enum. The
  generated make hooks (Go `Make_<T>`, C++ `detail::<P>Make`) are for generated code, not API.
- A `ref` into another package's table is typed with that package's id for the target: its id
  enum when that package emits `baked`, a string otherwise. A Go or C++ loader or decoder of the
  holding package refuses a key that names no id of an enum (`unknown value <key>`).

## Modes

| Mode | Runtime gets | Table ids |
|---|---|---|
| `baked` (default) | values compiled into the binary | an id enum |
| `embedded` | refused by `check` in this release (`E8019`); use `baked` or `data` | an id enum |
| `data` | a separate binary data file written by `emit bin`, plus a reader that checks its schema identifier (not C) | strings (a coded table: its coded id) |
| `types` | types plus a decoder per public record (Go `Decode<X>(raw)`); the runtime reads its own file, e.g. a `@text` file | strings (a coded table: its coded id) |
| `defines` | C++ only: the `<last>.defines.gen.h` alone (no `namespace`, no `values`); no other package's cpp emit may use its types | — |

`canon guide binary` walks through `data` mode: moving a `@text` file or a `baked` package to it,
and loading the file.

In `data` mode a value change rebuilds only the data file. `@reload` on a `let` (data mode only,
`E8202`) lets a runtime swap it while running; it must be written by the package's `emit bin`.
`data` mode cannot hold a package-level `export fn` or a finite method with a `ref` parameter
(`E8013`). `types` mode cannot hold precomputed results or computed defaults (`E8014`).

`defines` mode (C++ only) is for a package whose only C++ consumer is legacy code that includes
its `#define`s (`@cpp(defines:)`, `## C++ names and #defines`): it writes that header and no type,
value, runtime header or conformance file. Only `out` and `mode` apply: `namespace` or `values`
is `E8009` `definesOption`, and a package with no public `const`, enum with a member or coded table with an entry that
has `@cpp(defines:)` is `E8009` `definesEmpty`. A cpp emit that
uses one of its types is `E8004` `definesOnly` (give it a `baked`, `data` or `types` cpp emit).
Every other rule about generated C++ reads the package as having no cpp emit, and no function of
it is translated into C++.

## export fn

| Parameters besides `self` | Emitted as |
|---|---|
| none | a getter returning the value computed at build time |
| only finite types: `Bool`, enums, `ref` into a table, and in a package-level fn an integer bounded on both sides (`Int(0..=20)`, `UInt8`); at most 8,192 combinations, or a `ref` among them | a lookup table over every combination |
| any other, or finite with more than 8,192 combinations | the body translated to each target, plus a conformance test |

The class is read from the signature alone. A method's integer parameter is never finite (its
table would be stored once per receiver), and neither is an optional parameter, a `ref` into a
keyed list or a `local let`, or a `ref` into a table a `let` path reaches. A function of 14 `Bool`s
(16,384 combinations) is translated, so its body must be portable; a `ref` function with more
than 8,192 cells, or a larger finite function whose translation is refused, is `E9002`. The class barely shows in the
generated API: every package-level function returns its declared types; C++ loses `constexpr` and
returns `std::string` for a `String`, and Go returns a `ref` result's key, when a function is
translated.

A translated body may contain only:

- `let`, `var` and assignment (`x = e`, `x += e`; a `var` keeps its initializer's refinement, and a
  written type or an assignment converts the value as a storage point does: `E3201`, `E3202`,
  `E3204`), `if`/`else`, `match` (on enums, `Bool`, optionals of these and variant reads of `self`
  or of a structured parameter), `for` over a range bounded by literals or refined values or over a
  list, `break`, `continue`, `return`;
- arithmetic and comparisons on `Int`, `Float`, `Float32` and `Duration`; `Float(x)`, `Float32(x)`,
  `Int(f)`, `min`, `max`, `abs`, `floor`, `ceil`, `round`, `clamp`, `sqrt`, `pow` with an `Int`
  exponent and the bit functions (`bitAnd`, `bitOr`, `bitXor`, `bitNot`, `shiftLeft`, `shiftRight`);
- string templates over `String`, integers, enums, `Bool`, table refs, `Float`, `Float32` and `Duration`
  (format specs on integers and floats);
- `and` `or` `not` `??`; fields of `self` and of parameters; enum members and variant cases;
- key reads of a public top-level `let` of the package (below);
- calls to other `export fn` of the package, never leading back to the caller. A list argument's
  element type is the parameter's up to refinements (the same scalar type, width and sign, or the
  same enum): converting a list is computation over it, `E9001` `list`, at the argument and at
  every conversion point (an `if`, `match` or `??` branch, a `let` or `var` with a written type, an
  assignment). The element's range and the list's count may differ; the callee checks them on
  entry.

`E9001` otherwise, naming the construct and the way out. `while` and recursion are refused: write a
`for`. A `for` that can do more than 1,000,000 iterations, counting the loops it nests and the
translated functions it calls, is `E9010`. Parameters: `Bool`, integers, `Float`, `Float32`,
`String`, `Duration`, enums, optionals and lists of these, and records, optional records and
variants read through their fields (`E9006` otherwise); a translated function returns a scalar, a
`ref`, a record it builds of scalars, or an optional of these (`E9004`). A translated method, and a
translated function with a structured parameter (a record, an optional record or a variant), must be called by a `test` of its package
(`E9008`), which supplies the conformance vectors.

- Key reads: `c[k]` on a `table`, a keyed list or a map with `String`, integer or enum keys, then
  `.f` steps through fields that are neither optional, refs nor collections (a missing key is
  `E4002`); `c.get(k)`, or `c.find(k)` on a table or keyed list, then `?.f` and `.f` steps closed
  by `?? d`; `c.hasKey(k)` on a table or keyed list; `c.contains(k)` and `k in c` on a map. A key
  read needs the value in generated code: a `baked` emit only (TypeScript `embedded` too). A
  `data` emit is `E8013`, a `types` emit `E8014`, a baked emit whose `values` leaves the value out
  `E8019`. Another package's value, or a `local` one, is `E9001`.
- A `match` on an enum read from `self` is covered only by the receivers the tests call: add a test
  call per member. A parameter's enum gives every member as a candidate by itself.
- `@ts(bigint)` on a fn makes its own integer and `Duration` parameters and result, and its body's
  arithmetic, TypeScript `bigint`s; a field of a record it reaches is a `bigint` only by its own
  `@ts(bigint)`, and a translated fn that uses such a field outside a `@ts(bigint)` fn is `E9006`
  `bigintRead`. Add it when `E8101` says a value does not fit a number.
- A `match` without `_` ends in a `default` that signals `E8304`: only a value made outside Canon
  (a C++ cast, a Go conversion, an untyped TypeScript caller) reaches it.

`canon guide formulas` goes further: lookups, `Float32`, vectors and porting a legacy formula.

## What is written

- Generated files start with a marker (Go `// Code generated by canon`, C++ `// GENERATED by
  canon`, JSON a `"$schema": "<name>@<8 hex>"` key). Never edit them: change the source and
  rebuild. `canon build` refuses to overwrite a file without one (`E8001`; `--adopt <path>`
  takes over a legacy C++ header or a text file). `canon build --check` (CI) writes nothing, exit 1 if stale.
- JSON data: `{"$schema", "rows": [...]}` for a list, table or keyed list (table rows start
  with `"$id"`, then `"$retired": true`), `"value"` otherwise; every field written, wire names
  applied, precomputed `export fn` results as `"$<name>"` keys, package-level ones in `"$fns"`.
- Binary data (`emit bin`): `<value>.cbin`, one file per value,
  the file `data`-mode readers read (`canon guide binary`); `canon decode <file>` prints one as the JSON `emit json`
  writes. Mark `*.cbin binary` in `.gitattributes`.

- Generated C++ never lets source text change how C++ reads it: a doc line ending in `\` is
  written as a `/** */` block; in docs `??/` is written `?\?/`, and in string and character
  literals every `?` that follows a `?` is written `\?` (DECISIONS 423).
- A `const` of a variant's kind (`Shape.dot.kind`) is written as the kind enum's member in every
  code target: a Go `var`, a C++ `inline constexpr`, a typed TypeScript `export const`; a list or
  map of kinds follows its list or map row.
- Every C++ output directory holds a `canon_runtime.h` stamped by its content: regenerate every
  C++ output with one canon, because a translation unit that includes copies of two different
  runtime texts stops at compile time with canon's `#error`. A copy written by canon 0.2 or earlier
  has no stamp, so a mix with one is caught only when the stamped copy is included last: regenerate
  all at once.
- A `load.dir` pattern that matches a path an emit of the build writes is `E8026` at the load,
  before the output exists: narrow the pattern, or move the emit's `out` outside the load's base.

## Decoders check refinements, and bounds are constants

Every decoder the generators write refuses a value outside the range or length refinement of its
type at its position, in Go, C++ and TypeScript: `data` loaders and snapshots, `types`-mode
decoders (`Decode`, `Parse`, `parse`, `Decode<Fn>File`), TypeScript `decode<V>`, `parse<V>` and
`open<V>`, and the readers of other packages' classes. Baked data has no decoder, so nothing to check.

```canon limits/limits.canon
/// Limits of a profile, written as constants in every target.
package limits

/// How loud a profile is.
enum Tone {
  /// Quiet.
  warning
  /// Normal.
  info
  /// Loud.
  series_1
}

/// A profile.
record Profile {
  /// Display name, 1 to 24 bytes.
  name: String(1..=24)
  /// Tags, at most 8, each 0 to 5.
  tags: [Int(0..=5)](..=8) = []
  /// Level; the upper bound is exclusive.
  level: Int(1..120) = 1
  /// Time between two uses.
  cooldown: Duration(1s..=1h) = 1s
  /// How loud.
  tone: Tone = info
}

emit go { out: "@gen/limits/go", package: "limits", mode: types }
emit cpp { out: "@gen/limits/cpp", namespace: "limits", mode: types }
emit ts { out: "@gen/limits/limits.ts", mode: types }
```

- Checked: a record or case field, a list or keyed-list element, a map key and value, a dependent
  branch, the base of a literal union (its literals pass), a stored `$` result or lookup cell, a
  `@json(pairs:)` or `@json(bits)` list, the rows of a data file's top-level list or keyed list, a
  `@text` result. Measured: an integer of any width; a `Float`; a `Float32` as the binary32 value
  stored, compared as binary64 with its bound, itself a binary32 value; a `Duration` in
  milliseconds after its unit; a `String` in UTF-8 bytes; a list, keyed list or map by element count.
- Not checked: `none` and a default taken for an absent key; patterns, `where`, assets, refs and
  checks, which run only in Canon; make hooks; `LoadInputs` keeps its own checks.
- The message is one of `expected a value in <R>`, `expected a byte length in <R>`,
  `expected an element count in <R>`, with `<R>` the refinement in Canon's text (`1..=120`, `0..1`,
  `..=8`, `1s..=1h`), byte for byte the same in every target and mode:
  `Profile: $.tags[2]: expected a value in 0..=5`,
  `items.json: rows: expected an element count in ..=500`.
  A refinement is judged after the value's own type rules, so `Int8(0..=5)` reading 200 keeps the
  width message and reading 7 fails the refinement; a collection reports its elements, keys and
  duplicates before its count (a map is decoded entry by entry, key then value); the first
  failure in decode order is the one reported.
- The `$schema` fingerprint does not include refinements. A data file built before a
  refinement narrowed still opens where its values fit: Go and C++ refuse the first value outside the new refinement
  at `Open`, TypeScript when it reads the chunk holding it, naming its field and its range. Widening a refinement keeps
  every older file valid.
- TypeScript decoders also refuse a repeated id of a keyed list or a data table, with the bytes of
  Go and C++ (`items.json: rows[1].name: duplicate id "a" (first at rows[0])`), and a map key `-0`
  or any non-canonical integer key (`expected a canonical decimal integer key`). A canonical key
  outside the JS safe range reads `integer outside the TypeScript safe range` there, TypeScript's
  documented limit.
- A failure under an empty map key names the key as `<parent>.` in every target (`$.m.` for the
  key or a scalar value, `$.m..v` for a field of a record value).
- The C++ `Decode` of a `types`-mode record takes an already-parsed value, an `nlohmann::json` or an
  `nlohmann::ordered_json` (`Decode(const nlohmann::ordered_json&, std::string&)`). Handed a
  `json`, whose objects are ordered by key, a nested table or a map it decodes holds its entries
  in key byte order; handed an `ordered_json`, it holds them in the order that value holds, the
  file's for one parsed from text, as `Parse` (which reads the text itself) does. Neither sees a
  repeated key or a number token.

**Bound constants.** Each finite side of a field's refinement is a constant, for every field of a
public record or variant case an emit writes: `Min`, `Max` (for `..=`), `End` (for `..`), and for a
length `LenMin`, `LenMax`, `LenEnd`; one level down a list or keyed-list element, a map key or a
map value, the name gains `Elem`, `Key` or `Value` (`TagsElemMax`). The value is the bound as
written, never shifted or clamped to the width; a `Float32` bound is its binary32 value, written
with the shortest binary64 digits that read back exactly (`0.05000000074505806`), while the
refinement's text keeps the binary32 digits (`0..=0.05`). For `Profile` above:

| | Go | C++ | TypeScript |
|---|---|---|---|
| `name` byte length, at most 24 | `Profile_NameLenMax` | `Profile::kNameLenMax` | `Profile_NameLenMax` |
| each of `tags`, at most 5 | `Profile_TagsElemMax` | `Profile::kTagsElemMax` | `Profile_TagsElemMax` |
| `level`, exclusive end | `Profile_LevelEnd` | `Profile::kLevelEnd` | `Profile_LevelEnd` |
| `cooldown`, at least 1s | `Profile_CooldownMin` (`1000 * time.Millisecond`) | `Profile::kCooldownMin` (`std::chrono::milliseconds`) | `Profile_CooldownMin` (ms) |

Integers and lengths are untyped Go constants, C++ `int64_t` and TypeScript `number` (`bigint` at a
`@ts(bigint)` position); floats are `float64`, `double` and `number`. Aliases, values, consts, fns
and dependent branches have none. Tie a hand-sized array to the bound, so a change of the Canon
refinement breaks the build instead of a buffer:

```c
std::array<int64_t, limits::Profile::kTagsLenMax> tags;
static_assert(limits::Profile::kNameLenMax <= 32, "Profile.name no longer fits the wire header");
```

- Every name is reserved whether or not it is written (`E8005`, `both`, at the field).
- A refinement never changes the generated type (GEN-02): `Int(1..=100_000)` is `int64`. Declare a
  width with a sized type: `UInt32(1..=100_000)` is a `uint32` in Go and `uint32_t` in C++.

## Floats in generated code

Every `Float` operation is one IEEE binary64 operation and every `Float32` operation one binary32
operation, rounded to nearest-even, in the evaluator and in all three targets (CONFORMANCE.md §5).
`Float32` is `float32`, `float` and `number` (rounded by `Math.fround`) in translated functions,
package-level ones included.

- The C++ and Go helpers fix each product so that no compiler fuses it into a sum: the
  contraction flags (fp-contract, `/fp:contract`, `GOAMD64`) are free. `canon_runtime.h` stops
  the compile with `#error` for fast-math, finite-math-only and the other relaxations it can see,
  and the generated conformance run starts with `canon::FloatEnvironmentFault()`, a canary that
  catches flushed subnormals, a changed rounding mode and a product fused into a sum.
  Link the production program with the same floating-point flags as the conformance run.
- A `Float` or `Float32` in a translated template needs floating-point `std::to_chars` in C++
  (libstdc++ 11, libc++ 14, MSVC 19.24); `canon_runtime.h` says so in a `static_assert`. Every
  target writes STDLIB.md §9's text, so `{x:.2}` rounds the exact value, ties away from zero.

## Generated enums

An enum without `@codes`, a variant's kind enum and a dependent type's branch enum are opaque
wherever their values would be declaration positions. A declaration position is not an id: it
changes when members move.

```text
// Go
type Tone struct{ position uint8 }
var ToneWarning = Tone{0}               // members are vars; the zero value is the first member
func (self Tone) String() string        // Canon name
func (self Tone) Wire() string          // wire value
func (self Tone) Position() int         // declaration position, for array indexes in memory
func ParseTone(wire string) (Tone, bool)
func ToneMembers() iter.Seq[Tone]       // declaration order, retired members included

// C++: enum class as before, but nlohmann/json refuses it
template <typename J> void to_json(J&, Tone) = delete;
template <typename J> void from_json(const J&, Tone&) = delete;

// TypeScript: no ToneIndex export
export const ToneMembers: ReadonlyArray<Tone>;
```

- Go: no integer converts to or from one, and `<`, arithmetic, `const`, `iota` and `%d` no longer
  mean a position. `==`, `switch` with member cases and map keys work; `encoding/json` writes the
  wire value (a branch enum writes the branch name); `database/sql` and `gob` refuse the type.
  A Canon `const` of such a type is a Go `var`. An `ordered` enum's members compare by
  `Position()`; use it for an array index in memory and never store it.
- C++: store `ToWire(v)` and read `ToneFromWire(s)`; casts stay legal.
- TypeScript: no enum exports `<E>Index`. A program that needs the order reads
  `ToneMembers.indexOf(v)` (`-1` for a value outside the enum).
- `@codes` enums keep their integer, the declared and locked code, in Go and C++; open enums keep
  their wire.
- Go's `exhaustive` linter no longer sees these types: they are not constants. Canon's `match`,
  C++ `-Wswitch`, TypeScript string-union narrowing and the generated tables stay exhaustive. If
  a rule says "a new enum value must break the build", give each Go `switch` a `default:` that
  returns an error, and a test that ranges over `ToneMembers()` through the switch, so a new member
  fails the test.

## TypeScript in a bundle

Every `Object.freeze`, `canonFreeze`, `canonList`, `canonTable`, `canonIndex`, `new CanonMap` and
`new Map` that builds a module-level value is written `/*#__PURE__*/ ` first, each call of a chain
on its own. A bundler that finds such a `const` unread drops it, so a program that imports one
constant of a generated module carries that constant alone, not every table of the module. A
generated module has no top-level expression statement and builds only immutable data.

Put a `package.json` in the output directory, which holds only generated files, so that a
bundler knows it:

```json
{ "type": "module", "sideEffects": false }
```

A bundler reads the nearest `package.json`: this one covers the files of its directory and below,
never the rest of the project (do not set `sideEffects` at the project root for it).
Without `type`, TypeScript (`module: nodenext`) compiles the generated `.ts` files, which are ESM, as
CommonJS (`TS1287` under `verbatimModuleSyntax`), and Node warns (`MODULE_TYPELESS_PACKAGE_JSON`):
keep `"type": "module"`.

- `removeComments` (a `tsconfig.json` option), a formatter or any step that strips comments
  before the bundler runs deletes the marks: the output is then as large as before v0.3, never
  wrong. Measured with esbuild, Rollup and Rolldown; webpack (`optimization.innerGraph`) and
  Terser were not measured, so look at a bundle before relying on them.
- A decoder's returned value is not marked (a bundler drops an unused function whole), and the
  `$union<N>` constant of a `data` or `types` decoder is the one top-level value no mark can cover.
- `<last>.conformance.test.ts` registers its `node:test` tests when loaded, by design: run it with Node's test
  runner and never import it from a program.
- Each generated file declares its own `CanonEvalError` and `CanonTable`, but `instanceof
  CanonEvalError` is true for an evaluation error any generated file throws, so import the class
  from any one module and read `e.code`. A barrel that re-exports two generated modules with
  `export *` gets `TS2308`: name `CanonEvalError`, `CanonTable` and `CanonRow` from one of them
  (`export { CanonEvalError, type CanonTable } from "./items.js"`).
- Go: every output directory has its own `rt` package, so `*rt.EvalError` is one type per directory.
  Recognise an evaluation error from any directory through its method: `if e, ok :=
  recover().(interface{ CanonEvalCode() string }); ok { code := e.CanonEvalCode() }`.

## C++ names and `#define`s

`@cpp(defines: "P")` on an enum or a `const` writes `<last>.defines.gen.h` for legacy code:
`#define APP_MAIN 0`. Generated headers guard the names a package, and the packages it reads,
define. A generated C++ name that another package, one this package does not read, writes as a
`#define` cannot be guarded, so it is `E8005` (`foreignDefine`, or `foreignId`, `foreignDerived` or
`foreignFixed` by how the name is built), at the declaration, whatever the selection:
`APP_MAIN is declared for hud.Screen.APP_MAIN and written as a #define for windows.Window.MAIN, in a
package this one does not read, so its headers cannot guard it; rename hud.Screen.APP_MAIN with
@cpp(name:), or use a type of that package here`.

```canon windows/windows.canon
/// Window ids shared with legacy C++ code.
package windows

/// The windows. `@cpp(defines:)` writes `APP_MAIN 0` and `APP_OPTIONS 1` into a defines header
/// and guards every generated header against those macros.
enum Window @cpp(defines: "APP_") {
  /// The main window.
  MAIN
  /// The options window.
  OPTIONS
}

emit cpp { out: "@gen/windows", namespace: "windows", mode: types }
```

```text out/gen/windows/windows.defines.gen.h
// GENERATED by canon from windows/. DO NOT EDIT.
#pragma once
#define APP_MAIN 0
#define APP_OPTIONS 1
```

```canon hud/hud.canon
/// A package that does not read `windows`.
package hud

/// Screens.
enum Screen {
  /// Spelled like a define of `windows`; renamed in C++.
  APP_MAIN @cpp(name: "AppMain")
  /// Another.
  CREDITS
}

emit cpp { out: "@gen/hud", namespace: "hud", mode: types }
```

- Ways out, the one the finding names: `@cpp(name:)` on the declaration (`foreignDefine`, as `hud`
  does); the Canon rename of the name a derived C++ name is built on, which `@cpp(name:)` does not
  change (`foreignDerived`: a value's, field's, fn's or parameter's name); renaming a table id's
  entry (`foreignId`); or, always, a use of a type of the defining package in this one, which
  makes this package read it and so guard its defines (the only way for `foreignFixed`, a name
  the generator fixes, such as `Get` or `Decode`).
- A package writes defines when any of its cpp emits is `baked`, `data`, `types` or `defines` (`defines` mode
  writes nothing else, `## Modes`); a copy whose resolved cpp copy of the defining package is in `defines` mode reads
  nothing of it, so a name of another package that it defines is `E8005`
  `foreignDefinesOnly`, whose ways out always work: another `@cpp(defines:)` prefix, or a code
  cpp emit for the defining package and a use of one of its types. A local or a
  parameter of a translated fn is no generated name, but for the fresh `t<N>` and `n<N>` names
  the generator itself makes (CODEGEN.md §7.9): the C++ compiler reports a clash there.
- A name met only in a comment, a string literal or a character literal is not wrapped.
- A header that `emit text` renders is plain text to Canon: it cannot be guarded. When it defines
  the names of enum members, use `@cpp(defines:)` on the enum instead (`canon guide recipes`).

## Text files: `emit text` and `@text`

For a runtime that reads its own plain format (a legacy JSON file, SQL, a header): the file is
computed at build time and written as is. No marker, no `$schema`, no loader.

```canon tools/tools.canon
/// Plain files for a runtime that reads its own format.
package tools

/// Server limits.
record Limits {
  /// Players at once.
  players: Int(1..)
  /// Queue length; absent from the file when none.
  queue: Int?
  /// Session length, written in seconds.
  timeout: Duration = 30s @json("timeoutSec", unit: s)
  /// Ratio, written `1` for `1.0`.
  ratio: Float = 1.0
}

/// A `String` result is the file's bytes: nothing added, not even a final newline.
@text("_version.sql")
export fn versionSql() -> String { return "SELECT 3 AS contract;\n" }

/// Any other result is plain JSON.
@text("limits.json")
export fn limitsFile() -> Limits { return { players: 100 } }

emit text { out: "@gen/text" }
```

Written by `canon build` (a text fence of the guide tests holds each file's exact bytes):

```text out/gen/text/limits.json
{
  "players": 100,
  "timeoutSec": 30,
  "ratio": 1
}
```

```text out/gen/text/_version.sql
SELECT 3 AS contract;
```

```text out/tools/canon.outputs
# GENERATED by canon from tools/. DO NOT EDIT.
d3667e8ea17079fba34688b9c6d7f6f4261a4dd41896eebe8d5afdeea8f0cea1  @gen/text/_version.sql
127be29e8cc168459e7d23643b466527f11117bd4667840da6df79cce24e60f9  @gen/text/limits.json
```

- `@text("<file>")` goes on a public package-level `export fn` with no parameter and a result
  that is a `String` or has a wire form (`E8021` otherwise; `E8151`, `E8102` for a part with no
  wire form). The file name has no `/` or `\` and is not `.` or `..`; two names of one package
  equal ignoring case are `E8021`; so is a name ending in `.canon`, which the next run would read
  as a source of the project: `invalid @text file name "gen.canon": a .canon file is read as a
  source of the project; give it another extension`. `emit text` takes only `out` (a directory,
  or a list of copies); with no `@text` fn in the package it is `E8009`.
- A `String` result is written verbatim (UTF-8). Any other result is written as plain JSON
  (`canon guide data`, wire names): no envelope, no `$schema`; fields in declaration order under
  their wire names, a table as an object keyed by entry id, then one `\n`. A field that is
  `none` with `none` as its default is left out (no key); with `@json(none: X)` it is written
  `X`; `T? = d` holding `none` is `null`. `none` in a list or a map is `null`. A Float has one
  canonical spelling (`1.0` is written `1`): there is no option for indentation or float format,
  and `load` of the file at the result type gives the value back.
- An optional result (`T?`, `String?` included) that is `none` writes no file and is not listed
  in `canon.outputs`: gate a file by a flag that way. The file an earlier build wrote is removed.
- A `@text` fn is a leaf: the go, cpp, ts and json emits skip it, and nothing but a `test` may
  call it (`E8021`).
- In `types` mode, a public `@text` fn whose result is a map, a list or a keyed list also gets a
  decoder for its file: Go and C++ `Decode<Fn>File`, TypeScript `decode<Fn>File` and
  `parse<Fn>File`. `<Fn>` is the fn's name in the target without a final `File`: `tipFile` gives
  `DecodeTipFile`, never `DecodeTipFileFile`, and its errors name `TipFile`. `items` and
  `itemsFile` in one package reach one name and are `E8005`: put `@go(name:)`, `@cpp(name:)` or
  `@ts(name:)` on one of them.
- Prefer a typed result to building a string: the compiler checks the value, writes the names and
  omits absent fields, so no hand-written serializer (quotes, commas, escapes) is needed. A
  `String` result is for formats Canon does not write.
- Ownership: the package also writes `<pkg>/canon.outputs` (beside `canon.lock`): each text
  file it wrote, as its SHA-256 and its path. Commit it. The build overwrites a text file only if it is absent or listed
  there; an existing file that is not listed is `E8001`: `canon build --adopt <path>` takes it
  over, once. A listed file no longer written (a `none` result, a renamed or removed `@text`
  fn) is removed when its bytes are still the ones `canon` wrote, and leaves the list; an
  unlisted or hand-edited file is never touched. Two packages may write into one directory; one path written twice is `E8152`. A
  `.canon-text` left in an output directory by a 0.1 build counts as ownership once and is
  deleted.

## Shell and env files: `emit bash` and `emit env`

Two targets write a package's values as plain variables, for a script or a container, with no
generated type and no loader (SHELL.md).

- `emit bash` writes a file a bash script **sources**: `. ./config.sh`.
- `emit env` writes a `.env` file for Docker's env-file option, docker compose `env_file`, systemd
  `EnvironmentFile=` and the dotenv libraries. **Never source an env file**: its strings are not
  quoted for a shell, so `. ./app.env` (exporting or not) runs or redirects whatever a value's space, `;`,
  `&`, `|`, `<` or `>` says. A shell script reads the file of `emit bash`.

```canon settings/settings.canon
/// Settings a deploy script sources and a container reads.
package settings

/// The name a log line starts with.
const DISPLAY_NAME = "canon demo"

/// A greeting for a shell script only: the quote keeps it out of an env file.
const GREETING = "it's ready"

/// How long a request may take; a shell file holds its milliseconds.
const REQUEST_TIMEOUT = 30s

/// A kind of check, a row of `kinds`.
record Kind {
  /// Shown to the user.
  label: String(1..)
  /// How many it allows.
  max: Int(0..) @json("maxCount")
}

/// The kinds of check; `stale` went away and stays in the file, retired.
let kinds: table Kind = {
  name { label: "Name", max: 3 }
  size { label: "Size", max: 1 }
  retired stale { label: "Stale", max: 0 }
}

/// A service's settings.
record Service {
  /// The host it binds.
  host: String = "127.0.0.1"
  /// The port it listens on.
  port: Int(1..=65535) = 8765
  /// A directory for icons, when set.
  iconDir: String?
}

/// The service, every setting at its default but one.
let service: Service = { port: 9000 }

/// The ports to probe.
let ports: [Int(1..=65535)] = [80, 443]

emit bash { out: "@gen/shell/settings.sh" }
emit env {
  out: "@gen/shell/app.env"
  values: [DISPLAY_NAME, REQUEST_TIMEOUT, service]
  prefix: "APP_"
}
```

Written by `canon build` (a text fence of the guide tests holds each file's exact bytes):

```text out/gen/shell/settings.sh
# GENERATED by canon from settings/. DO NOT EDIT.
# shellcheck shell=bash disable=all
DISPLAY_NAME='canon demo'
GREETING='it'\''s ready'
REQUEST_TIMEOUT=30000
unset KINDS_KEYS
declare -ga KINDS_KEYS=()
KINDS_KEYS[0]='name'
KINDS_KEYS[1]='size'
KINDS_KEYS[2]='stale'
unset KINDS_LABEL
declare -gA KINDS_LABEL=()
KINDS_LABEL['name']='Name'
KINDS_LABEL['size']='Size'
KINDS_LABEL['stale']='Stale'
unset KINDS_MAX_COUNT
declare -gA KINDS_MAX_COUNT=()
KINDS_MAX_COUNT['name']=3
KINDS_MAX_COUNT['size']=1
KINDS_MAX_COUNT['stale']=0
unset KINDS_RETIRED
declare -gA KINDS_RETIRED=()
KINDS_RETIRED['stale']=true
SERVICE_HOST='127.0.0.1'
SERVICE_PORT=9000
unset SERVICE_ICON_DIR
PORTS_LEN=2
unset PORTS
declare -ga PORTS=()
PORTS[0]=80
PORTS[1]=443
```

```text out/gen/shell/app.env
# GENERATED by canon from settings/. DO NOT EDIT.
APP_DISPLAY_NAME=canon demo
APP_REQUEST_TIMEOUT=30000
APP_SERVICE_HOST=127.0.0.1
APP_SERVICE_PORT=9000
```

Options (any other, `mode` included, is `E8003` `option`; one `emit bash` and one `emit env` per
package, `E8002` `once`):

- `out` (required): a file, a root name with a `bash` or `env` template of `out_templates`, or a list
  of them; each entry is a copy of the same bytes. A `bash` file name ends in `.sh`, with a
  character before it and not starting with `.` (`E8009` `shOut`). An `env` file name is `.env`,
  `.env.<word>` (`<word>` of `A-Z a-z 0-9 _ -`, never `canon-tmp`: `.env.production`), or ends in
  `.env` with a character before it and does not start with `.` (`app.env`), else `E8009` `envOut`. A template is judged on its fixed text: a `bash`
  template ends in `.sh` written after a placeholder or other text, an `env` one is `.env`,
  `.env.<word>` or ends in `.env` after at least one character (`{dotted}.env`); `{dir}` or `{dotted}` alone
  is `E1019` `sh` or `env`.
- `values`: public `let`s and `const`s of the package, each once (`valuesTwice`; a name that is
  neither is `E8009` `shellValues`; an empty list is `valuesEmpty`). Without it, every public
  `const`, then every public `let`, in declaration order. Never written: types, functions, `input`
  fields, `local` declarations. `values` may name `const`s here, which no other target allows.
- `prefix`: a constant string, `""` or `^[A-Z][A-Z0-9_]*$` (`E8009` `prefix`), put before every name as
  written: `prefix: "APP_"` gives `APP_SERVICE_PORT`.
- An emit that would write no name (no public `let` or `const`, or only `input` fields) is `E8009`
  `shellEmpty`: remove it. An `env` file whose values are all `none` still holds its first line.

### Names

A name is the prefix, then the upper-snake of the declaration's Canon name (`maxQuestsPerStyle`
gives `MAX_QUESTS_PER_STYLE`), then `_` and the upper-snake of each field's **wire name**: its
`@json("...")`, else its Canon name under the nearest `@json(case:)`. A field `max` with
`@json("maxCount")` of the table `kinds` is `KINDS_MAX_COUNT`. A `@json(path:)` or `@json(pairs:)`
field takes its name from its Canon name under its case, and `canon edit` gives it no positional wire
name, so its shell name follows a rename of the field.

- A collection adds `_KEYS` (the keys, in order), `_LEN` (the element count of a list) and, for a
  table, `_RETIRED` (an associative array: retired key to `true`; a table always writes it, empty
  when nothing is retired). Retired entries are written like live ones (`canon guide stable`).
- Every name is an identifier: a name starting with a digit is `E8011` `shellName` (give the emit a
  `prefix`, or rename the declaration); a wire name with another character (`@json("max-hp")`) is
  `E8011` `derived` (leave the declaration out of `values`, or select a `let` that projects it).
- Two names equal byte for byte are `E8005` `shell` (`fooBar` and `foo_bar`; a table `n` with a field
  `keys` and `N_KEYS`): rename one, give a field another wire name, or leave one out of `values`.
- **Reserved names**, each refused for the harm its file can do, `E8011` `shellReserved`; the way
  out is a `prefix`, or `values` without the declaration. `bash`: a name the shell, POSIX or the
  dynamic loader gives a meaning (`IFS`, `PATH`, `HOME`, `PS1`, `USER`, `TERM`, `LANG`, `TZ`, `TMPDIR`, `SHELL`, `HOSTNAME`, `LINES`, `COLUMNS`, `RANDOM`, `SECONDS`, `UID`, every
  `BASH_`, `COMP_`, `DYLD_`, `LC_`, `LD_` and `READLINE_` name, and the rest of SHELL.md SH-17's list),
  since sourcing would assign it in the running shell. `env`: only the names that change what the
  process executes: `PATH`, `LD_*` and `DYLD_*`; `TZ`, `LANG`, `HOME` are fine there.
- Names depend on types and the prefix, never on values, so `canon check` finds every collision and
  reserved name. Canon judges each file alone: two files one script sources may collide; a `prefix`
  keeps them apart.

### What is written

| Canon | `bash` | `env` |
|---|---|---|
| `Bool`, an integer, `Float` | bare: `true`, `9000`, `1.5` | the same |
| `Duration` | its milliseconds, bare | the same |
| `String`, an asset | `'...'`, an apostrophe written `'\''` | unquoted (rule B below) |
| an enum member | its wire value as a string, never its code (`@json(codes)` included) | unquoted |
| a `ref` | its key as a string; a keyed list's key read to its chain's leaf; never a code | unquoted |
| `none` | `unset NAME` (every name the type writes there) | no line |
| a record | its fields, `NAME_FIELD`, in order | the same |
| a list, map, keyed list, table of scalars or of records of scalars | arrays (below) | **refused**: `E8019` `env` |

- Every string is quoted in a bash file, always, even when it needs nothing; nothing inside the quotes
  is read by sh or bash. A line break is written as it is, inside the quotes. A file never writes
  `readonly`, `export`, `eval` or a command.
- Arrays are assigned element by element, never `N=( ... )`: `unset N`, a global `declare` of an indexed array (an associative one for anything keyed), then `N[0]='...'` or `N['key']=...`. A list of scalars is
  `N_LEN` and an indexed array `N`; a list of records `[R]` is `N_LEN` and one indexed array per leaf,
  `N_<LEAF>`; a map of scalars is `N_KEYS` and an associative array `N`; a table, a keyed list
  `[R] keyed by f` or a map of records is `N_KEYS` and one associative array per leaf of the record,
  `N_<LEAF>`, keyed by the entry's key (a table adds `N_RETIRED`; a keyed list writes no `_LEN`). A `none` element is an absent index or key, while `_KEYS`
  still lists it and `_LEN` still counts it. A dependent map `{e in t: D(e)}` writes the selected
  branch of its type function; a `Never` branch is `none`.
- Only one collection lies on a path from a declaration to a leaf (`bash` has one array level).
- The floor is **bash 4.2** (the global `declare`), from bash's documentation; it was run on bash 5.1, 5.2 and 5.3 only. A file whose selected declarations
  hold **no collection** is POSIX sh, and dash and busybox ash source it unchanged. bash 3.2 (macOS's
  `/bin/bash`) fails a file with an array at the global `declare` (not run). zsh, ksh, fish, csh and PowerShell are
  not supported.

### Rule B: what an env value may hold

A string is written to an env file only when it holds none of the characters below. Docker, compose,
systemd, node dotenv, godotenv and gotenv then all read it as the same bytes. Rule B is the strictest
set: it also refuses some characters every reader reads alike (a tab, `"` or `'` inside), so that one
rule holds wherever a character stands. A string that breaks it is refused, at the declaration naming
the field's value path, **once per field**, at its first place (`E8156`):

- `envChar`: a control character (U+0000-U+001F, so a tab and a line break, U+007F, U+0080-U+009F),
  or any of `"` `'` a backtick `$` `\` `#`, anywhere; the message names the character.
- `envEnd`: white space or U+FEFF as the first or last character (a trailing space is refused).
- `envLine`: a line `NAME=text` past 65,535 bytes.
- Everything else is written as it is: letters of any script, interior spaces, and `! % & ( ) * + , - . / : ; < = > ? @ [ ] ^ _ { | } ~`. The empty string is `NAME=`.
- `nul` (U+0000 in a string, a key or an asset path) is refused in both targets: change the value or
  key, or leave the declaration out of the emit's `values`. `emptyKey`: an empty map or keyed-list key
  in `bash`, which bash refuses as a subscript: change the key, or leave the declaration out.
- When several apply to one string, `nul` wins, then `envChar`, `envEnd`, `envLine`. A refusal
  of a type (below) comes first, and its values are not walked.

For `envChar`, `envEnd` and `envLine` the way out is to write the declaration with `emit bash`, or to
leave it out of the env emit's `values`: in the example above `GREETING` has an apostrophe, so the env
emit lists the others.

### What has no shell form

| Part | Finding | Way out |
|---|---|---|
| a variant, or a `Case` type (`V.c`) | `E8019` `bash` or `env` | a record with an enum field and optional fields (a `Case` type: a record holding the case's fields) |
| a collection inside an element of a collection (`[[T]]`, `{K: [T]}`, a list field of a table's record) | `E8019` | a `let` that projects what the script needs into one level |
| any list, map, keyed list or table, in `env` | `E8019` `env` | `emit bash`; a `String` `let` built with `join` |
| a record that contains itself (`record R { next: R? }`), an optional included | `E8019` | hold the link as a `ref` into a table, which writes a key |
| `Range`, a function type, `Pair`, a variant kind, a `Define` record or a define table | `E8151` `shell` | leave it out of `values` |

Every row's other way out is to leave the declaration out of `values`.

A `ref` into a table (or a define table) is written as its key and has a form. The check goes
down a declaration's type and stops at the outermost part without a form.

### For the script that reads the file

```sh
. ./settings.sh                       # with the ./ : dash and bash in POSIX mode look a bare name up in PATH
for id in "${KINDS_KEYS[@]}"; do
  [ -n "${KINDS_RETIRED[$id]-}" ] && continue          # live entries only
  printf '%s\n' "${KINDS_LABEL[$id]-}"
done
printf '%s\n' "${SERVICE_ICON_DIR-none}"              # none is unset: ${N-default}, ${N+set}
set -a; . ./settings.sh; set +a                         # export the scalars
```

- `${A[$k]-}` and `${A[$k]+set}` are safe with any key. `[[ -v A[$k] ]]`, `(( A[$k] ))` and `unset
  A[$k]` expand the key again: never use them with a key read from data.
- `none` is `unset`: under the shell's nounset option write `${N-}`.
- **An array that became a scalar** (a name that changed shape between two versions of the file):
  bash assigns `N=x` to `N[0]`, so the old elements above index 0 stay. Sourcing a newer file over an
  older one is exact for every name that kept its shape (each array is `unset` before it is declared, and a `none` is written as `unset`);
  for a name that changed shape, start a fresh shell or `unset` those names before sourcing (SH-10).
  An array that became another array kind (a list that became a map) is exact.
- **Cost**: sourcing takes about 3 µs and 150 bytes per array element, every time. A table of 7,696
  rows and 90 fields (35.8 MB) sources in 2.1 s and 120 MB; a lookup costs 0-2 µs. Past 100,000
  element assignments the build warns `W8032` (once per emit, with the count): never an error, since
  the size is the reader's choice. Large data is `emit bin` (`canon guide binary`), not a shell file.
- Numbers: shell arithmetic reads integers; use `awk` or `printf '%f'` for a float. `bc` does not read
  `e`-notation (`1e+21`).

### Output ownership

`canon build` overwrites an existing output of either target only if its first line is
`# GENERATED by canon from <dir>/. DO NOT EDIT.` (any `# GENERATED by canon ... DO NOT EDIT.` line);
a hand-written file there is `E8001` and nothing is written (`--adopt` refuses it). `.env` and
`.env.<word>` are valid names, written and owned like any output; the stray scan skips hidden files,
so a `.env` no emit writes any more is never reported: delete it by hand. A file named
`.env.canon-tmp` is refused (`E8009` `envOut`): it is the build's own staging name.

`canon.outputs` never lists a shell or env file.

A field's wire name keeps the shell name stable through a `canon edit` rename; a renamed declaration
changes its names at the next build.
