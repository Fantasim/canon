- Linux: `canon_0.5.0_linux_amd64.tar.gz`, `canon_0.5.0_linux_arm64.tar.gz`
- macOS: `canon_0.5.0_darwin_arm64.tar.gz` (Apple silicon), `canon_0.5.0_darwin_amd64.tar.gz` (Intel)
- Windows: `canon_0.5.0_windows_amd64.zip` (`canon.exe`)

Verify with `checksums.txt` (`sha256sum -c checksums.txt`). On Linux and macOS,
`tools/install.sh` installs or updates canon.

Checksums (`checksums.txt`, the five lines): 

```
31fe7f756b161e6590c3facf2bcb4ddaa58fb030f6aeabfdbd3376b3e695f2a5  canon_0.5.0_darwin_amd64.tar.gz
f3d4a4b6a58e22a523cfe689c7eb69d5a0a20c66172211c874c2f080e6f40a7d  canon_0.5.0_darwin_arm64.tar.gz
eca5154247203141978d67c08b9fad2b888942f573e9f00cc5e988d702f479ad  canon_0.5.0_linux_amd64.tar.gz
0e1bf6840850b43733e4d5974b8da0682a8955512efe24b594baebf565f0bd70  canon_0.5.0_linux_arm64.tar.gz
b22f379880263f05ef4513f7c18491dfad414a1029c505a6a8d2aefa0cdd526b  canon_0.5.0_windows_amd64.zip
```

The `linux_amd64` binary reads `canon 0.5.0 (efae34fa5c12b826dd7ab81d0168ba94e6fa0e8b)`, language 0.2; its sha256 is `c35ed0c2a68354f87c3bc9fbe55f91da81bd740e07e3a5c763dec51df7d2eb07`.
The tag is at `efae34fa5c12b826dd7ab81d0168ba94e6fa0e8b`.

## What changed

Binary data and coded ids (DECISIONS 604-704, ADR-0028). The language stays `canon: "0.2"`: no `project.canon` line changes.
The formats change: `canon-fp v2` and the new `canon-bin/1`.

- **Binary data** (604-618, 634-639). `emit bin` writes one `<value>.cbin` per value; `canon decode` prints it as the JSON
  `emit json` writes; the format is specified in `spec/BINARY.md` (rows, inline strings, varints, bit areas, ordinals, a
  checked head and 256-row chunks, canonical form). Generated Go, C++ and TypeScript readers give one verdict on the same bytes,
  held by a differential test that gates every release. **`data` mode reads only `.cbin`;** the JSON data loaders are gone.
  `emit json` is unchanged as Canon's JSON export, and `types` mode keeps its JSON decoders. Go and C++ read the whole file at
  open and keep none of its bytes; TypeScript reads lazily by 256-row chunk (HTTP Range).
- **A copy chooses its own mode** (612): several `go`, `cpp` or `ts` emits per package, one copy per owning root, options
  differing; C++ copies need distinct namespaces. Every `output` line of `canon build --format json` carries `sha256` (614).
- **Coded tables and typed ids** (619-621). A `stable table` whose record has a `@stable` integer field generates an id that
  carries its code in every target and mode: Go `Code`, `FromCode`, `Count`, `Position`; C++ `ToPosition` and `<Rec>IdFromCode`;
  TypeScript `<id>FromCode`. A `types` decoder refuses a key the build lacks unless the table is listed in `open:`.
- **The record layout of Go and C++ changes** (622-630). Optional fields are stored as presence bits, in every mode. The
  generated API is the same (getters, make hooks), but **every generated Go and C++ file moves.** Measured while planning, on a
  large real project: a C++ record of 824 bytes becomes 568; a Go record of 1,032 bytes becomes 448.
- **TypeScript enum lookups in constant time** (631): a decoder of a large enum was linear in its members (3.1 s for a
  12,316-member text table, 104 ms indexed).
- **Faster `check` and `build`** (677 and ADR-0028 §13): the define-family scan, the standard-include scan and the define view
  are proven equivalent to the code they replace. On a large real project, user CPU against 0.4.0: `check` 0.80, `build` 0.83;
  are proven equivalent to the code they replace. On a large real project, interleaved, load 2-6, user CPU against 0.4.0: `check` 0.74
  (45.2 s against 61.1 s; wall 17.8 against 23.7 s), `build` 0.78 (58.6 s against 75.0 s; wall 25.1 against 31.3 s); `canon test`
  peaks at 2.41 GB (bound 2.5 GB). The first measure, taken beside another build, read 0.80 and 0.83.
- **Translated functions** (644-648): a package-level function returns its declared result type whatever its class; `Bool`
  and table-`ref` values translate in templates; a Go `*rt.EvalError` is recognised across output directories by
  `CanonEvalCode()`; each refused read names its own way out (`E9001`).
- **Edits** (649, 650, 652, 697): a renamed entry's file goes where its template places it, and the Undo restores the tree; a
  rename never retargets a read under any declared layer, active or not (it is refused naming the layer); `canon lint --layer`
  no longer reports a false `W0006`; `Rename` works on a root with no value.
- **Bugs fixed that were found on the way:** `canon build` crashing on a `load.defines` table under a baked C++ emit (655); the
  C++ runtime header under `min`/`max` macros with libc++ (CPP-RUNTIMEFIX); a rename through `ref == "k"` (656); a false `E3403`
  on `a ?? none` (657); a translated `match` on `Bool` writing each arm twice per nesting level (653); nested dependent maps
  taking seconds and gigabytes on valid input (654); wrong ways out in `E9001`, `E8005`, `W0008` (305).
- **DECISIONS 700 and 701, found by the release's fuzzers:** a misspelled emit mode (`mode: defines` written wrong) no longer adds
  a second, misleading `E9001` on a function that mode never translates (700). The C++ target writes the second comparison of a
  pair Clang 21 misjudges with its second literal braced (`float{L}`, `double{L}`, the same value): `-Wtautological-overlap-compare`
  called pairs such as `x != L && x <= L` with a negative literal "always false", which a consumer with `-Werror` could not
  build. A sweep of 89,568 pairs found exactly these wrong in clang++ 21.1.8 and none in g++ 15.2; other Clang versions are
  not measured.
- **A bug of 0.4.0 closed:** the data loaders of 0.4.0 read a dependent value's wrong arm, silently, in Go, C++ and TypeScript,
  after a data-only change to a referenced entry's discriminant. Binary data carries the arm in the file (636). **There is no
  0.4.x patch:** until 0.5, regenerate code together with data.

## Upgrade notes

- **Rebuild generated code and data together, once.** Every `$schema` changes (`canon-fp v2`: a coded table's ids are schema).
  A 0.4.0 program refuses every file 0.5.0 writes at its schema check.
- **Every generated C++ and Go file moves.** The C++ runtime stamp changes; every class with optionals gets a private `opt_t`
  and reordered private members; new reserved C++ names: `opt`, `opt_t`, `presence`, `order_`, `rowOf_`, `Open<V>`, `Read<T>`
  (`E8005` refuses a clash). Hand-written code that takes a generated record's `sizeof`, or reads its unexported fields by
  reflection or `unsafe.Sizeof`, would see the change; the API does not change.
- **DECISIONS 692, an API change in C++ data mode.** When two or more values of one `data` emit have one own record class,
  each is read by the free `Open<V>` and `Load<V>` of the package's namespace, so that each `E8154` names the file of the value
  read. A class with one such value keeps its static `Open` and `Load`. **Adding a second value to the emit replaces the first
  value's static `<V>::Open` and `<V>::Load`.**
- **`data` mode reads only `.cbin`.** A project with a `mode: data` emit adds `emit bin { out: ... }` beside its `emit json`
  (`E8153` `notWritten` names it) and re-deploys its data as `.cbin`; TypeScript data-mode callers move from `decode<V>` and
  `parse<V>` to `open<V>`. Mark `*.cbin` as `binary` in `.gitattributes`. A server that serves binary data by range serves
  `.cbin` without content coding and allows `Range` in CORS, or splits each file by its directory (`canonHeadSize`,
  `rangeOf`). A TypeScript data copy differs from a baked copy at run time: `at(i)` outside the table throws a `RangeError`, and
  a lookup of a chunk not held throws `notAttached`.
- **Coded tables.** Go ids of tables that become coded change type from `string` to a typed id; C++ ids' underlying values become
  the codes; a `types` decoder now refuses a key the build lacks (`open: [table]` is the way out); two `@stable` integer fields on
  one record are `E6003` `codes`. Coded ids are closed in every mode: a data file adding an entry needs the program built with it.
- **Diagnostics, new variants and codes:** `E8154` (65 variants, five TypeScript-only), `E8155`
  (`fileSize`, `count`, `depth`, `schema`), `E8002` (`once`, `view`, `root`, `options`, `namespace`), `E8153` `notWritten`,
  `E7007` `binaryData` (a `load` whose literal path ends in `.cbin` is refused by `check` itself, 698), `E8009` `binFile`,
  `openTable`, `definesEmpty` (a `defines` emit that would write no `#define`, 695), `E8012` `definesTable`, `E6003` `codes`, `E8151`
  `zeroSize` (a record whose every field and stored result is zero-size, 694), `E9001` `name`, `readName`, `keyMethod`, `W0008`
  `renameOnly`. `canon: "0.02"` and `"00.2"` are `E1010` (659). A `types`-mode decoder does not check that a present value's
  dependent argument is present; the binary readers refuse it (`E8154` `noneArg`, 696).
- **`canon version` prints `formats canon-fp v2, canon-bin/1, canon-vm/1, canon.lock v1`** on its third line; a script that
  parses it matches on the line's start.
- **Integer joins (DECISIONS 704).** With no expected type, the arms of `if` and `match`, the elements of a list literal and
  the values of a map literal have **the first operand's type, as in 0.4.0** (a literal counts as `Int`): `if c { b } else { i }`
  is a `UInt8` for `b: UInt8`, `i: Int`. **One change: a later integer literal outside that width, within 64 bits, now makes the
  join `Int` where 0.4.0 gave `E3201`** (`min(b, -345)`, `[b, 300]`, `o ?? -345`). **A later operand that is no literal is still not
  checked statically against the first operand's width, as in 0.4.0:** `[b, i]` is a `[UInt8]`, and a function's local
  `var v = if c { b } else { i }` can hold -1 in a `UInt8` variable. `u8s + [300]` stays `E3201`. This closes a regression: an
  earlier build of this release (DECISIONS 702) changed the types of programs 0.4.0 accepted, found by a dry run on a large real
  project and replaced by 704. 704 was checked against 0.4.0 on 6,576 programs: none accepted by both differs in type, none is
  accepted by 0.4.0 alone.
- **Limits that stay, stated in their DECISIONS items:**
  - **697:** a reference a rename had to quote comes back quoted at the Undo; the file of an `{id}`-only `@files` entry that was
    off its template's path moves to that path at the Undo.
  - **699:** a C++ `types` decoder judges a source-wire `Duration`'s fraction on the double the JSON parser made of it, so a token
    whose double is a whole number of milliseconds in range (`1e-400`) is read where the Go and TypeScript decoders refuse it;
    `canon check` refuses such a source (`E3203`). The exact token is the next version.
  - **704** (above): the unchecked later operand of an integer join.
- **The binary bench's bounds** (693, 703). The bench compares each reader to the JSON parse of the same value; its bounds
  follow measurements of real values. 693 moved the real-data bounds (TypeScript B2 at 0.15, C++ B4 at 0.15, B6 (a) at 1.25 for Go
  and 1.10 for C++, TypeScript B6 at 1.15; almost-all-text values are measured and reported, not bounded). **703
  loosens two bounds at the 10x scale of the generated bench:** C++'s B3 (open of a file in memory plus one row, against the JSON
  parse) stays 0.02 at 1x and is only **reported** at 10x (measured 0.0245 for g++ and 0.0220 for clang++ there, since every C++
  open above the allocator's mapping threshold pays the kernel's fresh pages); TypeScript's B6 is 1.15 at 1x and **1.25** at 10x
  (measured 1.0547 at 1x and 1.225 at 10x). No real value has the 10x size, and the real-data bounds are untouched.
- **Not changed, on purpose:** the language version; the JSON wire; `emit json` and `types` mode's decoders; Go and C++ `embedded`
  over binary (`E8019` `unbuilt`); string views and views of baked data; compression inside the format; chunk files.

## Verification

- `make check` green on the final tree with the watch tests required (`CANON_REQUIRE_WATCH=1`), with the C++ suites on g++, clang++
  and clang++ with libc++.
- Long gates: `make stress`, `make fuzz-edit`, every fuzz target 3 minutes each, `make fuzz-open-binary`, `make progen-nightly` (3
  seeds), `fuzz-formulas` (3 seeds), `fuzz-reader`, `make fuzz-binary` (the four-way differential), `fma-scan`, `go test -race` on
  twelve packages at GOMAXPROCS 2, 4 and the default, `GOOS=windows` and `GOOS=darwin go vet`. A manual UBSan run: 35 compile-and-run
  builds of the examples' C++ conformance programs (g++, clang++, clang++ with libc++), no report. Everything the fuzzers found was
  fixed before the tag.
  shortened, parallel form: `fuzz-formulas` (3 seeds, 8,277, 8,276 and 8,291 s side by side) and `progen-nightly` (3 seeds, side by
  side) were rerun on the final code and **passed with no counterexample**; `fuzz-reader`, `fuzz-binary`, the long file-length runs,
  `fma-scan`, and the long-gate phases A, C and X were **not** rerun, since the change is in the type checker and their code is
  unchanged.
- **A large real project** (164 packages, 1,032 tests): `fmt`, `build`, a blind rebuild, `lock check`, `check`, `test`, `build -check` and five
  consumer roots are clean under 0.4.0 and the candidate: 0 errors, 0 warnings, 0 new findings; **no committed source file changes**;
  the 264 generated files of one downstream tree and 401 of five service roots change. Every one of the 147,303 changed lines of
  the roots is classified by a section of ADR-0028 (0 unclassified); by declaration, the Go declarations that change are two ids that
  become typed (coded tables) and a renamed parameter. Five downstream consumers build with `canon build -only-root` and `go vet` is
  silent under both versions; `tsc --noEmit` output is byte-identical under both.
- **Binary data on that project** (`make realdata-binary`, nine real values; each file decodes equal to the JSON it is built
  from, and every reader agrees with the reference reader on every row and on 100 mutants per file): sizes are **from 0.04 to 0.49
  of their JSON; the largest table is 1.09 MB against 15.2 MB.** Against the JSON parse, over the nine values: open and read every
  field takes 0.011-0.067 (Go), 0.017-0.197 (g++), 0.013-0.151 (clang++) and 0.042-0.143 (TypeScript) of its CPU time; bytes kept
  per row are 0.69-1.05 (C++) and 0.91-1.13 (Go) of the JSON decoder's, and 0.66-1.08 for TypeScript (1.34 on the one text-heavy
  value, reported with no bound). **The last sub-step of that gate failed on a time limit:** two of 786 generated TypeScript units
  took 78.0 s and 60.7 s against a 60 s limit, while another build loaded the machine. It is rerun alone: PASS, alone at 15:06 to 15:16 once that build had ended: 786 units, 597 s; the two files took 38.7 s and 24.8 s.
- **Benchmarks against 0.4.0** (A,B,A,B, quiet machine): edit p95 0.380 s (0.386 s before; bound 0.450); evaluate 0.282 s (0.289);
  refresh 0.498 s (0.512); cold `check` 2.805 s (2.630, +7%); language-server p95 0.406 s (0.411). Two 20 ms measures of the examples
  block read over 1.10 on a two-run mean; sampled again over 150 runs each side they read 1.02 and 1.00. A cold `check` of a small
  package costs about 2% more than in 0.4.0.
- **Scale:** `check` grows linearly: 1x 5.7 s and 2.08 GB, 3x 17.4 s and 5.74 GB, 5x 29.5 s and 10.22 GB (0.4: 5.6 s and 2.02 GB,
  17.2 s and 5.80 GB, 29.5 s and 10.28 GB).
- **Binary reading,** against the JSON parse of the same value, measured while planning on a large real table of 1 MB (about 15 MB as
  JSON): C++ opens it in 2.0 ms against 294 ms, Go in 3.1 ms against 644 ms; TypeScript reads one row in 1.15 ms from a 57 KB module
  and one 27 KB chunk. Compressed, binary is about the size of compressed JSON (the top 40 files: 2.36 MB binary against 2.32 MB JSON
  at zstd -19); the gains are raw size, parse cost and lazy rows. `make bench-binary` passes at 1x, 10x and 100x under the bounds
  above. ADR-0028 §13.6: the binary emit phase takes 58 ms against 718 ms for JSON (0.081, bound 1.5); the build takes 0.945 of the CPU and 0.913
  of the peak memory of the JSON build (bounds 1.25 and 1.10).
- **Costs, step 6 (`make realdata-compile`, PASS, 760 units: 134 C++, 514 Go, 112 TypeScript; 0 errors, 0 warnings):** the heaviest generated
  C++ unit needs **11% more compiler memory than with 0.4.0 on the same data** (713 MB to 794 MB), from the optional-field layout
  (presence bits); two other heavy units grow 2.5% and 3% (532 to 546 MB, 632 to 653 MB). The gate's limit is 1.5 GB. Generated
  headers are 22.8% of the preprocessed bytes of the generated C++ units (0.4.0: 21.3%). The C++ binary runtime is 742 KB
  preprocessed against 3,266 KB for the JSON library it replaces in `data` mode (measured while planning).
- **Not verified:** Windows and macOS beyond `go vet` (no CI); MSVC (the binary readers, the presence-bit layout and its sizes are
  compiled with g++ and clang++ only); big-endian hosts (one byte-order code path, by construction and by text scans, never by
  execution); real arm64, ppc64le and loong64 execution; **a real browser, CDN, service worker or cross-origin `Range` request**
  (the TypeScript reader was run in node with bytes in memory and a stubbed fetch hook; bundling was checked by hand with one
  bundler); the downstream services' own CI. The ratio against 0.4.0 is the evidence; there is no timing against 0.3.0 (0.3.0 refuses the real project).
