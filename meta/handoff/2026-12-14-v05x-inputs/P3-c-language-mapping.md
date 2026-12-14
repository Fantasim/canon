P3: C target language mapping and public C surface. Summary first, then the full report.

**Where the files are.** The project hook `guard-outside.py` blocked my Write tool outside the project, the system temp directory and `~/.claude`. The harness also refused a REPORT.md ("subagents return findings as text"). So:
- The full report is below, not in a file.
- All prototypes, scripts and logs are in `/tmp/claude-1000/s/058317690738/scratchpad/P3/proto/`.
- One early experiment, `/var/tmp/canon-05x-plan/P3/proto/ids/`, was written with Bash before the block. A copy is also in the scratchpad.

To get the files under `/var/tmp/canon-05x-plan/P3/`, copy them yourself with `cp -r`; I did not get around the block. Nothing in the repository was touched. Tools used: gcc/g++ 15.2 and clang 21.1, every compile under `nice -n 19`.

## Summary (≤70 lines)

**Evidence: every claim below was compiled and run.**
- Shop prototype (`proto/c/`): one of every construct, consumed from C and C++. All 26 matrix steps OK: gcc and clang with c99, c11, c17 and c2x, `-Wall -Wextra -Werror -pedantic -Wconversion -Wshadow -Wstrict-prototypes`, plus `-ffreestanding`. The header also builds as C++17/C++20 under g++ and clang++. gcc and clang outputs are identical. A stricter set adding `-Wmissing-prototypes -Wcast-qual -Wundef -Wsign-conversion -Wdouble-promotion -Wvla -Wold-style-definition` is clean too.
- Formulas (`proto/formulas/`): I translated 14 functions to C from `examples/features/formulas` and `examples/features/math`.
  - They pass **all 5,930 evaluator vectors in 13 configurations**: C99..C23, -O0..-O3, `-march=native`, FMA host with `-ffp-contract=fast`, own sqrt, freestanding.
  - They agree **bit for bit with the C++ golden translation on 14,000,000 random calls**, under both gcc and clang.

**Rulings**
1. **Standard.** C99 floor; the same text is valid C11, C17, C23 and, for headers, C++17/20 in `extern "C"`.
   - Headers include only `stddef.h`, `stdint.h`, `stdbool.h`, `limits.h` and `float.h`. `stdlib.h` is pulled in only when hosted, for `abort`; `math.h` only in `.gen.c` of hosted builds. `string.h` is never used.
   - No endianness assumption.
   - `#error` when `int` is below 32 bits or floats are not IEEE.
   - All float data are hex literals, so they are exact whatever the compiler's decimal conversion. A hand-typed hex 1.3f failed 18 vectors in my prototype: the generator must compute them.
   - A hosted build whose translated code calls sqrt needs `-lm`.
   - MSVC 19.28 `/std:c11` is proposed and **unverified**. The proposed §9 row is in report §2.
2. **Names.**
   - C name = `<prefix>_` + the C++ name plan, flattened: `pfx_T_GetF`, `pfx_E_m`, `pfx_d_` for detail. Free overloads take their type: `pfx_Tone_ToWire`.
   - New emit option `prefix`, defaulting to the package path with `.`→`_`. `E8009 cPrefix` refuses a bad one.
   - One flat `E8005` scope per prefix, with new pairs created by flattening.
   - New `@c(name:)` override.
   - Translated-fn parameters are escaped against C23 and C++ keywords: C++ parses the prototypes (`new` fails g++). Libc macros are escaped too.
   - Include guards for package headers, stamp guards for runtime headers. Getters are `static inline`; data, Find and FromWire live in `.gen.c`.
   - The longest real name is 73 characters. That is assumed fine, with no finding.
3. **Enums and ids.** Every finite domain is a C `enum` type in the API, never in storage, with the C++ enumerator values.
   - I rejected the one-member struct: no `switch`, and gcc `-pedantic` refuses it in a static initializer (`proto/ids/run.log`).
   - Mixing two domains is diagnosed: clang by default, gcc with `-Wextra`. C++ includers get hard errors (tested).
   - Documented limit: in C an integer converts to an enum silently.
   - Codes outside int32 become macros. The real project has none.
4. **Values.**
   - Opaque refs `{store*, uint32 row}`, with `static inline` getters per field.
   - `canon_str {ptr, len}`, **without** NUL.
   - Lists and maps are handles per element type with `Len/At` and `KeyAt/ValueAt/Find`. No pointer spans, so storage can be packed.
   - Optionals: `bool GetF(ref, T* out)`; out gets zero when absent.
   - Variants use `GetKind` + `As<Case>(ref, out)`; dependent types use `GetBranch` + `As<Branch>`.
   - No view struct in 0.5.2.
   - Benchmark: a getter through the store pointer costs nothing measurable against a raw array.
   - "Same result" is defined concretely (values, order, lookups, refusals), with three tests: shared vectors, a C dump driver diffed with Go/C++, and C++ as an oracle.
5. **Errors.**
   - Partial accessors return bool + out.
   - Out-of-range `At` or `Get` calls `CANON_C_TRAP()` (`abort`, or `__builtin_trap` when freestanding), where C++ aborts.
   - Evaluation errors go to a caller-owned `canon_eval {code, signals}` passed first. No global state, no errno, no allocation, no init.
   - Baked data is pure `.rodata`. C++ baked builds vectors at first use.
6. **Formulas.**
   - Every product goes through a `volatile` local. Measured: GCC ignores `#pragma STDC FP_CONTRACT`; gnu-mode gcc and clang both fuse a plain `x*y+z`; aarch64 output has 0 `fmadd`.
   - The runtime `canon_c_rt.h` is ~320 lines, C only, with its own bit-exact sqrt (20M inputs, 0 differences) and floor/ceil/round without libm.
   - Not yet expressible: String results (they need a caller buffer) and Float text in templates (that needs a Ryu-class printer).
   - **Recommendation: 0.5.3, as a parallel track, not 0.5.2.** The real project has 0 translated functions. 0.5.2 refuses them with `E8019 CTranslated`.
   - Cost is about 3 units either way: translator port of ~1,500 C++-generator lines, runtime + conformance writer, review. In 0.5.2 they sit on the critical path.
7. **Modes.**
   - The same getters serve baked and data mode: refs carry their store, and only acquisition differs. Baked uses `const pfx_V* pfx_GetV(void)`; data uses `pfx_V_Open(bytes, len, arena, cap, err)` plus `pfx_kVAllocPerByte`. No malloc, no `Load(path)`.
   - C `types` mode = declarations only (no JSON exists in C). This is an EMT-07 exception to write into CODEGEN.
8. **Defines.** The C emit writes `<last>.defines.gen.h` byte-identical to C++'s; it is already valid C99, tested. No push_macro wrap is needed. Add C-only keywords (`restrict`, `_Bool`, …) to the define-name check.
9. **Out of scope:**
   - JSON decoders and the `open` option
   - `embedded` mode
   - runtime inputs (`E8019 CInputs`)
   - snapshots and store (`E8202`)
   - `@cpp(struct:)` legacy structs
   - String results and Float templates
   - `Load(path)`
   - full opacity (documented limit)

**Open points:** O1 store visibility; O3 file names (`.gen.h` clashes with C++ in one directory); O4 record results of formulas; O8 `@c(name:)` needs a GRAMMAR row.

**Unverified:** MSVC, GCC 9/Clang 10 floors, `-m32`, running on aarch64 (asm only), big-endian, embedded toolchains. `shop.canon` was never checked by a compiler. The storage layout is illustrative; P2 owns it.

---

# FULL REPORT

## 0. Rulings at a glance
| # | Question | Ruling | Main rejected alternative |
|---|---|---|---|
| R1 | Standard | C99 floor; the same text is valid C11/C17/C23 and, for headers, C++17/20 inside `extern "C"`. No C11-only feature is used. | C11 floor: `_Static_assert` buys nothing the generated code needs. C23 `enum : uint8_t`: not portable. |
| R1 | Freestanding | Headers use only `<stddef.h> <stdint.h> <stdbool.h> <limits.h> <float.h>`. `<stdlib.h>` only when hosted. `<math.h>` (sqrt) only in hosted `.gen.c`. No `<string.h>`. | memcpy/memcmp: not freestanding before C23. |
| R1 | Endianness | None. Baked data are initializers; 0.5.3 assembles little-endian by shifts. | — |
| R2 | Names | `<prefix>_` + C++ plan name, flattened. Overloads take their type. Option `prefix`. One flat `E8005` scope per prefix. | A snake_case rename: a second word split and a second collision class. |
| R2 | Guards, inlining | Standard guards `CANON_C_GEN_<PFX>_<LAST>_H`; stamp guards for runtime headers (as §7.4). Getters, `Len/At/Get`, ordinals and enum-domain lookups are `static inline`. Data, Find, FromWire, ToWire and translated fns live in `.gen.c`. | `#pragma once`: two identical copies in one TU would collide. All getters in `.c`: a call per field. |
| R3 | Enums, ids | Every finite domain is a C `enum` type in the API, never in storage, with C++ enumerator values. | One-member struct: no switch, not a static initializer under gcc -pedantic. |
| R4 | Values | Refs `{const pfx_d_Store* s_; uint32_t i_;}`; inline getters; `canon_str {ptr,len}` without NUL; list/map handles per element type; optionals `bool GetF(ref, T* out)`; no view struct. | A plain index breaks 0.5.3 and foreign records. Spans expose storage width. NUL is a promise zero-copy 0.5.3 cannot keep. |
| R5 | Errors | bool + out for partial accessors; trap for out-of-range ids and indexes; caller-owned `canon_eval`. | A global handler like C++: mutable global state, needs atomics. |
| R6 | Formulas | Bit-exact, proven. `volatile` products. Ship in 0.5.3 (parallel track). | In 0.5.2: +3 units for 0 current users. |
| R7 | Modes | Same getters for baked and data; only acquisition differs. C `types` = declarations only. | Baked-only refs would break every getter in 0.5.3. |
| R8 | Defines | Reuse `<last>.defines.gen.h` byte for byte. No push_macro wrap. | `@c(defines:)` and a second header format. |
| R9 | Out | §10. | — |

## 1. Evidence (paths relative to the scratchpad's `P3/`)
- `proto/c/shop.canon`: the source the prototype stands for. It holds consts; a plain and an `@codes` enum; a baked id; a coded id; a nested record; optionals; `[String]`, `[[Int]]`, `[Effect]`; `{Element: Int}`; `ref T?`; a variant; a dependent type; a stored method; a lookup; a translated fn. It is a design input, never compiled by canon.
- `proto/c/canon_c.h` (~100 lines): proposed public runtime with `canon_str`, `canon_eval`, `canon_str_eq/cmp/of`, `CANON_C_TRAP` and the platform `#error`s.
- `proto/c/canon_c_rt.h` (319 lines): C-only helpers for translated code, float guards, own sqrt, floor/ceil/round without libm, `FloatEnvironmentFault`.
- `proto/c/shop.gen.h`, `shop.gen.c`, `shop.defines.gen.h`: hand-designed output. `gen_shop_c.py` computes the pool, offsets and sorted indexes.
- `use_shop.c`, `use_shop.cpp`, `use_shop.expected`: consumers through the public surface only.
- `proto/c/build.sh` → `build.log` (26 steps, all OK). With `W=-Wall -Wextra -Werror -pedantic -Wconversion -Wshadow -Wstrict-prototypes`:
  - gcc and clang × c99/c11/c17/c2x compile `shop.gen.c` and `use_shop.c` (`-O2`), then link and run.
  - Both compile `shop.gen.c` with `-ffreestanding`.
  - g++/clang++ `-std=c++17 -Wall -Wextra -Werror -pedantic -Wconversion -Wshadow` compile `use_shop.cpp`, linked with the gcc C object: `failures=0`; c++20 also OK.
  - gcc and clang outputs are identical.
  - `g++ -DMIX` (int→id, id→id) gives 2 errors, as intended.
- `proto/strict.sh` → `strict.log`: `-std=c99 $W -Wmissing-prototypes -Wcast-qual -Wundef -Wsign-conversion -Wdouble-promotion -Wvla -Wold-style-definition` passes on all three .c files with both compilers. `clang -Weverything` adds only padded, unsafe-buffer, float-equal, bad-function-cast and covered-switch-default warnings, which I do not propose to promise.
- `proto/formulas/` (`fx.gen.h`, `fx.gen.c`, `extract_vectors.py` → `fx_vectors.inc`, `fx_conformance.c`, `build.sh` → `build.log`):
  - Every row prints `vectors checked=5930 failures=0`.
  - gcc rows: `c99 -O2`, `c11 -O0`, `c17 -O3 -march=native`, `gnu11 -O3 -march=haswell -ffp-contract=fast`, `c2x -O2`, `-DCANON_C_OWN_SQRT`, `-ffreestanding`.
  - clang rows: the same set without -O0.
  - `-ffast-math` is refused with `#error`; compiling `fx.gen.c` as C++ is refused with `#error`.
- `proto/formulas/cpp/diff.cpp` → `build.log`:
  - gcc/g++ -O2: 14,000,000 calls, 0 mismatches.
  - clang/clang++ -O3 -march=native: 14,000,000 calls, 0 mismatches.
  - Functions: upgradedPrice, attackAfter, mulAdd, mulAdd32, root, power, ushr. Inputs include NaN/Inf bit patterns; value bits and the first error code are compared.
- `proto/formulas/sqrt_test.c`: own sqrt vs glibc, 19,990,172 inputs, 0 differ.
- `proto/ids/run.log`: struct vs enum ids. `proto/bench/`: getter cost. `proto/names/`: escaping pitfalls.

## 2. R1 — Standard, compilers, freestanding, MSVC
- **C99 is enough.** The generated text uses `//`, `static inline`, stdint/stdbool, `INT64_C`, hex float literals and mixed declarations. It uses no `_Static_assert`, compound literals, designated initializers in headers, VLAs or `_Generic`.
- **Narrow enums in C11.** The enum type appears only in the API (registers); storage, which is reference layout, holds the narrowest unsigned. In the real project 427 of 457 enums are `uint8_t`. `-fshort-enums` and C23 `enum : T` are not relied on.
- **`#error` checks in `canon_c.h`:**
  - `INT_MAX >= 2147483647`: enumerators hold positions (up to 13,650 in the real project) and codes (all within int32).
  - `FLT_RADIX == 2`, `DBL_MANT_DIG == 53`, `FLT_MANT_DIG == 24`.
- **Float literals are hex.** C11 6.4.4.2p3 allows a decimal literal to round to a neighbour; hex is exact. Hex floats are C99 and C++17.
- **The generator must compute hex from bits.** My hand-typed `0x1.4ccccp+0f` (1.3f) failed 18 vectors.
- **Freestanding.**
  - `CANON_C_TRAP()` is `abort()` when hosted, `__builtin_trap()` on GCC/Clang when freestanding, and otherwise must be defined by the user (`#error`).
  - `CANON_C_OWN_SQRT` is implied by `-ffreestanding`: a digit-by-digit integer root, bit-exact.
  - floor, ceil, round, fabs, signbit and isfinite need no libm.
  - Hosted builds with sqrt need `-lm`: every hosted row failed to link before I added it.
- **MSVC.** Proposed VS2019 16.8+ `/std:c11`, refusing `_M_FP_FAST` and `_M_IX86_FP < 2`. UNVERIFIED.
- **Proposed §9 row.** C: C99 (also C11, C17, C23) on GCC ≥ 9, Clang ≥ 10, MSVC 19.28 `/std:c11`. Headers also compile as C++17/20 in `extern "C"`. Hosted translated sqrt links `-lm`. Freestanding needs no library and defines `CANON_C_TRAP()` off GCC/Clang. Why: stdint.h, stdbool.h, static inline, hex floats.
- **Proposed warning promise.** `-Wall -Wextra -Wpedantic -Wconversion -Wsign-conversion -Wshadow -Wstrict-prototypes -Wmissing-prototypes -Wcast-qual -Wundef -Wdouble-promotion -Wvla -Wold-style-definition`. The version floors are copied from the C++ row and untested.

## 3. R2 — Names
- **Flattening rule.**
  - Class `T` → `pfx_T`; member → `pfx_T_GetF`; enumerator → `pfx_E_m` (member verbatim); constant → `pfx_NAME`; `detail::` → `pfx_d_`.
  - The overloads `ToName/ToWire/IsRetired/ToPosition/IsKnown/ToCode` → `pfx_<Type>_<Fn>`.
  - `k<E>Members` → `pfx_k<E>Members`; `<C>::Open` → `pfx_<C>_Open`.
  - C-only names: `pfx_<T>Ref`, `pfx_List_<Elem>`, `pfx_Map_<K>_<V>`, `pfx_Keyed_<T>`, `pfx_Table_<T>`, `pfx_k<E>Count`. `<Elem>` is `Int`, `Float32`, `String`, a type name, `Opt_<E>`, `List_<E>`, or `<otherprefix>_<T>`.
- **Prefix option.**
  - Default: package path with `.`→`_`.
  - `E8009 cPrefix` unless it matches `[A-Za-z][A-Za-z0-9]*(_[A-Za-z0-9]+)*`, and also for `canon` or `canon_*`.
  - Packages may share a prefix, as C++ namespaces are shared.
- **Collisions.** `E8005` in one flat scope per prefix, with variants both/derived. Flattening adds these pairs:
  - type `A` member `B_C` vs type `A_B` member `C`;
  - `pfx_List_Int` vs a type `List_Int`;
  - `<T>Ref` vs a type `<T>Ref`;
  - `k<E>Count` vs a constant of that name.

  Way out: `@c(name:)` (a new GRAMMAR §8 row) or a Canon rename.
- **Reserved names.** A generated name can meet libc only by equalling an entry of the §2.1 C-library list (e.g. `int8_t`), giving `E8005`. Translated-fn parameters and locals keep Canon names but are escaped with `_` when they are:
  - a C23 keyword;
  - a C++ keyword (`int64_t f(int64_t new)` fails g++, tested);
  - a C-library macro;
  - `canon_*`;
  - a `_X` or `__` shape.

  Shadowing libc functions (`y0`, `div`) triggers no gcc/clang `-Wshadow` warning (tested).
- **Length.** The longest real name is 73 characters. 3,265 of 4,836 names exceed 31 characters and 12 exceed 63. All promised toolchains handle that; no finding.
- **Placement benchmark** (`proto/bench`): scan 0.30–0.36 ns/row through the store pointer vs 0.37 raw. Random access is memory-bound and equal. gcc hoists the column pointer out of the loop. Unused `static inline` costs nothing; `.gen.c` functions are dropped by `--gc-sections`.
- **Literals.**
  - Use octal escapes for bytes ≥ 0x80: hex escapes are greedy (`"\xe2\x82\xacabc"` is out of range, tested).
  - Write `?\?` to avoid trigraphs (C99–C17).
  - Doc lines ending in `\` follow C++'s `/** */` rule: in a `//` comment they splice the next line, which gcc `-Wcomment` reproduces.

## 4. R3 — Enums and ids (`proto/ids/run.log`)
| | one-member struct | C enum |
|---|---|---|
| static initializer `static const T x[] = {A, B}` | gcc -pedantic error "initializer element is not constant"; clang OK | OK |
| `switch` | error (both) | OK; `-Wswitch` catches a missing member |
| passing another domain | error | gcc `-Wextra` / clang default diagnose it |
| int → domain | error | silent in C (clang `-Wassign-enum` is optional); error in C++ |
| ABI | 2 bytes in a register; `T[7]` = 14 bytes | the enum type is never stored |

- Values match C++: positions, or codes for `@codes` and coded ids.
- A coded id finds its position through `pfx_d_<Id>OrdinalOfCode` (offset/direct/search), as C++ does.
- Codes outside int32 become `typedef <code type>` + `#define pfx_E_m INT64_C(..)`. The real project's `@codes` are 333×UInt8, 22×UInt16, 11×UInt32, 1×Int16, 1×Int32, all within int32.

## 5. R4 — Value surface
- **Refs.** `typedef struct pfx_TRef {const pfx_d_Store* s_; uint32_t i_;}` for each record, case and dependent type. `i_` is the row in T's pool. Table rows, nested records, list elements and resolved refs are all rows of the same pool.
- **Foreign records.** Q's `.gen.c` defines a `p_d_Store` instance, and P's getters read it. This replaces C++ make hooks.
- **Getters** keep C++ names. Duration is `int64_t` ms. String, asset and literal union are `canon_str`. Enums and ids are their enum type.
- **Lists.** `pfx_List_X {s_, first_, len_}` with `_Len` and `_At`; `At` past the end traps.
  - `[[X]]` gives `List_List_X`.
  - `[T?]` gives `bool _At(l, i, T*)`.
  - `[R]` and resolved `[ref R]` give `List_R`; their keys give `List_RId`.
- **Maps.** `pfx_Map_K_V` with `Len`, `KeyAt`, `ValueAt` (source order) and `bool Find`, a binary search over the generator-sorted order.
- **Keyed lists and table fields.** `pfx_Keyed_T` / `pfx_Table_T` with `Len/At/Find` (+`Get`).
- **Optionals.** `bool GetF(ref, X* out)`; out is zero when absent. Optional lists and maps fill a handle out. I rejected `Has` + a total `Get`: a forgotten check silently reads 0.
- **Variants:** `GetKind` + `As<Case>(ref, out)`. **Dependent types:** `GetBranch` + `As<Branch>(ref, out)`; ref branches give the key, define branches add `As<Branch>Value`.
- **Containers.**
  - `const pfx_V*` with `Len`, `At`, `Get(id)` and `bool Find`/`FindBy<F>`.
  - The baked accessor is `pfx_GetV(void)`; a record value returns a `pfx_RRef`.
- **Constants** are macros, so they are constant expressions with no storage:
  - `INT64_C`, hex floats, `true`/`false`, string literals, enumerators;
  - list constants as `pfx_List_X pfx_NAME(void)`;
  - bound constants `#define pfx_T_kFMin`.
- **No view struct** in 0.5.2. `pfx_T_Load(ref, pfx_TView*)` can be added later without a break.
- **"Same result" means:**
  1. values (floats bit-identical, strings byte-identical, the same enumerator values);
  2. order (entry, list, source map order; members in declaration order; lookup cells in domain order);
  3. lookups (Find, FindBy, Get, FromWire, FromCode hit and miss as C++);
  4. refusals (a trap where C++ aborts; the same codes; lookups read the lower-bound cell; 0.5.3 matches `binwire.Verdict`).

  Tests: shared vectors (done), a C dump driver diffed with Go/C++ (GO-BINDRIVE pattern), and C++ as an oracle (done).

## 6. R5 — Errors
- Partial accessors use bool + out, and always write out.
- Total accessors (`At`, `Get`) trap when out of range, at the cost of one compare.
- `canon_eval` is passed first to translated fns and to lookups with integer parameters; enum/Bool/id lookups take none. This is decided by the signature, never the body.
- Helpers keep the first code, count signals (DECISIONS 586 reads `signals`) and return 0. Tested: `taxed(2000000)` gives 0, `E3204`, signals=1.
- No errno, no allocation, no globals, no init; everything is const.
- C leaves argument evaluation order unspecified, like C++, so CONFORMANCE §2.3's binding to locals applies. My own test hit this: `printf` with `f(&ev)` and `ev.code` differed between gcc and clang.

## 7. R6 — Formulas
- **Runtime.** The `canon_c_rt.h` helpers carry `canon_eval*`.
  - Products go through `volatile`.
  - Float32 is computed in binary64 and narrowed once after the check.
  - `Int(f)` is range-checked before the cast.
  - Shifts and bits go through uint64; `ModInt` guards `% -1`.
  - fast-math and excess precision hit `#error`; clang compiles the helpers under `float_control(precise)`.
  - Arithmetic happens only in int64, uint64, double and float, never on promoted narrow types.
- **Contraction evidence** (x=y=1+2^-27, z=-(1+2^-26)):
  - Plain `x*y+z` gives 0x1p-54 (fused) with gcc gnu11 (GNU default `-ffp-contract=fast`); gcc ISO c11 gives 0. clang fuses in every mode.
  - `#pragma STDC FP_CONTRACT OFF` is ignored by GCC (`-Wunknown-pragmas`) and honoured by clang unless `-ffp-contract=fast`.
  - The volatile form gives 0 in all 6 configurations.
  - aarch64 clang -O3 fp-contract=fast: 0 fmadd in `fx.gen.c` against 2 in the plain form.
- **Signatures.**
  - `R pfx_Fn(canon_eval*, …)` in `.gen.c`.
  - `T?` parameter: `bool x_ok, T x`. `T?` result: bool + out.
  - Methods and structured parameters: public `pfx_T_Fn(ev, ref, …)` over the pure `pfx_d_T_fn(ev, paths…)`.
- **Not yet expressible.**
  - String results: need a caller buffer, `size_t f(ev, char* buf, size_t cap, …)`.
  - Float/Float32 template text: needs a Ryu-class printer. Integer templates are about 100 lines.
  - Both refused: `E8019 CStringResult`, `CFloatText`.
- **Recommendation: 0.5.3, as a parallel track, not 0.5.2.**
  - The real project has 0 translated fns (0 "Translated from" in 148 headers; its two conformance files test lookups).
  - `canon_eval` is fixed in 0.5.2, so adding formulas later is non-breaking.
  - Cost about 3 units either way: translator port (translate*, params, signals, operators, fns ≈ 1,500 lines of the C++ generator), runtime + `<last>_conformance.gen.c` writer (≈ 950 lines of conformance*.go), review.
  - 0.5.2 refuses with `E8019 CTranslated`; ways out: a lookup of ≤ 8,192 cells, or no C emit for that package.
  - String results and Float text: +1 unit each, later.

## 8. R7 — Modes
- **baked:** static const `.rodata`, one store per package, no heap, no init.
- **types:** declarations only, because there is no JSON in C:
  - constants;
  - enums, kind and branch enums;
  - coded ids (non-coded ids are `canon_str`);
  - bound constants;
  - the defines header;
  - from 0.5.3, pure translated fns.

  No records, variants or dependents; this is an EMT-07 exception to specify.
- **data (0.5.3).** Convention fixed now:
  - `const pfx_Items* pfx_GetItems(void)` (baked) vs `const pfx_Items* pfx_Items_Open(const void* bytes, size_t len, void* arena, size_t cap, canon_c_bin_error* err)`, plus `extern const size_t pfx_kItemsAllocPerByte`.
  - Record values: `bool pfx_OpenDeck(…, pfx_DeckRef* out)`.
  - No malloc, no globals, no `Load(path)`.
  - Switching mode changes only the acquisition lines.

## 9. R8 — Defines
- `<last>.defines.gen.h` is valid C99 and was included in the matrix. The C emit writes the same bytes; a cpp and a c emit may write one path when the bytes are equal, as runtime files may. C-only consumers can use `emit cpp {mode: defines}`.
- Add the C-only keywords (`restrict _Bool _Alignas _Atomic _Complex _Generic _Imaginary _Noreturn _Static_assert _Thread_local`) and `canon_c.h` names to the define-name `E8011` check for packages with a c emit.
- No push_macro wrap. `E8005 foreignDefine` stays for a define spelled like a `pfx_` name.

## 10. R9 — Out
- **JSON decoders and `open`:** no JSON in C. C `types` is declarations only; `open` gives `E8009 open`.
- **embedded:** `E8019 unbuilt`.
- **Runtime inputs:** they need getenv and the pattern automaton. `E8019 CInputs`; way out: a package without a C emit.
- **Snapshots and store:** they need C11 atomics. `E8202` in every C mode for now.
- **`@cpp(struct:)`:** not applicable.
- **String results and Float templates:** `E8019`.
- **`Load(path)`:** C has Open only.
- **Full opacity:** documented limit.
- **16-bit int, non-IEEE floats, fast-math, x87 excess precision:** `#error`.

## 11. Mapping checklist (from `internal/gen/cpp/`)
| C++ construct | C |
|---|---|
| Header (writer/includes) | marker `// GENERATED by canon from <dir>/. DO NOT EDIT.`; guard; `canon_c.h` + imported headers (relative); `extern "C"` |
| Constants and bound constants | macros |
| Enums (enums, enums_tables) | `typedef enum`; `pfx_E_ToName/ToWire/FromWire/IsRetired`; `pfx_kEMembers[]`, `pfx_kELiveMembers[]`, `pfx_kECount` |
| `@codes` enum | code enumerators; `FromCode`; inline `OrdinalOfCode`; `ToPosition` |
| Open enum | out |
| Kind and branch enums | `typedef enum` |
| Baked id (idenums) | enum of positions + `ToWire/FromWire/IsRetired` |
| Coded id (coded, codeindex) | enum of codes + `FromCode`, `ToPosition` |
| Record (record, records, classes) | ref + inline getters |
| Optionals (optional, optstore, optalign) | `bool GetF(ref, out)` |
| Scalars (ctype) | C scalars; Duration `int64_t` ms; strings `canon_str` |
| Lists, nested | list handles |
| Maps | map handles |
| KeyedList and table field (rows) | `Keyed_T`, `Table_T` |
| Row of another package's record | ref type with `GetId`/`GetRetired` + `pfx_<E>Row_Record`; P's store instance held in Q |
| Refs (resolve, define_refs) | resolved ref + `GetFKey` + `GetFValue` |
| Variants (unions) | kind + `As<Case>` |
| Dependent (dependent, baked_dependent) | branch + `As<Branch>` |
| Stored methods (stored, methods) | getter |
| Package precomputed fns | static inline |
| Lookups (intlookup, rangecheck) | static inline over extern cells; int params take `canon_eval` |
| Translated fns and keyread | 0.5.3, in `.gen.c` |
| conformance* | `<last>_conformance.gen.c` (0.5.3) |
| Values, baked*, bulk* | `const pfx_V* pfx_GetV(void)`; rodata; no Build |
| baked_find | sorted static const keys; bool + out |
| make | none: store instances |
| defines, placement | same file, no wrap |
| bin* | 0.5.3 Open into an arena (P5) |
| decode*, textdecode, inputs*, snapshot | out |
| docs | `///` with §2.6 escapes |
| strict | same folds |
| float32 | float with hex literals |
| `canon_runtime.h` (680 lines) | `canon_c.h` (~100) + `canon_c_rt.h` (~320, formulas only) |

**T-rows needed:**
- T15 / T15c for C id enums. Text: "Store or send its key (pfx_<Id>_ToWire): the value is a position, not an id, and changes when entry files move."
- T8 for Find: "…Never allocates; false when absent."
- T19.
- T2 and T10 in 0.5.3.
- The `canon_eval` / `CANON_C_TRAP` runtime texts.

T17/T21 have no C counterpart. §2.4: add `.c` to the marker row; runtime markers "C runtime c_v1" and "c_v1 (translated code)".

**Findings to add or extend:**
- `E8009 cPrefix`; `E8009 open` for C.
- `E8005` flat scope with the flattening pairs.
- `E8011` for `@c(name:)` and C keywords in define names.
- `E8019 CTranslated` (0.5.2 only), `CStringResult`, `CFloatText`, `CInputs`, `unbuilt`.
- `E8202` for C; `E8004` noEmit.
- `E8152` C/C++ path clash, with the identical defines header excepted.

## 12. Open points
- **O1.** The store is in `.c`, so getters load the column pointer; measured cost is nil. A header-visible static const store would allow full folding if P2 wants it. Recommend keeping it in `.c`.
- **O2.** `uint32_t` row index in refs; keep it.
- **O3.** `<last>.gen.h`/`.gen.c` clash with C++ in one directory (`E8152`). Recommend keeping the names (Sovereign's C++ lives in `Source/…/Generated`); alternative `<last>.c.gen.h`.
- **O4.** Record results of formulas (CONFORMANCE §2.6): recommend a plain `pfx_<R>Value` out-struct for that case only, in 0.5.3, or refuse it.
- **O5.** Codes beyond int32 as macros: needs a fixture.
- **O6.** A project-level prefix map is not needed.
- **O7.** Keep the bounds check in `At` (C++ leaves it unchecked); P4 may measure.
- **O8.** `@c(name:)` needs a GRAMMAR row.

## 13. Unverified
- MSVC (C and C++ modes) and the `/W4` claim.
- The GCC 9 / Clang 10 floors.
- `-m32` (no multilib here; `FLT_EVAL_METHOD` `#error` not exercised).
- aarch64 runs (asm only); big-endian targets.
- Embedded toolchains (IAR, Keil, SDCC, arm-none-eabi).
- `shop.canon` was never checked by canon, and the storage layout is illustrative; P2 owns it.
- Not prototyped in C: formula `for` loops, `match` expressions, key reads beyond `upgradeSteps`, integer templates, record results. The 14 prototyped functions cover arithmetic, Float32, sqrt, pow, bits, optionals, switch, lookups and keyed-list reads.

