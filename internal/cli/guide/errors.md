# Errors

The loop that fixes them: `canon guide` (index).

## Reading a finding

```text
error[E3501]  shop/data/deals.json:2:14
  deals[0].item: unknown key bow in items
  expected by shop/shop.canon:12 (item: ref items)

error[E4102]  shop/shop.canon:19:33
  h: division by zero
  in half (shop/shop.canon:21)

error[E3002]  shop/shop.canon:30:17
  expected Int, found String

3 errors, 0 warnings in 1 package (3 ms)
```

- Header: `severity[code]`, then where the value is written: a `.canon` literal or a loaded file
  (JSON adds a `pointer`). A record check reports at the record (or its `at field`), a block
  check at the value given to `fail`/`warn`.
- `<value path>: <message>` is an evaluation finding about data: fix it with `canon edit` at
  `"<package>:<path>"`, or fix the rule. `expected by` is the rule (declaration or check) it was
  held to; `in <fn>` lines are the Canon stack.
- No path: a static finding (syntax, names, types, also in a literal). Fix the text by hand, then
  `canon fmt`. A declaration with a static error is not evaluated, so fixing it can reveal
  more findings.
- A failed value is poisoned: what reads it reports nothing more. Fix the first finding of a
  value, then check again.

## Common codes

| Code | Fix |
|---|---|
| `E1001` | `canon:` names a language version this compiler does not read: `retired` (`"0.1"`: its meaning changed) says to read `canon guide changes` and move the line to `0.2`; `newer` names a version from the future |
| `E1010` | `canon:` is not `"MAJOR.MINOR"` without a leading zero, or is `0.0`: write `"0.2"` |
| `E1116` `E1117` | syntax; `E1117`: a `,` or newline between items |
| `E1118` | an annotation where it is not allowed; a `@go`, `@ts` or `@cpp` annotation on a `local` declaration, or inside one: nothing generates a local, so remove the annotation, or drop `local` to emit it |
| `E1013` | a required root is not on this machine: clone it there, place it in `project.local.canon`, or list it in `optional_roots` |
| `E1014` `E1009` | `project.local.canon` holds more than a `roots` map of declared roots; `optional_roots` names a non-root |
| `E7009` `E3705` | a `load` or `asset` under an absent optional root: place the root, or check other packages |
| `W8024` `E8023` | outputs skipped under an absent optional root (build); `build --check` refuses them: CI needs the root |
| `E8022` `E8025` | a relative include or import between roots placed differently, or climbing above the project: emit a copy under the same root |
| `E1138` | a quoted word that is not one of the words that need it: write it without backticks (`` `return` `` is quoted, `` `kind` `` is `kind`) |
| `E1017` `E1018` | `tiers`: a name that is not an identifier, a path listed twice; a package no path places, or a path that places none |
| `E1019` | `out_templates` in `project.canon`: a target that is not an emit target (`target`: the targets are `go`, `cpp`, `c`, `ts`, `json`, `bin`, `bash`, `env`, `view` and `text`), a placeholder other than `{dir}` and `{dotted}`, a template starting with `@`, a path with an empty, `.` or `..` segment, a character outside `A-Z a-z 0-9 . _ -` and `/`, or a `ts` template not ending in `.ts`, a `bash` template not ending in `.sh` after other text (`sh`), an `env` template that is not `.env`, `.env.<word>` or a name ending in `.env` after other text (`env`: `{dir}` and `{dotted}` alone are refused, since a placeholder never supplies an ending), a target written as a string (`go`, not `"go"`) (`canon guide emit`) |
| `E2007` | an import climbs `tiers`: import the same or an earlier tier, move the code down, or change `tiers` |
| `E1125` `E1126` | reserved word as a name: rename; keep a wire name with `@json` |
| `E2102` | unknown name: typo (also beside a literal: `weigth < 5`), missing `import`, or a key the table does not have |
| `E2103` `E2106` | write `ref <collection>`; a name declared twice |
| `E3001` | annotate the public `let`: `let n: T = ...` |
| `E3002` `E3311` | wrong type; an Int where a float is expected: `Float(i)`, or `Float32(i)` for a `Float32` |
| `E3003` | no such field or method: typo, or a case field read without `match`/`is` |
| `E3008` | type not inferable (only literals): annotate; `.f > 1` is not a lambda: `x => x.f > 1` |
| `E2109` | `it` outside a `where` predicate (never a key: write `"it"` for the key) |
| `E3301` | unknown field: remove it, fix the wire name, or `load(..., partial: true)` |
| `E3302` | missing field: give it, or add a default to the field |
| `E3101` `E3102` | keys of tables, keyed lists and `@stable` values are unique |
| `E3316` | an `@json` form on the wrong type or two fields on one wire key; `enumWire`, `caseWire`: two enum members or two cases on one wire, give one another wire (`= "..."`, `@json("...")`); `nul`: a wire name holding U+0000, write another character (`canon guide wire`) |
| `E3320` | an item not allowed in that literal: a spread in a table literal, so an `expect package` substitution writes every entry |
| `E3201` | out of a sized integer or `Duration` range |
| `E3204` `E3205` `E3206` | range or length, regex, `where`: fix the value or the refinement |
| `E3315` | `null` in a required field: make it `T?`, or fix the data |
| `E3402` `E3403` | may be `none`: `if x != none`, `??`, `?.`, `!` |
| `E3026` | a key tested with `in` on a table or keyed list: `xs.hasKey(k)` (a map: `k in m`) |
| `E3028` | a type after the first alternative of `A \| "lit"`: write a string literal, or a variant for a choice of types (`"x"?` and `["x"]` are types too) |
| `E3027` | a name in scope used as a key but not a value of the key type: write the key as a string (`"n"`), for an enum or union key type a member of it, or for an integer key type, sized or refined, a key of that type (`write a key of type Int`; where a `ref` is expected, only a literal: `write the key as a literal of type Int`) |
| `W3001` | `x: T? = none`: remove the `= none` (`canon fmt` does) |
| `W8031` | an entry position, or a number or text made from one, is written to an output: write the entry's key or a `@stable` field, or wrap it in `positional(…)` to write it on purpose |
| `W8032` | an `emit bash` file writes more than 100,000 array elements, once per emit, with the count: each costs about 3 µs and 150 bytes every time the file is sourced; never an error: `emit bin` is the form for large data (`canon guide binary`) |
| `W1912` | an amend path selects an entry by position (`[#n]`): select it by key |
| `W3002` | `E.members.first(m => m.name == s)` visits every member: write `E.named(s)` |
| `E8005` | two generated names collide: put `@go(name:)`, `@cpp(name:)` or `@ts(name:)` on one; `foreign…`: a C++ name that a package this one does not read writes as a `#define` (`foreignDefinesOnly`: the writer's cpp emit is in `defines` mode, which nothing reads: change the prefix, or give it a code emit and use its types), and the finding names the way out: `@cpp(name:)` on the declaration (`foreignDefine`), the Canon rename of the source of a derived name (`foreignDerived`), renaming a table id's entry (`foreignId`), or, always, a use of a type of that package in this one (`foreignFixed` has only this; `canon guide emit`); `shell`: two variable names of one `emit bash` or `emit env` file are equal (`fooBar` and `foo_bar`, a table `n` with a field `keys`): rename one declaration, give a field another wire name, or leave one out of `values`, since these targets have no `@…(name:)`; for `c`, one scope for the whole program: rename with `@c(name:)` or a Canon rename, or give one emit another `prefix` (`prefix`, two packages meeting) (`canon guide c`) |
| `E8009` | an invalid emit option; `outTemplate`: a root name in `out` with no `out_templates` entry for this target, add one to `project.canon` or write the path as a string; `outQuoted`: a quoted `out` equal to the name of a root that has a template, write the name unquoted, or `"./<name>"` for the directory beside the file; `definesOption`: `namespace` or `values` in a cpp `defines` emit, which takes `out` and `mode` only; `definesEmpty`: a `defines` emit of a package with no public `const`, enum with a member or coded table with an entry that has `@cpp(defines:)`; `optionTwice`: an option given twice; `cName`: a cpp `namespace` whose first segment is a global name of the C library; `binFile`: the `out` of an `emit bin` names a file, but it is the directory each value is written to as `<value>.cbin`: remove the file name; `open`: a name in `open` that is not a public enum or a coded stable table of the package, `openEmpty`: an empty `open` list (omit it to keep every enum and coded id closed), `openTable`: a table whose ids carry no code, which `types` mode already holds as strings that accept any key: remove it from `open` (`canon guide stable`); `outChars`: a segment of the project-relative path an `out` resolves to (the root's own path, or the emitting file's directory for an unrooted `out`, included) uses a character outside `A-Z a-z 0-9 . _ -`: rename the directory (an `out` that does not resolve is `E7001` alone); for `emit bash` and `emit env` (`canon guide emit`): `shOut`, the file name does not end in `.sh`, has nothing before it or starts with `.`; `envOut`, it is not `.env`, `.env.<word>` (`<word>` of `A-Z a-z 0-9 _ -`, never `canon-tmp`, the build's own staging name) or a name ending in `.env` with a character before it that does not start with `.`; `prefix`, not `""` or `^[A-Z][A-Z0-9_]*$`; `shellValues`, a `values` name that is no public `let` or `const`; `shellEmpty`, the emit would write no name (no public `let` or `const`, or only `input` fields): remove it; for `emit c`: `cPrefix`, a `prefix` (or the default from the package path) that is not letters and digits in `_`-joined words, or is `canon`, `canon_…` or a C library shape (`canon guide c`), and `cHeader`, a `header` other than `inline` or `stable` |
| `E8002` | two emits that a package may not have: `once` (two emits of the same one of `json`, `bin` or `text`: list every place in the `out` of one), `view` (two of `view`), `root` (two copies share a root: each needs a root of its own), `options` (two emits with the same options: one emit, an `out` listing both places), `namespace` (two cpp emits in one namespace: give one another), `prefix` (two `c` emits with one prefix: give one another) (`canon guide emit`) |
| `E8003` | an unknown emit target (`target`: the targets are `go`, `cpp`, `c`, `ts`, `json`, `bin`, `bash`, `env`, `view` and `text`) or option (`option`; `emit c` takes `out`, `mode`, `values`, `prefix` and `header`, so `package`, `namespace` and `open` are refused; `emit bash` and `emit env` take only `out`, `values` and `prefix`: `mode` is refused) |
| `E8011` | a derived or given name that is no usable identifier in the target. `bash`, `env`: `shellName`, a name starting with a digit or empty (`_1x` gives `1X`): give the emit a `prefix`, or rename the declaration; `derived`, a wire name's character (`@json("max-hp")` gives `MAX-HP`): leave the declaration out of `values`, or select a `let` that projects it, since another wire name changes the JSON; `shellReserved`, a name the target must not assign (`bash`: SHELL.md SH-17's list, among them `IFS`, `PATH`, `HOME`, `PS1`, `USER`, `TERM`, `LANG`, `TZ`, and every `BASH_`, `COMP_`, `DYLD_`, `LC_`, `LD_` and `READLINE_` name; `env`: `PATH`, `LD_*`, `DYLD_*`): give the emit a `prefix`, or leave the declaration out of `values` (`canon guide emit`). `c`: `cReserved`, a derived C name that is a C or C++ keyword or reserved; `cLibrary`, a C library name: `@c(name:)` or a rename (`canon guide c`) |
| `E8012` | a type or value that no generated code can hold; `definesTable`: `@cpp(defines:)` on a table whose record has no `@stable` integer field, so there are no codes to define: give the record one, or declare the numbers as an enum with `@codes`; `definesLoaded`: `@cpp(defines:)` on a table whose entries are loaded, not written in Canon |
| `E8151` | a value with no wire form; `zeroSize`: a list of a record that encodes to no byte has no binary form: give the record a field that is optional, a `Bool` or holds a value, or keep a count instead; `shell`: a `Range`, a function, a `Pair`, a variant kind or a define record or table in a `bash` or `env` file: leave it out of `values` |
| `E8153` | `notWritten`: a `data`-mode value is not written by the package's `emit bin`; `reload`: a `@reload` value is not: add it to the `values` of `emit bin` (`canon guide binary`) |
| `E8154` | a binary data file a reader or `canon decode` refuses: not a Canon binary data file, another schema or format version, bytes that break a rule of the format, a C reader given less scratch than the file needs (`scratch`, not a fault of the file: give `Open` the bytes `ScratchSize` gives, `canon guide c`), a TypeScript reader given or fetched the wrong bytes (`notAttached`, `attachLength`, `headShort`, `wholeFile`, `fetchLength`), or an integer outside the TypeScript safe range (`tsUnsafe`: narrow its range to ±(2^53 - 1) or mark it `@ts(bigint)`, then rebuild the data and the reader), or, for `canon decode`, a file whose schema no selected value has (`noValue`: select the package that emits it). The text names its own way out; rebuild the file and the reader with one compiler (`canon guide binary`) |
| `E8155` | a value past a limit of the binary encoding (file size, element count, nesting, schema identifier length; `fileSize`, `count`, `depth`, `schema`): split the value or flatten its type; for `schema`, shorten its package path, type or value name (`canon guide binary`) |
| `E8156` | a value a `bash` or `env` file cannot hold, at the declaration, once per field (`canon guide emit`): `nul`, a string, key or asset path with U+0000 (both targets); `emptyKey`, an empty map or keyed-list key (`bash`: bash refuses an empty subscript); `envChar`, a control character or one of `"` `'` a backtick `$` `\` `#` in an `env` string; `envEnd`, an `env` string starting or ending with white space or U+FEFF; `envLine`, an `env` line past 65,535 bytes. For `envChar`, `envEnd` and `envLine`: write the declaration with `emit bash`, or leave it out of the `env` emit's `values`; for `nul` and `emptyKey`: change the value or key, or leave the declaration out of the emit's `values` |
| `E8004` | `definesOnly`: a cpp emit uses a type of a package whose cpp copy is in `defines` mode, which writes no type: give that package a `baked`, `data` or `types` cpp emit under this root; `copyMix`: a `c` copy reaches two `c` copies of one package: make one reachable from this root, or give that package one `c` emit; `copyOptions`: two copies of one emit use copies of an imported package that differ in mode or options: declare one emit of the importing package per root (`canon guide emit`) |
| `E8013` `E8014` | a package-level `export fn` or a key read of a table, keyed list or map in a `data` (`E8013`) or `types` (`E8014`) emit: key reads and package-level functions need `baked`; or pass what the fn reads as a parameter |
| `E8101` | a value or an integer literal of a translated fn does not fit a TypeScript number: add `@ts(bigint)` to the fn or field the message names |
| `E8001` | the build would overwrite a file it does not own: `canon build --adopt <path>` (text files, legacy C++ headers), or move it |
| `E8026` | a `load.dir` pattern (or a `load`) reads a file an emit of the build writes, before the output exists: narrow the pattern, or move the emit's `out` outside the load's base |
| `E8021` | a misplaced `@text` or a bad file name (`canon guide emit`); `source`: a name ending in `.canon` would be read as a source of the project, give it another extension |
| `E8019` | the emit asks for what no generator builds: the message names the way out. A `const` of an optional or a `ref` type in a go or cpp emit (`OptionalConstant`, `RefConstant`): make it a field of a record `let`; a `const` whose type holds a dependent type, in every code emit (`DependentConstant`): hold the value in a record field beside its discriminant, in a `let` of that record; `bin`: what `emit bin` cannot write: a dependent value decided through a ref into an enclosing record's table field (`DependentEnclosingTable`): decide it by an enum field of the same record, or by a ref into a top-level `let`; a by-value cycle of records through a stored method result (`RecordCycleThroughMethod`, also `json`): return a ref to the record instead; `bash`, `env`: a part with no shell form (`canon guide emit`): a variant or a `Case` type (a record with an enum field and optional fields), a collection inside an element of a collection (a `let` projecting one level), any collection under `env` (`emit bash`, or a `String` built with `join`), a record that contains itself, optional included (hold the link as a `ref` into a table); or leave the declaration out of `values`; `c`: `unbuilt` for `mode: data` and `embedded` (use `baked`); a translated function, an `input` field, a `String` constant over 4,095 bytes, a list or map constant of records, a ref with no C id type (`canon guide c` gives each way out) |
| `E3501` | ref to a missing key: fix the key or add the entry |
| `E3024` | `past` on a type that is not an enum, a variant or a `ref`: `[past E]`, not `past [E]` |
| `E3502` `E3506` | a stored value refers to a retired entry, or uses a retired member: repoint it, or type the slot `past` |
| `E4001` `E4002` | `!` on `none`; missing key or index: `get(k)` gives `T?` |
| `E4101` `E4102` | overflow, division by zero: guard the operands |
| `E4104` | a float operation gave NaN or an infinity at its width: a `Float32` overflow, a zero divisor, `Float32(x)` of a `Float` beyond binary32, `pow` or `sqrt` out of domain |
| `E4109` | `shiftLeft` or `shiftRight` with a count outside 0..63 (static for a literal): test or clamp the count |
| `E4004` | `slot`: an element assignment gives a keyed-list element or table entry another key than its slot's; `literal`: a list literal or conversion puts in a keyed list an entry whose key is not its key field: write `{ ...e }` for a copy, or the key field (`canon guide changes`) |
| `E4401` | budget spent (per package): the heaviest value is named; fix the loop or raise `budget` |
| `E5001` `E5002` | your check: fix the data, or the check |
| `E5004` | `expect … fails name` names no check that runs for its subject; a package check is tested with `expect package`, which the message says (`canon guide logic`) |
| `E5006` | `expect package` substitutes only a top-level `let` of the test's own package, once: a `const`, fn, type, test local or another package's let (`not a let`, `a let of another package`) or a let listed twice (`substituted twice`) is refused; an unknown name is `E2102` |
| `E6001` `E6002` | a stable id removed or reused: put it back as `retired`, pick a new key |
| `E6004` | a layer adds an entry to a stable table (`entry`) or changes a stable field (`field`): change the base source. `canon test` reports it when a test forces the amended table, and a repeated `@codes` code (`E3102`) always: a green `expect package passes` does not hide them (`canon guide logic`) |
| `E6003` | `codes`: a record has two `@stable` integer fields: the entries of a stable table carry one code; keep `@stable` on one, and give the other number a stable table of its own that a `ref` names (`canon guide stable`) |
| `E7002` | `load` needs an expected type: annotate the `let` |
| `E7007` | `unknown`: the format of a loaded file cannot be told from its extension: add `format: json`, `csv` or `text`; `binaryData`: the file is a Canon binary data file (`.cbin`), an output of `canon build` that `load` does not read: load the sources it is built from, or import the package that emits it (`canon guide binary`) |
| `E7008` | `load` path is not a string literal: one literal `load` per file chosen with `if`/`match`, or `load.dir` |
| `E7103` `E7110` `E7111` `E7112` | JSON value of the wrong kind, member or case: fix the file or `@json` |
| `E1702` | translation key matches nothing: renamed field or misspelled key |
| `E9001` | translated `export fn`: portable subset only (`canon guide emit`). `while` and `recursion` name `for` as the way out; `list`: a list is read only through `len()`, an index and `for`, and a list argument's element type is the parameter's up to refinements, so a converted list is `E9001` `list` at the argument, an `if`/`match`/`??` branch, a typed `let`/`var` and an assignment; `record`: a record value is read through its fields; `realExponent`: `pow` with a `Float` exponent, give it an `Int`; `value`: a read of a value no generated code holds; `name`: a local or parameter takes the name a read reaches in generated code: rename it; `readName`: two reads reach generated code as one name: rename one of the fields they read; `keyMethod`: a method of an element read by key: take the entry's record as a parameter and call the method on it, or pass the method's result in |
| `E9002` | `cells`: a `ref` fn over more than 8,192 cells; `translated`: a finite fn over more than 8,192 combinations whose translation is refused: fewer or smaller parameters, or a portable body |
| `E9004` `E9006` `E9007` | translated signature: the result is a scalar, a `ref`, a record built of scalars or an optional of these (`E9004` names the field, a stored method, a check or an input); a parameter is a scalar, optional, list, record or variant, never a map (`map`), a list of records (`list`), a `ref` (`ref`: take the entry's record, or the table's key) or a `@ts(bigint)` field used outside a `@ts(bigint)` fn, in any form: a read, a copied leaf, a written field, a key-read path (`bigintRead`); refinements are ranges and sized types (`E9007`) |
| `E9008` `E9009` `E9010` | call the translated method, or the fn with a structured parameter (a record, an optional record or a variant), from a `test`; `E9008` `stopped`: a test stopped before the call could run, so `canon test <pkg>` shows why: fix it, or call the fn in a test that runs to its end; `E9009` a vector exceeds the step budget or the call depth (narrow the loops' ranges or lists); `E9010` a `for` can run more than 1,000,000 iterations |
| `E8304` | run time, never in a vector: a translated `match` without `_` met a value only a cast outside Canon makes |

A broken record or variant silences the values it types: one `W4001` at its declaration says "N
values were not evaluated or checked because T is broken: fix the errors in it or in the types it
names". Fix those first; "0 findings" on those values means "not checked".

Warnings never block a build (`--max-warnings N` exits 4 past `N`): `W1001` stray doc comment, `W1002` missing doc comment, `W1003`
naming, `W3401` useless `?.`/`??`/`!`, `W1701` missing translations, `W5001`/`W5002` your warns.

## Edit and rename refusals

Printed on stderr as `canon: [op <n>: <path>: ]<reason>[: <detail>]`, with no JSON object.

| Reason | Exit | Fix |
|---|---|---|
| `sources changed since the base revision` | 1 | re-read the `revision` (`{"ops":[]}`), or omit `base` |
| `file is not in canonical layout` | 1 | `canon fmt`, `canon fmt --json-sources`, or `"normalize": true` |
| `value is not editable: computed` | 1 | edit what it is computed from (`canon explain` shows the origin) |
| `value is not editable: layered` | 1 | `--edit-layer <layer>`, or edit without that layer |
| `value is not editable: key` | 1 | keys change with the op `rename` |
| `value is not editable: pseudo` | 1 | `.id`, `.retired`, `.kind`: ops `rename`, `retire`, `setCase` |
| `value is not editable: format` | 1 | CSV, defines and text sources are edited by hand |
| `value is not editable: order` | 1 | order comes from file paths |
| `value is not editable: broken` | 1 | fix the package's errors before `canon rename` |
| `stable id cannot be removed, renamed or un-retired` | 1 | op `retire`; a new key for a new entry |
| `key already exists` | 1 | another key, or `set` |
| `rename would change what another name refers to` | 1 | another name |
| `value does not fit the type` | 2 | `value` is the wire form; `source` is a Canon literal |
| `no value at path` | 2 | check with `canon explain`; `addEntry` for a new key |
| `invalid path` | 2 | see the path syntax in `canon guide cli` |
| `ambiguous path` | 2 | qualify it: `pkg:path` |
| `operation not valid here` | 2 | op/container mismatch or unknown op member; members and cases cannot be renamed |
| `value could not be computed` | 1 | fix the findings printed with it |
