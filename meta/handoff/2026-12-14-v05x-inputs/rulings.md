# Rulings on the research passes — 0.5.1, 0.5.2, 0.5.3

The orchestrator's adjudications (technical calls are its own, DECISIONS 207) over the passes kept beside this
file: P1 (bash and env), P2 (C baked layouts), P3 (C language mapping), P4 (integration and units), P5 (C binary
reader). "Adjudication X" in the three ADRs names one of these. Louis's words that bind them, 2026-12-14:
"I just need a way in C to parse/write config from canon"; "in C it's a requirement to be not only memory
efficient but to try to spend the least memory possible while maintaining the same result (unless a very bad
trade-off with CPU, I let you decide and measure everything)"; "take care to not disturb anything going on
currently on the dev of 0.5.0".

## A. All three releases

- A1. Three ADRs, one per release (P4 §6.14). D-TARGETLANG and D-POINTREL live in the first.
- A2. DECISIONS items carry D-names only; each release's S1 numbers them at that run's start (ADR-0028 §0). ADR
  file numbers 0029-0031 are provisional the same way: if the v0.5.0 run takes one, rename at the merge.
- A3. Nothing starts before the v0.5.0 tag; the releases run in order (P4 §5). Each ADR lists what is re-checked
  after the tag.
- A4. A point release passes every "every release" gate, no lighter list (P4 §3.5, D-POINTREL).
- A5. Writing data from the consumer's program (encoders) stays v0.6's (roadmap §6). Not in these releases.
  Flagged for Louis, since he said "parse/write".
- A6. The new `api` Target constants are additive under IMPLEMENTATION-PLAN §4's review rule; `api/canon.go` is
  not edited (P4 §1.2). Flagged for Louis because CLAUDE.md lists frozen contracts as his.

## B. 0.5.1 (P1 against P4)

- B1. Target words: `bash` and `env` (P1), not `sh`. The file uses arrays; the word says what reads it.
  A bash file that holds no collection uses POSIX constructs only, and the tests prove it in dash and busybox ash:
  this is promised, so a POSIX `sh` user has a path without a third target.
- B2. One package `internal/gen/sh` for both targets; harness `internal/testkit/shell`; switch
  `CANON_REQUIRE_SHELL` (P1's names win over P4's `gen/shell`, `testkit/sh`, `CANON_REQUIRE_SH`).
- B3. A new `spec/SHELL.md` owns both targets (P1); WIRE.md gains pointers only. P4's "WIRE §8.7 unless over
  150 lines" resolves to the new document, since P1's rules pass that size.
- B4. ShellCheck is in no gate: 292 s and 11.9 GB on the real `items` file (P1), and the file carries
  `# shellcheck shell=bash disable=all` for the consumer's own runs. Real shells are the oracle. This overrides
  P4 §3.1's shellcheck step and removes shellcheck from `CANON_REQUIRE_SHELL`'s required tools.
- B5. An `env` out may be named `.env` or `.env.<word>` (compose's convention), or end in `.env`. P4 §6.6's
  refusal of a leading dot is overruled: `.env` is the name the target exists for. Checked on `main` at 17c66806:
  `stageName` needs both the `.` prefix and the stage suffix (`internal/build/stage.go:115-117`), so the sweep
  never takes a `.env` for a stage; `hidden` (`stage.go:120`) only keeps it out of the stray report. The limit is
  documented: a `.env` no emit writes any more is never reported as a stray. BUILD-SH's acceptance proves both.
- B6. Variable names derive from wire names (P4 §6.10), through WIRE §5.5.2's upper-snake rule (P1), so a rename
  by `canon edit` keeps them (API.md E34); EDIT-SHEMIT is kept.
- B7. Diagnostics: variants of existing codes wherever the meaning fits (ADR-0028's practice): E8019 for a
  type-level shape with no shell form, each with its way out (DECISIONS 305); E8005 `shell`, E8011, E8009,
  E1019 variants. New codes only for the value-level refusal and the large-file warning, if no existing code
  fits after reading ERRORS.md. Numbers at S2.
- B8. env values follow P1's rule B (the seven non-shell readers agree); the file is never to be sourced, and
  SHELL.md says so in its first paragraph. P1's open points 2-7 and 9-15 are ruled as P1 recommends.
- B9. Minimum bash for a file with arrays: 4.2 (`declare -g`), stated as "from the documented constructs, run on
  5.1, 5.2 and 5.3 only". Element-wise assignment is mandatory (bash 5.1.16 drops bytes in compound assignments).
- B10. Unit list: P4's 17 merged with P1's 12: P1's DIAG-SH is kept; P4's ROOM-IR-051, GATE, EDIT-SHEMIT,
  GOLDEN-SHRUN, PROGEN-SH, REALDATA-SH and CLEANUP-051 are kept; names follow B2.

## C. 0.5.2, C `baked` and `types` (P2 against P3 against P4)

Louis's requirement decides every conflict here: the least memory that gives the same result, unless the CPU
cost is very bad. "Memory" counts constant data, relocations, private-dirty pages, RAM and code bytes.

- C1. **Storage is P2's form H, per value**: columnar, bit-packed, the form of each column chosen from the baked
  data by the fewest bytes among the constant-time forms (P2 §recommendation). All of it is `const` data with no
  relocation, no heap, no initialisation. P2's CPU rule is adopted as the rule of the release: a form is refused
  when a getter is no longer constant-time, or when it costs more than twice the time for less than 10% of the
  bytes. Sorted pairs, the `canon-bin/1` blob (form E) and compressed strings are refused by it, with triggers.
- C2. **Accessors are per value, not per type.** Two values of one record type may pack differently, and a
  dispatch through a store of column pointers (P3's `{store*, row}` ref) would cost one relocation per column and
  would stop the linker from dropping unused columns (P2: a program reading one column keeps 12 KB of 545 KB).
  P3's store pointer is therefore overruled. This also settles P4 §6.4: another package's records inside a value
  are columns of that value, read by that value's own accessors; no object of another translation unit is copied.
- C3. **One surface for `baked` (0.5.2) and `data` (0.5.3)**, so that a program moves between them by changing
  only how it acquires the value: every accessor takes the value's container first (`const pfx_V *v`), then a
  row handle. In `baked` the container is the address of the value's layout-stamp symbol (C6) and inline
  accessors ignore it; in `data` it is the reader's context (D1). A row handle is a one-member struct holding a
  32-bit row index (4 bytes; P3's struct objection concerned ids and enums, which stay enums).
- C4. **The view struct exists from 0.5.2** (P3's "no view struct" is overruled, because D2 makes it the only
  row read in `data` mode): per record type, a plain struct of the declared C types, filled by
  `pfx_V_Read(v, row, &out)` (P2: 106 ns for 95 fields). `baked` adds the per-column getters (P2: 0.8 ns);
  the shared subset of both modes is acquisition, `Len`, `At`, `Find`, `Read` and the list and map accessors.
- C5. **Strings are `canon_str {ptr, len}` with no terminator** (P3). P2's terminated pool is overruled: the
  terminators are 3.1% of the text, text is 81% of what H stores, and `data` mode cannot give one. The pool is
  deduplicated and suffix-shared, one per package. A copy helper gives a C string. Trigger kept for an option.
- C6. **Headers**: inline accessors by default, with a layout stamp: a symbol whose name carries a hash of the
  value's layout, referenced by every consumer through the container, so a stale header fails at link instead of
  reading wrongly. The emit option for a stable header (prototypes only, P2's Hx, 0.4-1.5 ns per getter) is in.
- C7. Optionals: `bool GetF(v, row, T *out)` (P3), not P2's `_has` pair: a forgotten check must not read 0.
  Out-of-range `At` and `Get` trap (P3 R5); partial lookups return bool and write `out`.
- C8. Enums and ids are C `enum` types in the API with the C++ enumerator values, never in storage (P3 R3).
- C9. Lookups at the boundary take the fewest bytes: name to id by a sorted index (P2: 15.5 KB and 154 ns
  against a perfect hash's 19.4 KB and 30 ns); code to row by the smaller of the direct array and sorted codes.
  The 2×/10% rule of C1 is for getters; a name lookup happens once per key. Trigger: a consumer with a name
  lookup in a hot path.
- C10. C99 is the floor (P3 R1); freestanding headers only; no endianness assumption: the bit reader composes by
  shifts, with a little-endian fast path behind a detection macro, and P2's MCU 32-bit read window is in.
- C11. **Translated functions are refused in C** in 0.5.2 and 0.5.3 (`E8019`, with its ways out). P3 proved them
  bit-exact in C (5,930 vectors in 13 configurations, 14,000,000 calls equal to C++; products through `volatile`)
  and the proof is recorded so a later release builds on it, but P4 sizes them at 9 units and 55 more minutes in
  every release, the real project has none, and Louis said "I don't really need runtime now". Precomputed
  results and lookups are in; `canon_eval` is defined in 0.5.2 because integer-parameter lookups need it.
  Flagged for Louis.
- C12. C `types` mode declares types, constants, enums, coded ids and the defines header only: no JSON decoder
  exists in C (P3 R7, P4 §6.2).
- C13. Names: P3 R2's prefix plan, with per-value accessor names under C2; file names `<last>.gen.h` and
  `<last>.gen.c` (a C and a C++ emit of one package in one directory is `E8152`, documented); runtime headers
  `canon_c.h` (0.5.2), `canon_c_bin.h` (0.5.3).
- C14. The memory requirement is a release gate (`bench-c-mem`, D-CMEMGATE): bytes against a packed lower bound,
  zero bytes of `.data` and `.bss`, zero relocations, zero allocations (linked with `malloc` wrapped to abort).
- C15. Unit list: P4 §4.2, with GEN-C units re-cut for H (the layout chooser, the bit writer, the string pool,
  the accessors, the view struct), the conditional formula block dropped (C11), and P3's and P2's "in" points.

## D. 0.5.3, C `data` (P5 against P3 against P4)

- D1. The reader is P5's: the whole file is checked at open in BINARY.md §6's order (Whole mode, so `binwire`
  needs no new mode and no read can fail afterwards), nothing is allocated, 56 bytes of context per value, rows
  decoded on demand from the caller's bytes. Per-chunk checking is refused: it would accept files the reference
  refuses. P5's decision rule (fixed before its results) is adopted as written.
- D2. The row read in `data` mode is `Read` into the caller's view struct (P5: 24-27 ns for 90 fields).
  Per-field getters are refused in `data` mode (136 ns for the last field, 9.6-13 KB more code per type), as are
  the offset index, the row cache and eager structs. The surface is C3's and C4's shared subset.
- D3. The 12-13× slower three-field scan against an in-memory array is accepted and documented, with the way
  out (build an array from the reader in 0.2 ms, or use `baked`).
- D4. Duplicate-key detection in nested string- or integer-keyed collections takes a caller scratch buffer at
  open (4 bytes per key); enum keys use a stack bitset (P5 open point 4). The validator's stack is bounded and
  stated (P5: 1.8 KB for `Item`, to be reduced).
- D5. `embedded` mode stays `unbuilt` for C; a file linked in as a constant array is the documented ROM path.
- D6. The `binwire` defect P5 found (`internal/binwire/decode_chunk.go:37`, an untyped `0` for an `Int`
  argument: `canon decode` exits 3 on a functions row with trailing bytes) is reported to the v0.5.0 run. If it
  is still on `main` at the tag, it is the first unit of 0.5.1 (BIN-FNSROWLEN), not of 0.5.3.
- D7. P5's open point 2 (`noEntry` against `unknownValue` for a ref into another value of the same package) is
  a question on DECISIONS 688's sentence: the 0.5.3 ADR quotes both texts and leaves it open for the
  orchestrator after the v0.5.0 tag, since BIN-HELDCHAIN (689) is still moving that rule.
- D8. Encoders stay v0.6's (A5); P5's size estimate is recorded.

## E. ADR-0029's open points (its §13.2) and discrepancies (§13.1)

- E1. Discrepancies D1-D11 are accepted as the assembler resolved them (the repository wins over a pass).
- E2. O1-O5 and O7-O13 are ruled as the ADR's defaults.
- E3. O6 is overruled: a bash or env emit whose selection writes nothing is refused, as `textEmpty` and
  `definesEmpty` refuse theirs (the strictest option, DECISIONS 25; one precedent, not two behaviours).
- E4. O9 stands with a condition: P1 measured node's dotenv library, not `util.parseEnv`. TESTKIT-SHELL's first
  acceptance is that `util.parseEnv` reads rule B's 310 probe values identically; if it does not, the oracle for
  env is a Go reference reader of rule B and node leaves the required tools.

## F. ADR-0031's open points and discrepancies

- F1. Its fourteen discrepancies are accepted as the assembler resolved them. D1's "Whole mode" reads `Strict`,
  `binwire`'s name for it (`internal/binwire/constants.go:152`). C10's little-endian fast path is for baked
  columns only: BINARY.md §6.6 forbids a host-order fast path on file bytes.
- F2. Open 1: `At`, `KeyAt`, `ValueAt` and `Find` on a collection inside a row stay in `data` mode with their
  cost stated (O(i), O(n)); **a cursor joins the shared subset of C3/C4 in both modes**. Binds ADR-0030.
- F3. Open 2: optional members of the view struct are presence bits, read through
  `bool Get<F>(const view *, T *out)`. Binds ADR-0030.
- F4. Open 4: a ref member of the view holds CODEGEN §5.8's key-getter type in both modes, resolved with `Find`
  or `Get`. Binds ADR-0030.
- F5. Open 11: C3's promise is source compatibility between the modes, not one layout of the view. Binds
  ADR-0030.
- F6. Opens 3, 5, 6, 8, 9 as recommended (per-kind context with 56 bytes as the bound; a snapshot open without a
  store for `@reload`; the C-only `E8154` variant `scratch`; `canon_c_bin.h` with `canon_c_bin.c` compiled once
  per program, which amends C13; `FindBy<F>` by a documented scan). Open 7 as D7. Open 10 follows ADR-0030.
- F7. Two v0.5.0 findings confirmed by reading `main` at 17c66806, reported to Louis, not fixed here:
  `decode_chunk.go:37` (D6), and `runtimeFiles` (`internal/build/constants.go:147`) lacking
  `canon_runtime_bin.h` and `rt/bin.go`.

## G. ADR-0030's open points and discrepancies

- G1. Its discrepancies are accepted as the assembler resolved them, including the added BUILD-CTARGET unit and
  the `View` suffix, `pfx_E_Member(i)`, `CInputField`, `E8003 option`, and the C variants of `E8011` and `E8005`.
- G2. Open 1: how a string's length is stored is decided by LAYOUT-MODEL's measurement, by C1's rule: the
  fewest bytes among the constant-time forms (a length column, a length prefix in the pool; the terminated pool
  is not constant-time for `canon_str` and stays refused). C5 stands; its "3.1%" is the terminators alone.
- G3. Open 2 amends C9: a coded id's `Get(id)` runs on every access, so C1's getter rule applies to it, not
  C9's boundary rule: offset if it applies, else direct, unless search saves at least 10% of the value's bytes
  plus the direct array. C9 stays for name lookups.
- G4. Opens 3, 4 and 5 as recommended: map `Find` scans up to 16 pairs, else a packed sorted permutation; one
  project-wide `E8005` scope for C with the variant `prefix`; the memory gate's ratio is fixed at 1.15 times the
  packed lower bound, a first run above it is a gap for the orchestrator, and a run never raises it.
- G5. ADR-0031 is aligned to ADR-0030's twelve spellings (its §0 already says 0.5.2's spelling wins).

## H. ADR-0029, review round 1 (FAIL: 1 CRITICAL, 8 MAJOR, 20 MINOR; the reviewer's F1-F30)

Every finding goes back to the assembler. The orchestrator's rulings on those that needed one:
- H1 (F1). "Writes nothing" (E3) is judged at the type level, an empty name plan, never by values.
- H2 (F4). Every indexed array gets `<N>_LEN`, for a list of scalars as for a list of records.
- H3 (F5). The reserved-name list is bash-only. `env` refuses only `PATH` and the prefixes `LD_` and `DYLD_`
  (they change what the reading process executes); `TZ`, `LANG`, `HOME`, `USER`, `TMPDIR` are writable.
- H4 (F6). One finding per field at its first place in walk order (DECISIONS 511); precedence `nul`, `envChar`,
  `envEnd`; a type-level refusal skips that field's value walk.
- H5 (F8). The test toolchains' row in IMPLEMENTATION-PLAN §11 is flagged for Louis, default as written.
- H6 (F21). A light S4 after BUILD-SH is kept.
- H7 (F24). Existing `derived` variants are reused where message and arguments fit.
- H8 (F27). A package whose only data emits are bash or env does not trigger precompute; W8031's walk stays.
- H9 (F2). BIN-FNSROWLEN is the run's first unit if the defect is still on `main` at the tag (D6).

## I. ADR-0031, review round 1 (FAIL: 1 CRITICAL, 10 MAJOR, 24 MINOR; the reviewer's F1-F35)

Every finding goes back to the assembler, with the alignment of G5. Rulings on those that needed one:
- I1 (F2). A recursive type is validated iteratively over an explicit stack in the caller's scratch, never by
  recursion: a hostile file must not decide how deep the C stack goes (512 levels at up to 1,024 bytes would
  be about 0.5 MB, fatal on a small target). A non-recursive type's stack figure is stated per value, measured
  by the acceptance on the reference toolchains. An enum-keyed bitset above 64 bytes goes to the scratch.
- I2 (F3). `scratch` is judged at the collection or level being read; `need` is the bytes required at that
  point, enclosing uses included; the requirement of a value is its peak. `ScratchSize(bytes, len)` is a pass
  in open's order without repeat detection, returning the peak or the refusal open would give earlier. A
  snapshot has its own `ScratchSize`, the largest of its values'. The five-reader agreement is asserted with a
  sufficient scratch.
- I3 (F4). A unit DIAG-CONLY teaches the catalogue a C-only variant list and is granted the one-line additions
  to the three exclusion lists in `binwire`, `gen/cpp/runtime` and `testkit/bindiff`; it lands with S2.
- I4 (F8). No undefined symbol in the runtime and generated objects at `-O2` and `-Os` on the reference rows
  (`nm -u`); GCC's rule that a freestanding environment supplies `memcpy`, `memset`, `memmove` and `memcmp` is
  documented for other toolchains.
- I5 (F7). P5's libFuzzer run covered the record value only; the table path was not fuzzed by libFuzzer and
  the ADR says so. FUZZ-C-READER seeds a table of several chunks.

## J. ADR-0030, review round 1 (FAIL: 4 CRITICAL, 19 MAJOR; the reviewer's F1-F23 and its minor list)

Every finding goes back to the assembler. Rulings on those that needed one:
- J1 (F1). Recursive types are supported in C, in both modes ("the same result"; ADR-0031 already validates
  them, I1): at a position where a record type recurs on its own path the record is not flattened. It is a row
  of the segment that already holds that type on the path; the member is stored as a row index, and the view
  holds a handle, never the struct by value. One generic handle type for a nested recursive record lives in
  `canon_c.h` so that `data` mode can fill it from file bytes. Not prototyped: the first layout unit proves it.
- J2 (F2). The string pool is written as an `unsigned char` brace initialiser: a string literal over 4,095
  bytes breaks `-std=c99 -pedantic -Werror` on gcc 15 and clang 21 (the reviewer compiled it). A pool over
  4 KB joins the compile matrix, and REALDATA-C measures the compile cost of a real pool under DECISIONS 394's
  limits.
- J3 (F3). "Constant-time" is checked on the forms the generator writes (loads, shifts, masks, one population
  count, no loop, no search), not by forbidding every call in the object code. The runtime counts bits inline
  (no call to `__popcountdi2`, so I4's no-undefined-symbol rule holds), using the builtin only where the
  compiler is known to inline it; the trap is exempt by name.
- J4 (F4). A branch column is stored wherever a dependent value's discriminant is not in its own row (most
  often the constant form, zero bytes); dependent elements, map values and keys get accessors; nothing is
  refused that C++ `baked` writes.
- J5 (F5). G2's measurement makes one choice for every package, written into the spec, not a per-package
  chooser decision; the "more than 1%" threshold is dropped.
- J6 (F6). A ref into a keyed list is stored by key. A sparse ref into a coded table is not dictionary-coded,
  so CL-14's three dependent loads hold.
- J7 (F10, F11). CS-04's last rule is dropped (the container already references the stamp). The pool's symbol
  carries no hash and the pool's bytes are not in the stamp: a string edit does not rewrite the header.
- J8 (F16). CM-05's code-size bound is not P2's mean (another surface): BENCH-CMEM's first run on the reference
  fixture is logged and the orchestrator fixes the bound from it; after that a run never raises it.
- J9 (F19). A `@codes` enum's code-to-position follows C1's getter rule, as G3 does for coded ids.
- J10 (F20). Every example that carries a C++ `baked` emit which C accepts also carries `emit c`.
- J11 (F22). Where `emit bin` refuses a value C can bake, the oracle is the C++ `baked` output.
- J12. Row handle types are per position (`pfx_<P>Row`), not per record type: accessors are already per value
  (C2), and a handle of another value must be a compile error, not an out-of-bounds read. Overrules the
  assembler's per-type handle; ADR-0031 follows.
- J13. `canon_cursor` is 32 bytes on LP64 (ADR-0031 corrects its "at most 24"). CS-32 states that in a list or
  map `at_` is an offset from `p_`, and in a cursor an offset from the container's bytes.
- J14. D-POINTREL (ADR-0029) says a new target's outputs and runtime are frozen from the release that ships
  them: 0.5.3 leaves every C output of 0.5.2 byte-identical.

## K. ADR-0030, review round 2 (FAIL: 1 CRITICAL, 9 MAJOR; the reviewer's N1-N17)

- K1 (N1). J1 covers every recursive type, not records only: variants and their cases, through every weak link
  C++ `baked` accepts (list, map, dependent map, keyed list, table field, optional). `canon_rec` serves them.
- K2 (N2). A home position always has its own segment; when it is a nested record of a parent's row, its first
  rows stand one to one with the parent's rows (absent where the optional is none).
- K3 (N3). The cut is a rule of the type, not of the value: every field on a cycle of the type graph is a cut
  in every value and a `canon_rec` member of the view. One view per type stays possible under mutual recursion.
- K4 (N4). CL-14 names CL-17's search form as its one exception (G3 keeps it when it saves at least 10%).
- K5 (N5). An accessor of a value that returns data and takes no container (a scalar `String` value, a `ref T`
  value with a string key, a precomputed `String` result, a constant-form `String` lookup cell) is defined in
  `.gen.c`, in both header modes: nothing inline may read the pool at a literal offset without a stamped
  symbol. A Canon `const` stays a macro: a compile-time constant of the header, as in any C library.
- K6 (N6). CS-05 states what P2's 25.1% measured (layout changes of numeric columns) and that the inline header
  also changes with every row count; `header: stable` is the answer for a consumer who minds. Inline stays the
  default: it is the fastest form and a stale header fails at link.
- K7 (N8). Getters are rendered from the same step table `TestFormsConstantTime` walks, and GEN-C-BAKED also
  checks the compiled out-of-line getters on the reference toolchain: no backward branch, no call but the trap.
- K8 (N9). The builtin population count is used under `__POPCNT__`, or `__aarch64__` with `__ARM_NEON`.
- K9 (N17). C does not refuse `-ffast-math`: baked reads do no floating-point arithmetic (floats are stored
  bits), and a C program built that way must still be able to read its config. Stated with its reason.

## L. ADR-0031, review round 2 (FAIL: 1 CRITICAL, 4 MAJOR; the reviewer's N1-N15)

- L1 (N1). `Open` checks a define-table key only where BINARY.md §6.3 holds the table: a field's own ref, a
  list field's elements, a dependent arm's (`internal/binwire/decode_ref.go:13, 56-59`). Elsewhere a define ref
  is a key only and an unknown key is accepted, as the reference does. The view's `<f>Value` exists in those
  three places only. BINARY.md §6.3's sentence is amended to name C.
- L2 (N2). I3's count was short: DIAG-CONLY is also granted `internal/gen/go/binrt_run_test.go`'s
  `runtimeVariants` line and `internal/testkit/bindiff/compare_test.go`'s `TestUnexposed` line, and its
  acceptance names the TypeScript helper's set.
- L3 (N3). The undefined-symbol set is `abort` alone on hosted rows and empty on freestanding rows, in both ADRs.
- L4 (N4). The fixed 512-level array is carried by every accessor that steps over, or measures, a value of a
  recursive type: `Read`, `ReadRec`, `ReadAt`, `ReadValueAt`, `Next` and `ScratchSize`, listed alike in both
  ADRs, with ADR-0030 CL-02's definition of a recursive type (as K1 and K3 extend it).
- L5 (N5). An enum-keyed collection over more than 512 members detects repeats as integer keys do (4 bytes per
  key), so the scratch bound keeps no term that the file does not pay for; the recursion term is stated as 512
  times the level size.
- L6 (N9). A `canon_str` of length 0 has a valid, non-null `ptr` in both modes (the pool in `baked`, the
  container's bytes in `data`); absent strings are that value.

## M. ADR-0030, review round 3 (FAIL: 4 MAJOR; the reviewer's N18-N24)

- M1 (N18). One rule for every occurrence of a recursive class, which replaces K2's one-to-one rows: a value
  has one segment per recursive class, holding every instance the value reaches; every occurrence of the class,
  cut or not (a field, an optional, a list element, a map value, a table field's row), is stored as a row index
  into that segment. Rows are appended by a single queue: the occurrences met outside the segment in the
  value's walk order first, then each queued row's own occurrences. A row-index column gains an identity form
  (index = row + base) costing no bytes, so the nested-field case K2 served still costs nothing. A cut is a
  `canon_rec` in the view (K3); a non-cut member of a recursive class is held by value and filled through its
  row index.
- M2 (N19). A value's stamp also covers the definitions of the enum and id types its accessors name (member
  names, order, codes): an inserted or reordered member, or reordered table entries, must change the stamp, so
  that a stale header fails at link there too.
- M3 (N20). No `c-refused/` copies: `examples/` is one project and a directory is a package (TYPES §3.1). The
  three examples with translated functions carry no C emit; the refusal is proven by `E8019`'s findings txtar.
- M4 (N21). The object-code check allows a getter to call other checked getters and `static` helpers of its
  own `.gen.c`, and exempts CL-17's search form by name.
- L2 as proven by ADR-0031 §6.1: six test lines outside `internal/diag/catalog` (I3 said three, L2 five).

## N. ADR-0031, review round 3 (FAIL: 3 MAJOR; the reviewer's R1-R11). R1, R2, R5, R10 bind ADR-0030 too.

- N1 (R1). The define-table rule is `binwire`'s predicate, in its words (`internal/ir/defines.go:10-18`,
  `internal/binwire/decode_record.go:136-138`, `decode_ref.go:201-203`): a define ref is looked up where it is a record or case
  field whose type, without its outer `?`, is `ref D` or a non-keyed list `[ref D]` of non-optional refs, or a
  dependent arm of type `ref D`; at any depth, wherever the record stands. `[ref D?]` is a list of keys only.
  The same words in ADR-0030 CS-20 and in BINARY.md §6.3's amended sentence.
- N2 (R2). The reference rows name their flags, `-fno-stack-protector` among them; on those rows the undefined
  set of a hosted object is a subset of {`abort`} and of a freestanding object is empty. A toolchain that
  enables the stack protector adds its own `__stack_chk_fail` and `__stack_chk_guard`: documented, not ours.
- N3 (R3). Inside a recursive type an enum-keyed keyed list detects repeats as integer keys do (4 bytes per
  key), so no bitset is needed per open level and the scratch bound stands.
- N4 (R4). The runtime renders 64-bit numbers without 64-bit division, so no compiler helper is called on
  32-bit freestanding rows.
- N5 (R5). A present empty string's pointer may be one past the file's last byte: valid to form, never
  dereferenced. `pfx_<T>View_Get<F>` returns the member `Read` stored for an absent `canon_str`, not a literal
  zero.
- N6 (R10). The view has no branch member for a list of dependent values; the way both modes share is the
  per-element `At<Branch>`. `Get<F>Branch` on such a list is a `baked` getter.

## O. ADR-0030, review round 4 (FAIL: 1 MAJOR; the reviewer's R1-R6)

- O1 (R1). M2 crosses packages: a value block that names an enum, id, kind or branch type of another package
  references that type's stamped symbol, declared in the other package's header, so that an older header of
  the naming package fails to link against a rebuilt owner. The naming package computes the stamp from the
  owner's emit as copy resolution selects it (CODEGEN §2.8); blocks are hashed in package-path order, then
  declaration order.
- O2 (R4). The walk order of CL-02's queue (rows first, as written, or one field over all rows before the next)
  is fixed once by LAYOUT-MODEL's measurement on the recursive fixture, by the fewest bytes, as G2 fixes the
  string-length form; the text's row-major order stands until then.

## P. Round 5 of ADR-0030 (2 MAJOR, S1-S2) and round 4 of ADR-0031 (2 MAJOR, S1-S2): the stamp rule, completed

- P1. Every public record and variant, like every enum, id, kind and branch type, has a type block and a
  stamp object unconditionally: an owner's C output never depends on its importers (the precedent is CODEGEN
  §5.14's make hooks, written "used or not"). One byte of read-only data per type.
- P2. Every accessor that returns or reads a type of another package references that type's stamp object, not
  only `Get<V>()`: a function defined in `.gen.c` does it from its header wrapper.
- P3. In `data` mode every out-of-line accessor is defined under a stamped name behind a `static inline`
  wrapper of the public name, so a unit that only reads, given a container by another unit, fails to link on a
  stale header too. `Open`'s and the snapshot `Open`'s wrappers perform P2's reads, one per foreign type, in
  package-path then declaration order. The limit left is stated: a view filled in one unit and handed to a
  stale unit.
- P4. One flag list for the reference rows in both ADRs: hosted, `-std=c99 -O2` and `-Os`
  `-fno-stack-protector`; freestanding with gcc, `-std=c99 -ffreestanding -fno-stack-protector`; freestanding
  with clang, the same plus `-nostdlibinc`; `-fno-pic` on i386 and powerpc.

## Q. The closing rounds

- Q1. ADR-0029 passed at round 3, ADR-0030 at round 6, ADR-0031 at round 5. The minor findings of each last
  round were applied by the same assembler and checked by the orchestrator, with no further review round.
- Q2 (ADR-0030 T4). Every record and variant that has a view has a type block and a stamp object, `local`
  ones included; this tightens P1's "public".
- Q3 (ADR-0031 T1, T2). A collection's `Len` and the container's `Len` and `At` stay plain inline; a stale unit
  that only calls them is a stated limit of the stamp rule.
