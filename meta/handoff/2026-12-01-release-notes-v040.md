- Linux: `canon_0.4.0_linux_amd64.tar.gz`, `canon_0.4.0_linux_arm64.tar.gz`
- macOS: `canon_0.4.0_darwin_arm64.tar.gz` (Apple silicon), `canon_0.4.0_darwin_amd64.tar.gz` (Intel)
- Windows: `canon_0.4.0_windows_amd64.zip` (`canon.exe`)

Verify with `checksums.txt` (`sha256sum -c checksums.txt`). On Linux and macOS,
`tools/install.sh` installs or updates canon.

## What changed

Formulas: a much wider translated subset, a floating-point contract that holds by construction, and language 0.2 (DECISIONS 517-603, ADR-0027). Compiler 0.4 reads **language 0.2 only**: edit one line of `project.canon`, `canon: "0.2"`; `canon: "0.1"` is `E1001` and names `canon guide changes` (568).

- **Floating point by construction** (517-519). Generated Go no longer fuses products into sums on arm64 or amd64 v3; generated C++ guards GCC's fusion; build-time evaluation gives the same bits on every CPU.
- **Control in translated functions** (520-523): `match`, `var`, bounded `for`, `break` and `continue`. `while` and recursion are refused.
- **Structured inputs and results** (524-528): records, optionals, lists of scalars and variants as parameters; record results.
- **One lookup-versus-translation rule** (529-531), read from the signature at 8,192 cells; integer-parameter lookups; tables read by key.
- **`sqrt`, `pow` with an `Int` exponent, bit builtins** (532, 537, 538); build-time `pow` is deterministic (533).
- **`Float32` arithmetic is binary32 per operation** (534-536); floats, `Float32` and Durations in translated templates (539).
- **`@ts(bigint)` functions** and refusal of TypeScript-unsafe literals (540, 541).
- **Conformance:** caps, a C++ table past 56,600 vectors, operation-edge and fusion vectors, three-target runs and a formula fuzzer (542-546).
- **TypeScript:** one `CanonEvalError` across files (547). **Readers:** key orders by node (548).
- **`emit cpp { mode: defines }`** writes only the defines header (569). **A `@files` segment may name a method of the entry** (570).
- **Faster:** `canon check` uses 38-45% of 0.3.0's CPU on a large real project; `canon test` releases what it no longer needs (552, 553).
- **Diagnostics and edit:** entry spans, layer causes, owed edit and layer rulings (554-567). A `match` arm naming no case no longer cascades (603); `E9008` `stopped` names the first stopped test (598); generated code no longer trips `go vet` or C++ tautology warnings on self-evident conditions (602).

## Upgrade notes (breaking)

- **Set `canon: "0.2"`** in `project.canon`.
- **Regenerate every C++ output with one canon:** the runtime stamp moves. Generated C++ refuses `-ffast-math`, `-Ofast`, unsafe-math options, `/fp:fast` and x87 builds with `#error`; a C++ `Float` template needs floating `std::to_chars`.
- **`Float32` arithmetic is binary32 per operation;** `Float32` refinement bounds are `Float32` constants. A package-level translated function with a `Float32` changes its Go and C++ signature.
- **Refused:** recursion between translated functions (`E9001`); a `for` past 1,000,000 iterations (`E9010`); a `@files` segment whose type no path can hold (`E1119`); a `canon_runtime*.h` that no emit writes, in a directory an emit writes into (`W8030`/`E8029`); a `Remove` whose Undo the `@files` template cannot place (`ErrNotEditable` `order`).
- **Retired codes:** `E9003`, `E9005`. **New:** `E4109`, `E9010`, `E8304`, `E9008` `stopped`.
- **New reserved names:** the TypeScript helper names, the C++ runtime identifiers and the C library's global names as namespace segments (`E8011`, `E8005`); standard names generated code writes (`copy`, `count`, `get_if`, `hash`, `locale`, `variant` and others) are no define names.
- A function over 8,192 cells in a lookup changes its Go and C++ result types.
- No Go or TypeScript API change: downstream `go vet` and `tsc --noEmit` output is identical under 0.3.0 and 0.4.0.

## Verification

- `make check` green, with the C++ suites on g++, clang++ and clang++ with libc++, and Go conformance at `GOAMD64=v3`.
- Long gates: `make stress`, `make fuzz-edit`, 30 fuzz targets, `make progen-nightly` (3 seeds), `fuzz-formulas` (3 seeds), `fuzz-reader` (about 2.9M inputs per worker), `fma-scan`, `go test -race` at three GOMAXPROCS settings. Everything they found was fixed before the tag.
- Real project (159 packages, 951 tests): every command clean, 0 new findings. Every one of the 110,777 changed output lines is accounted for by a section of ADR-0027. The release gate compiles 513 generated units (131 C++, 276 Go, 106 TS): PASS. Five downstream consumers build and type-check unchanged.
- Benchmarks against 0.3.0: no regression. Edit p95 is 0.351 s (0.372 s before; target 0.450 s); language-server p95 about 404 ms.
- Speed: `canon check` user CPU is 45% of 0.3.0's on a large real project (38-41% on the plan's measurement tree); `canon test` peaks at 2.47 GB (3.39 GiB before).
- Scale: `canon check` grows linearly. 15,000 entries take 5.6 s and 2.02 GB; 75,000 take 29.5 s and 10.28 GB.
- Costs: heavy generated C++ units use 45-85 MB more compiler memory, from the runtime header's formula helpers.
- Not verified: Windows and macOS beyond `go vet` (no CI), and MSVC.
