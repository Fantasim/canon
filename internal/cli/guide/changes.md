# What 0.4 changed in the meaning of existing source

Compiler 0.4 reads language `0.2` and only it. A `project.canon` that says `canon: "0.1"` is
`E1001` (`retired`), which sends you here: some source that checked before means something else
now, and the compiler never reinterprets older code silently (SPEC §3.1). One semantics, no 0.1
mode.

## The edit

One line in `project.canon`: the version string after `canon:` moves from `0.1` to `0.2`. The
file's other lines stay as they are; the head reads:

```text
project acme {
  canon: "0.2"
}
```

Then run `canon check`, `canon test` and `canon build`, and read what moved (the list below says
where to look). A project with a view model or a manifest regenerates them: the view model says
`"language": "0.2"`, the manifest says `language 0.2`. Source that neither the numbered sections nor
the re-check list below touches behaves as before. New names (the bit functions, `Float32(x)`) and a
wider translated subset are not changes of meaning: they were errors, or refused, before (`sqrt` and
`pow` existed in 0.3: section 7 says what moved in `pow`).

## 1. `Float32` arithmetic is binary32

Before, `Float32` was a `Float` in expressions: `a * b` on two `Float32` values was computed in
binary64 and rounded only where stored. Now an operation whose float operands are all `Float32`
(`+ - * /`, unary `-`, `abs`, `min`, `max`, `clamp`, `sqrt`, `sum`) is one binary32 operation,
rounded to nearest-even, as C++ `float` computes it. A `Float32` with a `Float` still widens and
computes in `Float`; an `Int` with a float is still `E3007`.

What to re-check:

- Every value computed from `Float32` operands may differ in the last binary32 digit, and so may
  an `Int(...)`, `round` or comparison of it (a legacy `(int)(a * b)` on `float` is the case this
  was made for). A `Float32` result that overflows binary32 is `E4104`.
- The text of a `Float32` expression is its binary32 value's (`String(x)`, templates, `canon
  explain`, messages): `canon explain` output and `expect` messages move with the values.
- A literal that meets a `Float32` (an operand, a branch, an argument, `Float32(...)`, a bound) is
  a binary32 literal rounded once, so `f32 == 0.1` is now true where it was false, and
  `Float32(1.00000005960464477550)` is `1.0000001`, not `1`.
- In translated functions `Float32` is `float32`, `float` and `number` everywhere, package-level
  functions included: the Go and C++ signatures of a package-level function taking or returning
  `Float32` change from `float64` and `double`. Rebuild and fix the callers.
- A `Float` passed where a `Float32` is expected is rounded at that position (`E3202` if it
  overflows); a `Float32` stored or joined into a `Float` keeps its exact value as a `Float` and
  no longer carries the binary32 tag, so `copy: Float = r.a` writes `0.10000000149011612`, not `0.1`.

```canon changes/changes.canon
/// What `Float32` means in language 0.2.
package changes

/// A binary32 value: `0.05` is stored as its nearest binary32.
let level: Float32(0.0..=0.05) = 0.05

/// A literal beside a `Float32` is a binary32 literal.
let third: Float32 = 1.0 / 3.0

test "a Float32 literal is binary32" {
  expect level == 0.05
  expect third * 3.0 == 1.0
}
```

## 2. The bounds of a `Float32` refinement are `Float32` values

Before, `Float32(0.0..=0.05) = 0.05` was `E3204` ("0.05 is outside 0.0..=0.05"): the stored
binary32 value was compared with the bound as a binary64 number. Now the bound is a binary32 value
too, so `Float32(..=0.1)` admits the stored `0.1` and `Float32(..0.7)` excludes it. Re-check by
building: a value that was refused is accepted, and the bound constants of generated code move
(a field `level: Float32(0.0..=0.05)` of a record `Profile` has `Profile_LevelMax` holding
`0.05000000074505806`, the binary32 bound written with exact binary64 digits); refinement texts in messages and docs keep the shortest binary32 digits (`0..=0.05`).
No data file changes.

## 3. A literal or a conversion keeps an entry's identity in a keyed list

Before, a record put into a keyed list by a list literal or a conversion (a comprehension, a
function result, a plain list stored as a keyed list) could lose or change the identity of an entry
silently: `xs.contains(e)` was false for `[e]` built by a literal and true when assigned. Now such
a record is keyed by its key field, and an entry keeps its own identity, as an assigned entry
does; an entry whose key is another key is `E4004` (`literal`), at the element:

```text
keyed-list element: the entry's key z is not x, its key field; write { ...e } for a copy keyed x
```

The way out is a copy, `{ ...e }`, or the key field written. Re-check: `canon check` for a new
`E4004`, and `contains`, `indexOf` and `==` on a keyed list built from entries of a table.

## 4. A function type's float widths are compared

`fn(Float) -> Float32` is no longer a `fn(Float) -> Float`, through one `?` on either side: such a
function value where the other is expected is `E3002`. 0.3 accepted it, with no conversion, and
stored a wrongly tagged value. Re-check: `canon check` for a new `E3002` at a function passed or
stored by its type. The way out is a lambda that converts: `x => Float(f(x))`.

## 5. A range that admits no value is empty

A range that admits no value of its type is `E3023` (`empty`) where 0.3 accepted it:
`Int8(..=-129)`, `P(-5..-1)` with `type P = Int(0..)` (a refinement on a named type adds to its
own), and `Float32(..-3.4028235e38)` (a float range is judged at its width; TYPES.md §7.4). The
last one made generated Go that did not compile. Re-check: `canon check`. The way out is to write the range
you meant, or to drop it.

## 6. A numeric type parameter binds to the join of its arguments' own types

A built-in with a `Num`, `NumD` or `Flt` type parameter (`min`, `max`, `clamp`, `abs`, `sqrt`...)
binds it to the join of its arguments' own types; a literal, or an `if`, `match` or `??` whose
every result is a literal, is left out of the join, and a float keeps its own width. So
`min(1.0 / 3.0, 2.0)`, which 0.3 refused with `E3008`, now binds `Float`. Re-check: the values and
types of calls that mix `Float`, `Float32` and literals. The way out is to convert the argument where
you mean a width: `Float32(x)` or `Float(x)`.

## 7. `pow` values

`sqrt` and `pow` are not new, but two values of `pow` moved (a value can move by one unit in the
last place):

- an integer-literal exponent (`pow(x, 2)`) takes the `Int` row, computed by binary powering
  (STDLIB.md §2.2); 0.3 used `math.Pow`;
- a build-time `pow` with a `Float` exponent is correctly rounded, the same bits on every host.

Re-check: build-time values computed with `pow` and the lookups over them. A translated
body takes the `Int` form only.

## Also re-check: changes of class, not of meaning

A v0.3 project can meet these too; `canon guide emit` has the details.

- Finite `export fn` over 8,193 to 65,536 combinations were lookups and are now translated: C++
  loses `constexpr`, and `E9002` (`translated`) says the body is not portable. (0.4 also changed such
  a package-level function's result types; 0.5 does not: "What 0.5 changes".) A fn taking a `ref`
  over more than 8,192 cells is `E9002` (`cells`). A package-level fn is now a lookup when every
  parameter is finite (an integer bounded on both sides counts) and the combinations number at most
  8,192.
- Recursion between translated functions is `E9001` (`recursion`), and a `for` that can run more
  than 1,000,000 iterations is `E9010`: write a bounded `for`.
- An integer literal TypeScript cannot hold, in a translated body, is `E8101` (`literal`): add
  `@ts(bigint)` to the fn.

## What is not a change

- Language `0.2` source builds in 0.4 with the same wire formats, the same generated names and the
  same data files, except for the `Float32` values above; ids in `canon.lock` do not move. (0.5 moves
  generated code and files: the section below.)
- Generated runtimes (`rt.go`, `canon_runtime.h`, the TypeScript helpers) are regenerated by
  `canon build`: regenerate every output of a project with one canon (`canon guide emit`).

## What 0.5 changes

The language is unchanged: source stays `canon: "0.2"`. What moves is generated code and the files
`canon build` writes. A few sources need an edit; the list says which. Rebuild every output once, the
code and the data that read each other together, then re-check what the list names.

- Every `$schema` changes once: the fingerprint text becomes `canon-fp v2`, because the coded ids join
  it (below). A reader refuses a file whose `$schema` differs from its own: a reader built before
  refuses a file written after, and a reader built after refuses a file written before (a binary
  file with an `E8154` schema text), until both are rebuilt.
- A typed id carries its code, for a stable table with an integer `@stable` field (the first
  subsection).
- A package-level `export fn` returns its declared result types whatever its class. In 0.4 a function
  whose domain grew past 8,192 cells, or that gained or lost a record parameter, changed its result
  types between the declared ones (`uint8`, `time.Duration`) and `int64` and milliseconds; now the
  sized integer, `Duration` and optionals of them come back as the declared types in every class. What
  still differs when a function is translated: C++ loses `constexpr` and returns `std::string` for a
  `String`, and Go returns a `ref` result's key (`canon guide emit`). A caller that relied on 0.4's
  `int64` result of a translated function now gets the declared type: fix its conversions.
- Record layouts change, behind getters that do not. C++ records keep their optionals in a private
  nested `opt_t` whose setters take the presence with the value; Go records keep the presence of
  optional fields in a `present_bits` array and their members in alignment order, in every mode.
  Getter types and make-hook signatures stay as they were. Code that reads a record through its
  getters is unaffected; nothing else could reach the private storage.
- `data` mode reads only the binary file `emit bin` writes. The JSON loaders of `data` mode are gone:
  Go's and C++'s `Load<V>` over JSON and TypeScript's `parse<V>` and `decode<V>`; `types` mode keeps
  its JSON decoders, and `emit json` still writes JSON, for tools and review. `canon decode <file>`
  prints a `.cbin` file as that JSON (`canon guide binary`).

Source edits 0.5 requires:

- A package with a `data` emit adds an `emit bin` writing each value that emit selects, and each
  `@reload` value: otherwise `E8153` (`notWritten`, `reload`). The values `emit bin` writes then meet
  the binary rules: `E8151` `zeroSize`, `E8019` `bin`, `E8155`.
- A record with two integer `@stable` fields keeps `@stable` on one: `E6003` (`codes`).
- A `canon:` value with a leading zero (`"0.02"`, `"00.2"`) or `0.0` is `E1010`: write `"0.2"`.

What to re-check, in this order: a package with a `data` emit has its `emit bin` (`E8153`); rebuild
code and data together once (`canon build`); replace any program that loaded a `data` file's JSON
with the binary reader of `canon guide binary`, and ship the `.cbin` files; the code named in each
subsection below; callers of a translated package-level function that relied on its `int64` result.

### A stable table with an integer `@stable` field has a coded id

A `stable table` whose element has a `@stable` field of an integer type is a coded table
(`canon guide stable`). Its generated id carries each entry's code, in Go, C++ and TypeScript, in
`baked`, `data` and `types` mode alike (`embedded` is refused by `check` in this release).
Nothing in the source changes, and a `ref` is still its key on the JSON wire.

What changes in generated code:

- Go: in `data` and `types` mode the id was `type XID string`; it is now an opaque
  `struct{ position uintN }`, with `Code()`, `XIDFromCode`, `XIDCount`, `XIDMembers` and
  `XIDLiveMembers`. An untyped constant or a string no longer converts to it. A baked id keeps
  its shape and gains the same functions.
- C++: the underlying value of the id's `enum class` is the code, not the entry's position, and
  `ToPosition` gives the position. In `data` and `types` mode the id was a `std::string`; it is
  now an `enum class`.
- TypeScript: in `data` and `types` mode the id was `string` and is now the key union; `XIdCodes`
  and `xIdFromCode` are added in every mode, and `XIdMembers`/`XIdLiveMembers` in `data` and
  `types`.
- The id is closed in every mode. A `types` decoder refuses a key the id lacks
  (`unknown value <key>`), and a data file from a build with other entries is refused at
  `$schema`. The way out, where a program must accept newer keys, is `open: [t]` on its `types`
  emit.
- An element with two integer `@stable` fields is `E6003` (`codes`): give the second number a
  stable table of its own.

Re-check: `canon build`, then the code that held such an id as a string, converted it to or from
an integer, or stored a C++ id's value as a position. `canon guide stable` has the shapes and
how to turn a `@codes` enum and its table into one coded table.

## What 0.5.3 changes

C reads binary data files: `emit c { mode: data }` (`canon guide c`, "Data files"). Source stays
`canon: "0.2"`.

- `emit c` in `data` mode was `E8019` (`unbuilt`); now it builds, and writes `canon_c_bin.h` and
  `canon_c_bin.c` beside `canon_c.h`. `embedded` is still `E8019`. The values need an `emit bin`
  (`E8153`), and only tables, keyed lists and records are read (`E8015`). A map with dependent keys or
  values is `E8019`, as in every `data` emit.
- With a C `data` emit, a `#define` of a `canon_c_bin.h` name, an `Open` parameter name or a
  container member name is `E8005`: rename the `#define`. A `#define` with the name of a view member
  still builds: include the defines header after the generated headers.
- As for the other data emits, `canon rename` keeps the old wire name of a field a C `data` emit
  reaches (a `@json("…")` appears in the source), and one whose wire name starts with `_` is `W0004`.
- C: a value passed as an id or an enum is judged as it is, never cut to the type of its code, so a
  value no member holds no longer finds the member its low bits name. `baked` outputs change:
  rebuild every file that includes a regenerated header. An optional field of a record that holds
  nothing gains a presence reader, `..._Get<F>(view)`.
- Go: a snapshot now looks up every ref into another of its values, map values and nested lists
  included, so a file whose key names nothing there is refused (`noEntry`): rebuild the data files
  together.
- `canon rename` removes a positional wire name equal to the new name's default only on a field a
  data or load output reaches; on any other field it stays.
- `canon edit` and `canon rename` refuse a new key that a word already written would then name
  instead of the value it names now (`would change what another name refers to`): choose another key,
  or write that word qualified first. A rename no longer touches a word reported ambiguous (`E2101`).
- An edit or a rename no longer writes a reference as a string that is also a literal of its union
  (`ref items | "all"`): it writes the bare key, or is refused where a bare key cannot stand, as in a
  JSON source. An edit whose `undo` would be refused for one of these two reasons is refused too.
- An amendment of an entry that does not exist is `E1905` also where its value's type takes
  arguments.

## What 0.5.2 changes

One new emit target, `c` (`canon guide c`), and one fix that can change a value. Source stays
`canon: "0.2"`, and every file 0.5.1 writes is written again byte for byte (DECISIONS 713), except
where the fix applies. Before 0.5.2, `emit c` was `E8003` (`target`); now it is valid.

The fix (DECISIONS 768): in `entry xs.k { ... }` of a keyed list, the key field is filled first, as in
the inline form. Re-check only such entries:

- A field whose default reads the key (`label: String = id`) had no value there, with no finding, or
  stopped the compiler. It now has the value the default gives, and the output changes with it.
- A key whose own `where` reads its list is now `E4301` there, as it always was inline: move that rule
  to a `check` of the package.

What the target brings:

- `emit c { out: "c/" }` writes C99 headers, `.gen.c` files and the runtime `canon_c.h`. Modes `baked`
  (default) and `types`; `data` comes later. Options: `out`, `mode`, `values`, `prefix`, `header`.
- `@c(name:)` renames a C name, as `@go`, `@cpp` and `@ts` do for theirs. A C emit writes the
  `.defines.gen.h` C++ writes.
- New findings, only for a project that uses the target: `E8002` (`prefix`), `E8004` (`copyMix`), `E8005`
  (`prefix`), `E8009` (`cPrefix`, `cHeader`), `E8011` (`cReserved`, `cLibrary`) and `E8019` kinds for
  what C does not take (`canon guide errors`).
- A C and a C++ emit need different directories (`E8152`). `canon build --target c` builds only C.

## What 0.5.1 changes

Additive: two emit targets, `bash` and `env` (`canon guide emit`). Nothing 0.5 accepted changes meaning or
output (DECISIONS 712): source stays `canon: "0.2"`, every file 0.5 writes (generated code, data files and
their `$schema`, `canon.lock`, `canon.outputs`) is written again byte for byte (713), and no source needs an
edit. Before 0.5.1, `emit bash` and `emit env` were `E8003` (`target`); now they are valid.

- `emit bash { out: "config.sh" }` writes a file a bash script sources; `emit env { out: ".env" }` writes
  a `.env` file for Docker, compose, systemd and dotenv readers, never to be sourced. Options: `out`,
  `values` (public `let`s and `const`s) and `prefix`; any other is `E8003`.
- New findings, only for a project that uses the targets: `E8009` (`shOut`, `envOut`, `prefix`,
  `shellValues`, `shellEmpty`), `E1019` (`sh`, `env`), `E8019` (`bash`, `env`), `E8151` (`shell`), `E8005`
  (`shell`), `E8011` (`shellName`, `shellReserved`), `E8156` (`nul`, `emptyKey`, `envChar`, `envEnd`,
  `envLine`) and the warning `W8032` (`canon guide errors`).
- A project that writes neither emit builds the same files with the same hashes as with 0.5; only the
  `E8003` and `E1019` target messages now list `bash` and `env`.
- A new `out_templates` target may be `bash` or `env`; the shell files are owned by their first-line
  marker, never listed in `canon.outputs`, and `.env` is a valid file name (`canon guide emit`).
