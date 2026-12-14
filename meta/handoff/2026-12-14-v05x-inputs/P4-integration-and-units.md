P4 summary. I could not write `/var/tmp/canon-05x-plan/P4/REPORT.md`: the harness refuses report files from subagents and asks for the text in this reply. I did not try another way around it. The full report follows the summary. The only files I left are two small probe sources in `/var/tmp/canon-05x-plan/P4/probe/` (`big.c`, `m.c`). I did not run `make`, `go test` or any gate, and I wrote nothing in the repository.

## Summary

**Units planned (S0/S1/S2 and the release are outside the counts, as in ADR-0028 §15.6)**

| Release | Planned | Opus | Sonnet | Expected to run (+35-45%) |
|---|---|---|---|---|
| 0.5.1 (`sh`, `env`) | 17 | 4 | 13 | 23-25 |
| 0.5.2 (C baked/types, translated functions refused) | 27 | 9 | 18 | 36-39 |
| 0.5.3 (C `data` over `canon-bin/1`) | 18 | 6 | 12 | 24-26 |
| **All** | **62** | **19** | **43** | **83-90** |

- 0.5.2 counts include 3 conditional units; 0.5.3 counts include 2 (BINWIRE-CMODE is opus).
- Translating C functions in 0.5.2 would add 9 units (6 opus, 3 sonnet), about 15-25 hours, and about 55 more minutes in every release's phase B.
- **Hours:** about 35-40 for 0.5.1, 60-80 for 0.5.2, 45-60 for 0.5.3, so 140-180 in all. That is about v0.5's size. Each figure includes about 10.5-11 hours of release steps.
- **Calibration:**
  - v0.4 planned 105 units, ran 149, took 103 active hours. Median unit 2.7 h; L opus units 6-10 h.
  - v0.5 so far: 92 of 104 planned landed plus 28 added (+30%), gates b00-b62. About 60 h by commit timestamps (my approximation).
  - The TypeScript target's first commit took seven review rounds, then about 50 follow-up commits over three releases.
  - 0.5.2 is long because `gen/c` is one serial queue holding two L units and two M units.

**Frozen contracts touched**
- **IMPLEMENTATION-PLAN §4.5 (IR):** `TargetSh`, `TargetEnv`, `TargetC`; the C prefix option on `Emit`; exported C plan names. Records get `C NameOptions` only if a `@c(name:)` annotation exists. All additive; reviewed by the IR owner and the GO, CPP, TS, VM and API owners, as `TargetBin` was.
- **`api` (API.md §1.2):** new `Target` constants and B1b's list. `api/canon.go` itself is untouched.
- **IMPLEMENTATION-PLAN §3:** new rows for `gen/shell`, `gen/c`, `gen/c/runtime`, `testkit/sh` and `testkit/cc`. `internal/testkit/deps_test.go` reads this table, so S1 must land the rows before the packages.
- **0.5.3:** DECISIONS 618 (R1, R3, R5, R8) amended for C. `binwire.Plan` (§4.9) and the verdict modes stay unchanged if C validates the whole file at open.
- No third-party Go dependency. Shells, shellcheck, gcc and clang are test toolchains.

**Gate costs**
- **0.5.1:** under 30 s added to `make check` (each shell run 3-10 ms, shellcheck 0.1-0.5 s per file); phase A +6 min.
- **0.5.2:** C compiles are about 10× cheaper than C++. In my probe a 5,000-row table took 0.12-0.13 s (gcc 15, clang 21) against 1.35-1.64 s for the small `pipeline.gen.cpp`. Expect 2-4 min of wall time inside `internal/gen/c`, which runs beside `internal/ir`; the gate's length stays set by `ir`'s 10:34 if C run tests stay out of `ir`.
- **0.5.3:** +2-4 min; phase B gains `fuzz-c-reader` (+10 min) and about +25% on `fuzz-binary`.
- **New environment switches:** `CANON_REQUIRE_SH` (bash, dash, node and shellcheck required; busybox optional) and `CANON_REQUIRE_CC` (gcc and clang). Both follow the skip-or-require rule of `testkit/cxx`.
- **New release gates:** `bench-c-mem` (the memory requirement needs a number) and C rows in `bench-binary`, `realdata-compile` and `realdata-binary`.

**Point releases are consistent with the written promise.** No text forbids features in a patch release; v0.1.11, v0.1.12 and v0.1.13 were feature point releases; new targets are additive, which is D-BINLANG's argument. I propose a D-POINTREL item: no language, format or API break, existing outputs byte-identical (dry-run diff of 0 lines), and every "every release" gate kept (DECISIONS 394, 546, 638, 642, 643).

**Sequencing.** Nothing from these releases starts before the v0.5.0 tag, and they run in order. Re-check after the tag:
- the DECISIONS numbers (main is at 688, 689 is BIN-HELDCHAIN's);
- the constants room after TIDY-V05 and CLEANUP, including CLEANUP's move of the bit-plan walkers and driver tables;
- BIN-HELDCHAIN's held-set rule;
- the harness shapes of GOLDEN-BINVERDICT, PROGEN-BIN, FUZZ-BIN-READER, BENCH-BINARY and REALDATA-BINARY;
- the guide files.

**Open points (my recommendation first)**
1. Refuse translated functions in C in 0.5.2 with E8019 and a way out; C formulas come later.
2. C `types` mode declares types only, with no JSON decoder.
3. The C reader checks the whole file at open (Whole mode), then decodes lazily from the caller's bytes and allocates nothing. This amends D-BINRUNTIME and needs no new `binwire` mode.
4. Another package's records inside C constant data are the riskiest layout point (P2 and P3 must rule).
5. The C runtime header needs its own name and a place in `build`'s `runtimeFiles`.
   - Unverified suspicion for the v0.5.0 run: `runtimeFiles` lacks `canon_runtime_bin.h` and `rt/bin.go`, so two packages' C++ data emits sharing one directory may clash at E8152.
6. `build` only recognises `//` markers for code files, and treats any dot-named file as hidden. A `.env` output therefore needs a ruling: I recommend refusing a leading-dot file name.
7. `diag-check` finds runtime signalling calls by function name. A C runtime written `canon_fail(...)` would slip through unchecked; DIAG-CRT and DIAG-CRTBIN close this.
8. The constants room is tight (`ir` has 11 lines left). Put the C keyword tables in a leaf `gen/c/runtime` package, and ask Louis his open question on `constants_<concern>.go` before 0.5.2.
9. Shell floors: macOS bash is 3.2. For `.env`, prove against node's `util.parseEnv`.
10. Name sh/env variables from wire names, so a rename keeps them stable (API.md E34).
11. Write three ADRs, one per release.

---

# Full report: P4, integration and run plan for 0.5.1 (`sh`, `env`), 0.5.2 (C baked/types), 0.5.3 (C data)

This pass was read-only, over `main` at `17c66806` (snapshot worktree `adr-v05x-c-sh`). File:line references are from that commit; they locate, they do not bind (ADR-0028 §0).

The target words `sh`, `env` and `c` are placeholders until P1 and P3 name them; option names such as `prefix` likewise. The internals of the C layout (P2), the C mapping (P3) and the C reader (P5) are placeholders here: sized, not designed.

## 1. The integration map

### 1.1 Every place that knows the list of targets or modes

Legend:
- **51**: 0.5.1 adds `sh`/`env` there.
- **52**: 0.5.2 adds `c` (baked and types; data and embedded refused as `unbuilt`).
- **53**: 0.5.3 adds C `data`.
- "—": no change for that release.
- **[F]**: a frozen contract.

| # | Place | What it knows | 51 | 52 | 53 |
|---|---|---|---|---|---|
| 1 | `internal/ir/constants.go:6-15` **[F §4.5]** | `Target` enum and `targetCount` | `TargetSh`, `TargetEnv` | `TargetC` | — |
| 2 | `internal/ir/constants.go:17-25` **[F]** | `Mode` enum (`ModeDefines` is cpp only) | — | — (a C `defines` mode is P3's call) | — |
| 3 | `internal/ir/tables.go:134-140` | `targetWords` | 2 rows | 1 row | — |
| 4 | `internal/ir/tables.go:166-170` | `unbuiltAlt` (E8019 `unbuilt`, DECISIONS 320) | — | C data and embedded point to baked | data row removed |
| 5 | `internal/ir/emits.go:118-160` | `readOptions`: code targets default to baked; cpp default namespace; `targetMode` | file or directory out | C defaults, default prefix | — |
| 6 | `internal/ir/emits.go:225-235` | which targets' `out` is a file | P1 decides file or directory | directory | — |
| 7 | `internal/ir/rules_emit.go:18-24, 63` | `emitRules`; `isCode` | shell-form rules and the name plan | C rules; `isCode` includes C | — |
| 8 | `internal/ir/rules_emit.go:225-257` | `bakedSelects`, `definesJudges`, `storesFns` | — | C | C data |
| 9 | `internal/ir/rules_gen.go:26-45` | `genRules[Target][Mode]` | — | C baked, C types | C data |
| 10 | `internal/ir/rules_gen_foreign.go:18-23, 121-130` | `foreignReadJudges` | — | C | C data |
| 11 | `internal/ir/rules_names.go:14-217` | per-target name plans; E8011/E8005 | sh/env variable-name plan (E8005 with target sh/env) | C plan (E8005/E8011 with target c) | data-mode names |
| 12 | `internal/ir/cppplan*` (3,436 lines), `goplan*` (4,873), `tsplan*` (877) | the name plans | small `shplan` | `cplan*`, expect between TS's and C++'s size | additions |
| 13 | `internal/ir/copies.go:140`, `internal/build/crossroots.go:15` | relative includes and imports (E8022) | — | C includes | — |
| 14 | `internal/ir/nohook.go:13`, make-hook plan files | make hooks | — | C equivalent | C data `NoHook` |
| 15 | `positions.go:79`, `precompute.go:129,153`, `rules_values.go:27,58`, `rules_gen_methodcycle.go:126-168`, `rules_gen_types.go:49-94`, `text_decoded.go`, `copyoptions.go:78-81`, `cppdeclared.go:33`, `tsplan_imports.go:119-162`, `goplan_values.go:118`, `finish.go:35` | per-target cases in stage E | review each (`finish.go`'s `FnsValue` stays json, then bin) | review every `TargetCpp`/`TargetTS` predicate | data predicates |
| 16 | `internal/conform/conform.go:105-121` | `isCode`, `isTS` | — | only if C translates functions | — |
| 17 | `internal/check/constants.go:290-312` | target and option words; `oneEmitTargets` | 2 words | `c`, prefix | — |
| 18 | `internal/check/tables.go:190-203` | `emitSpecs`; `codeGroupRules` (E8002) | 2 rows | C row and a prefix group rule (`emitmulti.go:145-147`) | — |
| 19 | `internal/check/exposure.go:12` | `codeTargets` (E2111) | — | `c` | — |
| 20 | `internal/check/emit.go:52, 98-100, 288, 314`; `emitout.go:29-60, 125`; `emittemplate.go:18`; `emitconsumer.go:14`; `emitdefines.go:11`; `emitmulti.go:28-147` | out forms (E8009 `tsOut`, `binFile`), defaults, multi-emit rules | out rules | C defaults, multi-emit rules | — |
| 21 | `internal/project/constants.go:139-141` | `out_templates` targets and required endings (E1019) | 2 entries | 1 entry | — |
| 22 | `internal/syntax/constants.go:456` | `@cpp`, `@go`, `@ts` annotation words | — | `@c` only if P3 keeps per-target overrides | — |
| 23 | `internal/build/constants.go:142-158, 200-201` | marker regexes; `runtimeFiles`; `generators`; `pathNamers`; `targetWords` | rows; **`#` marker** (the regexes match `//` only) | rows; C runtime file | C binary runtime file |
| 24 | `internal/build/place.go:107-128` | `adoptable`, `marked` | `.sh`/`.env` marked by a `#` first line | `//` markers work already | — |
| 25 | `internal/build/strays.go:86-100, 150-175`; `stage.go:119-120`; `sweep.go:19`; `textstale.go:254` | stray reporting | a `.env` name starts with `.`: `hidden()` (`tempPrefix = "."`, `constants.go:99`) never reports it as a stray, the convention build uses for staging names (DECISIONS 356) | — | — |
| 26 | `collide.go:40-107`, `emit.go:202-265`, `feedback.go:289`, `binlimits.go:49`, `textemit.go` | collisions, skips, the identical-runtime exception | tests | the C runtime's identical-content exception | — |
| 27 | `api/constants.go:146-155` **[API.md §1.2]** | `Target` constants | 2 | 1 | — |
| 28 | `api/build.go:154` | `ir.Target` to `api.Target` map | 2 | 1 | — |
| 29 | `internal/cli/constants.go:129`; `build.go:99-104` | `buildTargets`: the `--target` set and the report group order (CLI.md:303) | positions (proposed `… json, bin, sh, env, view, text`) | position (proposed `go, cpp, c, ts, …`) | — |
| 30 | `internal/edit/tables.go:63`; `renamewire.go:276-286` | `codeTargets`, `emitsData` (API.md E34/L5) | sh/env, if names come from wire names | — | `c` in data mode |
| 31 | `internal/diag/codes.go:705` (generated) | E1019 `ts` ending variant | a variant if an ending is required | — | — |
| 32 | `internal/diag/catalog/constants.go:124-125, 152-161` | runtime signalling-call regexes and the TS-only E8154 variants | — | **must match the C runtime's names, or C texts go unchecked** | same for the C binary runtime |
| 33 | `internal/testkit/golden/targets_test.go:13-37` | default and per-example targets | rows | rows | rows |
| 34 | `internal/testkit/progen/grammar/constants.go:152` | target words for generated programs (already lacks `bin`, `text`) | optional | optional | — |
| 35 | `internal/testkit/fnsize/trigger.go:33-99` | reader-size triggers for Go and C++ | — | — | optional C row |
| 36 | `internal/testkit/bindiff/run.go:116` | differential drivers | — | — | C driver |
| 37 | `internal/testkit/cxx/*` (flags `constants.go:72`, process semaphore `slots.go`, skip/require `cxx.go:58`) | C++ toolchain harness | new `testkit/sh` beside it | new `testkit/cc` sharing `cxx.Hold()` | — |
| 38 | `internal/testkit/deps_test.go:22` | reads IMPLEMENTATION-PLAN §3; a package without a row fails | rows | rows | — |
| 39 | `internal/testkit/rules_scan_test.go` | registered harness directories | new dirs | new dirs | new dirs |
| 40 | `tools/audit/.../determinism/constants.go:12-15` | `outputDirs` | covered by the `internal/gen` prefix | covered | covered |
| 41 | `tools/audit/.../diagnostics/constants.go:27` | runtime texts `internal/gen/*/runtime/*.txt` | — | covered if C texts live in `gen/c/runtime/*.txt` | covered |
| 42 | `Makefile:31-33` and fuzz/bench targets | gate composition | `CANON_REQUIRE_SH` | `CANON_REQUIRE_CC`; `bench-c-mem` | `fuzz-c-reader`; C rows in `fuzz-binary`, `bench-binary` |
| 43 | `tools/realdata-compile.sh:7-9, 76, 129, 214-231` | unit kinds cxx, go, ts; limits 1.5 GB and 60 s (DECISIONS 394) | `sh`, `env` kinds | `c` kind | — (realdata-binary covers it) |
| 44 | `.github/workflows/check.yml:28-30, 70-146` | CI toolchains (CI is down) | install dash, busybox, shellcheck | C rows; MSVC `/std:c11` | — |
| 45 | Documented lists: GRAMMAR.md:630, :1134; CODEGEN.md:78-86 (§2.1), :302-306 (§2.3), :324-331 (§2.4), the §2.2 table; CLI.md:253, :267, :303; API.md:1993, :2017; SPEC.md:119 (already stale: `go, cpp, ts, json, view`), :1493-1500; README map; CLAUDE.md "What this project is" | the target lists | all | all | §2.2 C data column |

Checked and touched by none of the three releases: `internal/lsp`, `internal/format`, `internal/views`, `internal/gen/view`, `api/vm` and the view model (VIEWMODEL.md §3.2 "Targets" is unrelated), `canon graph`, `lock` and `canon.lock`, `editors/vscode`, and `canon.outputs` (text emits only, DECISIONS 326).

### 1.2 Frozen contracts and §4's review rule

IMPLEMENTATION-PLAN §4 (l.160): "A change after M0 needs a pull request from the owner, approved by the owner of every consuming package (the 'Consumes' column of §3)."

In practice, as ADR-0028 §4's "Frozen contracts" did for `TargetBin`: the ADR names the change as additive, IMPLEMENTATION-PLAN §4.5 gains a line ending "(§4 review rule)", and the spec-reviewer checks it.

**0.5.1**
- **§4.5:** `TargetSh`, `TargetEnv`, and P1's typed options on `Emit`. Reviewed by IR plus GO, CPP, TS, VM and API.
- **`api`:** the new constants and B1b's list. Reviewed by API.

**0.5.2**
- **§4.5:** `TargetC`.
  - A C prefix field on `Emit`. Do not reuse `Namespace`: its E8002 and E8009 rules are C++'s.
  - `C NameOptions` only if `@c(name:)` exists.
  - Exported C plan names, as the C++ plan's were (§4.5 l.645-666).
- **§4.1:** only the annotation catalogue, if `@c` exists.
- **`api`:** `TargetC`.
- **IMPLEMENTATION-PLAN §3:** new rows for `gen/c/runtime` and `gen/c`.
  - `gen/c/runtime` (package `cruntime`) sits above `ir`, as `gen/cpp/runtime` does (DECISIONS 389).
  - `gen/c` consumes `ir` and `gen/c/runtime`; it adds `binwire` in 0.5.3, and `conform` only if C translates functions.

**0.5.3**
- **§4.9 `binwire.Plan`:** consumed unchanged by default.
- **`binwire.Verdict` modes** (`verdict.go:10`): unchanged if C validates whole files.
- **DECISIONS 618 (D-BINRUNTIME):** R1, R3, R5 and R8 amended for C, as D-CPPBINREAD amended R3, R5 and R6 for C++.

`api/canon.go` is untouched by all three releases. No third-party Go dependency: shells, shellcheck, gcc and clang are test toolchains. Each gets a row in IMPLEMENTATION-PLAN §7.8 and §11, as libFuzzer and TypeScript have.

## 2. Spec impact per release

Ownership of diagnostic codes:
- CODEGEN owns E80xx, E81xx (except E8102 and E8150-E8153, which are WIRE's), E82xx, E83xx and W80xx.
- E8154 belongs to `binwire` (BINARY.md); E8155 to `build`.
- Free codes today: E8006, E8016, E8018, E8024, E8030+, E8105, E8110+, E8156+, E8203+, E8305+.
- Prefer variants of existing codes (E8019 kinds with their ways out, E8005/E8011 with the new target, E8009 option variants), as ADR-0028 did with `E8019 bin` and `E8009 binFile`.

### 2.1 0.5.1 (`sh`, `env`)

- **WIRE.md:** new §8.7 `emit sh` and §8.8 `emit env`, beside §8.6 `emit bin`. Use a new `spec/SHELL.md` instead only if P1's text passes about 150 lines.
- **CODEGEN.md:** §2.1 rows; §2.3 files; §2.4 the marker `# GENERATED by canon from <dir>/. DO NOT EDIT.`; §9 floors (bash, dash, busybox ash, node).
- **GRAMMAR.md:** l.630 and l.1134.
- **ERRORS.md:**
  - E8019 `sh` and `env` variants, with §1.4 kind and way rows (a NUL in a string, shapes that cannot flatten);
  - E8009 variants for the out form and options;
  - E8005 with target `sh`/`env`;
  - an E1019 ending variant if an ending is required.
- **CLI.md:** §3.4 `--target` list and the report order.
- **API.md:** B1b and the `Targets` comment; E34/L5.
- **SPEC.md:** l.119 (also fixing the stale list) and §14's rows.
- **IMPLEMENTATION-PLAN:**
  - §3 rows `gen/shell` (IR role) and `testkit/sh`; §5.1's IR row;
  - §7.1 a "Shell goldens" bullet;
  - §7.7 the fuzz targets; §7.8 and §11 the test toolchains; §12.4's table row.
- **README and CLAUDE.md:** the map row and the "What this project is" sentence.

DECISIONS items, by meaning:
- **D-SHEMIT:** `emit sh` writes a file a shell can source.
- **D-ENVEMIT:** the `.env` dialect `emit env` writes.
- **D-SHNAMES:** how a value's path becomes a variable name; collisions are found in stage E.
- **D-SHFORMS:** which values have a shell form; each refusal names its way out (DECISIONS 305).
- **D-SHQUOTE:** quoting; every string round-trips byte for byte in every required shell.
- **D-SHOWN:** ownership by `#` marker; the dot-named output; strays.
- **D-SHTESTS:** outputs sourced in bash, dash and busybox ash, `.env` parsed by node's `util.parseEnv`, all compared with `emit json`; `CANON_REQUIRE_SH`.
- **D-TARGETLANG:** a new emit target is additive, so the language stays `canon: "0.2"` (applies 422, 452 and D-BINLANG/617; one item serving all three releases).
- **D-POINTREL:** what a point release may change and must pass (§3.5).

### 2.2 0.5.2 (C)

- **CODEGEN.md:**
  - §1.1; §2.1 row `c`; §2.2 a C column; §2.3 files (`<last>.gen.h`, `<last>.gen.c`, and a runtime header whose name is not `canon_runtime.h`); §2.4; §2.8.
  - §3 naming: C keywords, reserved names, and the C library list already at l.117-203.
  - §4 and §5 C columns and rows.
  - A new §8a "C", inserted without renumbering as §7.5a was; §9 floors; §10; §12.
- **ERRORS.md:** E8019 `unbuilt` for C data and embedded; E8019 `mode` kinds for C; E8005/E8011 with target `c`; E8009 `prefix*`; E8002 `prefix`; E8004 rows; §1.6 only if the C runtime signals codes.
- **GRAMMAR.md:** l.630, l.1134, and §8 `@c` if it exists.
- **CONFORMANCE.md:** one refusal sentence, or C columns if C translates functions.
- **CLI.md, API.md, SPEC.md, README, CLAUDE.md:** as in 0.5.1.
- **IMPLEMENTATION-PLAN:** §3 rows `gen/c`, `gen/c/runtime`, `testkit/cc`; §5.1 a C role row; §7.1 C program tests; §7.6 the memory gate; §7.7; §7.8 C toolchains; §9 a C runtime row; §12.4.
- **DOCTRINE §7:** the C runtime version (Louis's call).

DECISIONS items:
- **D-CEMIT:** `emit c` in baked and types; data and embedded `unbuilt` (amends 320).
- **D-CNAMES:** prefix, escaping, reserved names, collisions in one program's single namespace.
- **D-CLAYOUT:** the least-memory layout (P2).
- **D-CTYPES:** the mapping (P3).
- **D-CRT:** the C runtime file, its guard and stamp.
- **D-CNOALLOC:** baked and types C allocate nothing and keep no mutable global state; proven at link time with `--wrap`.
- **D-CMEMGATE:** the memory bound is a release gate, like D-BINBENCH (642).
- **D-CFNS:** export functions in C (precomputed and lookups; translated ones refused). Replaced by **D-CTRANSLATE** if C translates them.
- **D-CTOOLCHAIN:** floors, test flags, `CANON_REQUIRE_CC`.
- **D-REALC:** a release compiles the real project's C (extends 394).
- **D-CDEFINES**, if P3 wants it.

### 2.3 0.5.3 (C data)

- **CODEGEN.md:** §8a's reader subsection; §2.2 and §2.3; §5.9 addresses.
- **BINARY.md:** §6.4 (C's verdict mode) and §6.3 (the held set, after DECISIONS 689).
- **CONFORMANCE.md:** five readers in the differential instead of four.
- **ERRORS.md:** E8154 C-only variants if any (as TypeScript has `headShort` and `wholeFile`); remove the `unbuilt` row for C data.
- **IMPLEMENTATION-PLAN:** §3 (`gen/c` consumes `binwire`); §7.6 and §7.7.
- **API.md:** E34/L5 lists `c`.

DECISIONS items:
- **D-CBINREAD:** C reads binary over the caller's bytes, checked whole at open, decoded lazily, with no allocation (amends 618's R1, R3, R5, R8).
- **D-CBINVERDICT:** C's verdict equals `binwire.Verdict` in Whole mode (extends 634).
- **D-BINDIFF5:** the differential gates five readers (amends 638).
- **D-CBINBENCH:** C bounds in the binary bench, with B4 at zero allocations (extends 642).
- **D-REALCBIN:** C reads every real file (extends 643).
- **D-CRTBIN:** the C binary runtime file and its stamp.
- **D-CEMBED**, optional.

### 2.4 Numbering

ADR-0028 §0: "If one is taken when the run starts, shift every number of this ADR by the same offset and log it." And: "the spec sync writes the number, never the tag."

`main` is at 688, 689 is BIN-HELDCHAIN's, and the v0.5.0 run is still taking numbers. Each release's ADR should keep D-tags only, and its S1 numbers them at that run's start, after the then-last item: 0.5.1's first, 0.5.2's at its own start, then 0.5.3's.

## 3. Gates

### 3.1 What `make check` gains

**0.5.1**
- `CANON_REQUIRE_SH=1`.
- `testkit/sh` sources each sh/env golden under `env -i` in bash, dash and busybox ash with `set -eu`, parses `.env` with node `util.parseEnv`, and compares the values with `emit json`'s.
- shellcheck runs at a pinned level on every sh golden.
- Cost: shell runs take 3-10 ms each and shellcheck 0.1-0.5 s per file, so under 30 s in all.

**0.5.2**
- `CANON_REQUIRE_CC=1`.
- `testkit/cc` compiles every C golden and test program with gcc and clang:
  - hosted at `-std=<floor> -Wall -Wextra -Wpedantic -Werror -O1`;
  - a run at `-O2 -fsanitize=address,undefined`;
  - a freestanding 32-bit `-Os` build read with `size`.
- `malloc` is wrapped to abort.
- **Probe:** a 5,000-row constant table compiled in 0.12 s (gcc 15, 33 MB) and 0.13 s (clang 21, 106 MB) at `-O1`. The small `pipeline.gen.cpp` golden took 1.35-1.64 s (142 MB), at load about 15. For reference, ADR-0028 §13.4 measured a C++ unit at 2.05-2.44 s, with the header alone 0.16-0.21 s.
- Even at a quarter of `gen/cpp`'s 2,158 compiler invocations times 6 builds: about 3,000 compiles at 0.15-0.3 CPU-s, so 8-15 CPU-minutes and 2-4 min of wall time on 4 slots.
- These tests run in `internal/gen/c`'s own test binary, beside `internal/ir`. If only the address pins go in `ir`, `ir`'s 10:34 still sets the gate's length.

**0.5.3**
- The C drivers run over every data package's files, the hostile sets, the mutants and the vectors' verdict file.
- `TestBinaryVerdicts` gains a C row.
- Cost: +2-4 min of CPU.

**Precedent for missing tools.** `internal/testkit/cxx/cxx.go:58-64` skips a test when the toolchain is missing and fails it under `CANON_REQUIRE_CXX`. A missing optional row (libc++) skips only that row. `make fuzz-reader` fails where libFuzzer is missing, while the bare test skips. Recommendation:
- `CANON_REQUIRE_SH` requires bash, dash, node (node is already required by `CANON_REQUIRE_TS`) and shellcheck (0.11.0 here; present on Ubuntu runners). busybox is an optional row. Pin shellcheck's level and checks, and log its version.
- `CANON_REQUIRE_CC` requires gcc and clang.
- Freestanding 32-bit rows need only clang. **Probe:** `clang --target=arm-none-eabi`, `i686-linux-gnu` and `riscv32-unknown-elf` with `-ffreestanding` compile a C file that uses only `<stdint.h>`; `<string.h>` is missing for arm-none-eabi; `gcc -m32` has no 32-bit headers on this machine.
  - **Requirement for P2/P3:** generated C uses freestanding headers only.
- Both share `cxx.Hold()`'s slots, so C and C++ compiles in one test binary never exceed 4.

### 3.2 Fuzz targets

`.claude/rules/go.md` §5 asks for fuzz targets "for every parser and printer you add".

- **0.5.1:** `FuzzShQuote` and `FuzzEnvQuote`.
  - Any UTF-8 string (NUL refused) is written, then read back by dash, bash and node, byte for byte.
  - Use a Go reference reader of the quoting subset, with every Nth input checked through a real shell.
  - Run at `-parallel 4`.
- **0.5.2:** `FuzzCStringLiteral` and `FuzzCIdent`.
  - The literal fuzz covers `\x` hex-escape continuation, trigraphs under ISO `-std=`, UTF-8 and NUL, with a sampled compile-and-run oracle.
  - The identifier fuzz checks that escaping is injective and never yields a keyword or reserved name.
- **0.5.3:** `make fuzz-c-reader`.
  - libFuzzer with ASan and UBSan and the differential judge, like `fuzz-reader` and `fuzz-bin-reader`.
  - Its corpus is replayed in `make fuzz-binary`'s five-way differential.

Release cost: phase A grows by about 6 min in 0.5.1 and in 0.5.2. In 0.5.3, phase B gains 10 min of `fuzz-c-reader` and about 25% more `fuzz-binary` (about 45 min today). If C translates functions, `fuzz-formulas` gains a fourth target: about +33% of 55 min per seed, times three seeds, about 55 more minutes per release.

### 3.3 Real-data gate (DECISIONS 394, 643)

Sovereign has no `sh`, `env` or `c` emit, so each release patches some in, as `BIN_PATCH` does for binary (643):
- **0.5.1:** `realdata-compile.sh` gains `sh` and `env` kinds (`bash -n`, `dash -n`, shellcheck, source and compare with `emit json`). An `RD_PATCH` adds the emits to real packages; the 60 s and 1.5 GB limits apply.
- **0.5.2:** a `c` kind at consumer flags: `clang -O3 -g -std=<floor> -Wall -Wextra -Werror -c`, as the C++ kind does at `realdata-compile.sh:76`.
  - A `C_PATCH` adds `emit c` to `items`, the id tables and `text.client`.
  - The object sizes go into the reply (D-REALC).
- **0.5.3:** `realdata-binary` gains the C reader: every row of every real file, 100 mutants per file with C's verdict equal to `Verdict`, and the C bench ratios per value.

### 3.4 Bench

**0.5.2:** `make bench-c-mem`, a release gate. It measures object sizes at `-Os` on x86-64 and on a 32-bit freestanding target, at 1×, 10× and 100× of the bench table.
- The bound is P2's ratio against the packed lower bound (minimal bit widths plus string bytes).
- `.data` and `.bss` must be 0, with 0 allocations.
- **Probe for P2:**
  - a 5,000-row table with two `const char*` per row put 200,000 bytes in `data`: relocated pointers (`gcc` defaults to PIE) on x86-64, and also on i686;
  - on arm-none-eabi it put 0 there;
  - only a pointer-free layout, with offsets into one string pool, keeps `data` at 0.

**0.5.3:** `bench-binary` gains C rows with the B1-B8 analogues; B4 is 0 allocations.

### 3.5 What a point release must pass (D-POINTREL)

**Quotes:**
- IMPLEMENTATION-PLAN §9: "compiler | semver `0.x.y` | ... A new language minor is a new compiler minor."
- API.md §1.2: "Until compiler 1.0 the API may change in any minor release."
- DECISIONS 344 shows how this is read: a break "ships in 0.1.6 although API.md §1.2 promises breaks in minor releases only", with its justification.

**Precedent:** no text forbids features in a patch release, and v0.1.11, v0.1.12 and v0.1.13 were feature point releases (`meta/releases.md`). A new target was E8003 before, so it is additive (D-BINLANG's argument, ADR-0028 §4.7 and §14.1). **So these three releases are consistent with the written promise.**

Proposed D-POINTREL:
1. No language, format or API break.
2. **Every existing target's output is byte-identical**: the dry run expects 0 changed lines; a fix that moves an output is named in the reply.
3. Every gate written as "every release" applies:
   - `make check`, with `CANON_REQUIRE_WATCH`, `_CXX`, `_TS`, `_SH` and `_CC`;
   - phase A;
   - phase B: `progen-nightly`; `fuzz-formulas` on three seeds (546); `fuzz-reader`; `fuzz-binary` (638); `fma-scan`;
   - phase C: the bench A/B runs, `bench-conform`, `bench-binary` (642), and `bench-c-mem` from 0.5.2 on;
   - phase X;
   - `realdata-compile` (394) and `realdata-binary` (643);
   - then tag, dist and reply.
   - The clean path is about 10 h 35 (ADR-0028 §16); v0.4's release took 13 h 15.
4. Ruled out: a lighter list for point releases. It would contradict 546, 638, 642 and 643, and DECISIONS 25.

## 4. Unit lists

S0 (copy the gate scripts to `/var/tmp/canon-v05N/`, gate b00), S1 (spec sync) and S2 (ERRORS.md and diaggen) are outside the counts, as are the release steps. Tiers follow ADR-0028 §0 addition 6 and `orchestration.md`. "LG" is a landing group. Units sharing a package are serial in that package's queue.

### 4.1 0.5.1

| Unit | Package | Tier and why | After (wave) | Size | Acceptance |
|---|---|---|---|---|---|
| ROOM-IR-051 | `internal/ir` (489/500 today) | sonnet: rule-4 moves | S2 (W1) | S | room made, no golden moves; recount after TIDY/CLEANUP and drop the unit if not needed |
| TESTKIT-SH | `internal/testkit/sh` (new) | sonnet: harness | S1 (W1) | S | finds the tools; `CANON_REQUIRE_SH` gate; `Source` and `ParseEnv`; no SKIP here |
| GATE-SH | `Makefile`, CI | sonnet | TESTKIT-SH (W2) | XS | `check` exports the switch; CI installs dash, busybox, shellcheck |
| PROJECT-SHTARGET | `internal/project` | sonnet | S2 (W1), LG-SHTARGET | XS | `out_templates` rows |
| CHECK-SHEMIT | `internal/check` | opus: check semantics | PROJECT-SHTARGET (W1), LG | M | `emitSpecs`, out forms, E8009 variants; `TestTemplateTargetsMatchEmitTargets` |
| IR-SHEMIT | `internal/ir` (queue E) | opus: stage E, frozen IR | CHECK-SHEMIT, ROOM-IR-051 (W2), LG | L | targets; shell-form refusals with ways out; name plan and its E8005; `TestEveryEmitJudged` |
| GEN-SHELL | `internal/gen/shell` (new) | opus: quoting is what the shell reads | IR-SHEMIT, TESTKIT-SH (W3) | M | `Generate` and `Paths` for both; marker; goldens; both fuzz targets clean for 3 min |
| BUILD-SHOWN | `internal/build` | sonnet, opus review (as BUILD-BINOWN) | GEN-SHELL (W4) | M | rows; `#` marker; the `.env` dot-name decision; E8001, E8029, E8152 txtars |
| API-SHTARGET | `api` | sonnet | IR-SHEMIT (W3) | XS | constants; `TestBuildTargetSh` |
| CLI-SHTARGET | `internal/cli` | sonnet | API-SHTARGET, BUILD-SHOWN (W5) | S | `--target`, report order, goldens, `emit.md` lines |
| EDIT-SHEMIT | `internal/edit` | opus: edit semantics | CHECK-SHEMIT (W2) | XS | E34/L5 cover sh/env |
| GOLDEN-SHRUN | `internal/testkit/golden` | sonnet: tests only | GEN-SHELL, BUILD-SHOWN (W5) | M | `TestShellRoundTrip`, `TestShellGoldensLint` |
| PROGEN-SH | `internal/testkit/progen` | sonnet | IR-SHEMIT, BUILD-SHOWN (W5) | S | operators or `gaps.txt` lines; `TestCoverage` |
| EX-SHELL | `examples/features/shell` | sonnet | GOLDEN-SHRUN, CLI-SHTARGET (W6) | S | the example, its MANIFEST and goldens |
| REALDATA-SH | tools, `Makefile` | sonnet | GOLDEN-SHRUN (W6) | S | `sh`/`env` kinds pass on the day's Resource with `RD_PATCH` |
| GUIDE-SHELL | guide | sonnet | EX-SHELL (W7) | S | topic, index, errors, `changes.md` "What 0.5.1 changes" |
| CLEANUP-051 | as found | sonnet, opus review | all (W8) | S | no golden moves |

17 units: 4 opus, 13 sonnet. Landing group LG-SHTARGET is {PROJECT, CHECK, IR}. Critical path, 9 units deep: CHECK, IR, GEN-SHELL, BUILD, GOLDEN, EX, GUIDE, CLEANUP after S1.

### 4.2 0.5.2

| Unit | Package | Tier | After (wave) | Size | Acceptance |
|---|---|---|---|---|---|
| ROOM-IR-052 | `ir` | sonnet | S2 (W1) | S | room made; or nothing, if the C literal tables live in `gen/c/runtime` (recommended) |
| ROOM-CHECK-052 | `check` (458/500) | sonnet | S2 (W1) | XS | only if the count needs it |
| SYNTAX-CANN | `syntax` (490/500) | sonnet | S2 (W1) | XS | only if `@c` exists |
| CRT | `gen/c/runtime` (new) | opus: bounds and search | S1 (W1) | M | header text with a distinct name, guard, stamp, identifier set, keyword tables; compiles in every row; no allocation |
| DIAG-CRT | `diag/catalog` | sonnet | CRT (W2) | XS | the regexes match C signalling names; a planted bad pair fails `diag-check` |
| TESTKIT-CC | `testkit/cc` (new) | sonnet | S1 (W1) | S | compiler rows, `cxx.Hold()`, `CANON_REQUIRE_CC`, `Size`, `NoAlloc` |
| GATE-CC | `Makefile`, CI | sonnet | TESTKIT-CC (W2) | XS | switch exported; CI rows; MSVC "not run" |
| PROJECT-CTARGET | `project` | sonnet | S2 (W1), LG-CTARGET | XS | template row |
| CHECK-CEMIT | `check` | opus | PROJECT-CTARGET (W2), LG | M | `emitSpecs`; prefix validation (identifier, reserved, the C library list); E8002 `prefix`; E2111 |
| IR-CEMIT | `ir` (queue E) | opus | CHECK-CEMIT (W3), LG | M | `TargetC`; rules; `unbuiltAlt`; E8004; includes; refusal of translated functions |
| IR-CPLAN | `ir` (queue E) | opus | IR-CEMIT, CRT (W4) | L | C names for every type construct; E8005/E8011 with true ways out; program-wide collisions |
| IR-CPLAN-DATA | `ir` (queue E) | opus | IR-CPLAN (W5) | M | names of values, accessors, finders, lookups, holders; exported plan names (§4 review rule) |
| GEN-C-TYPES | `gen/c` (new) | opus | IR-CPLAN, CRT, TESTKIT-CC (W5) | L | types mode per P2 and P3; compiles in every row |
| GEN-C-BAKED | `gen/c` | opus | GEN-C-TYPES, IR-CPLAN-DATA (W6) | L | data in `.rodata`; finders (D-CODEINDEX); `.data`/`.bss` 0; 0 allocations; bulk data compiles under 1.5 GB at `-O3 -g` (C twin of DECISIONS 392) |
| GEN-C-FOREIGN | `gen/c` | opus | GEN-C-BAKED (W7) | M | values and refs across packages (§2.8, §5.8) |
| GEN-C-FNS | `gen/c` | opus | GEN-C-FOREIGN (W8) | M | precomputed results and lookups; translated functions refused with E8019 |
| QA-CADDR | `ir` (address-test queue) | sonnet | GEN-C-BAKED (W7) | S | DECISIONS 401 pinned for C |
| API-CTARGET | `api` | sonnet | IR-CEMIT (W4) | XS | `TargetC` |
| CLI-CTARGET | `cli` | sonnet | API-CTARGET (W5) | S | `--target c`, goldens |
| FUZZ-CTEXT | `gen/c` tests | sonnet, opus review | GEN-C-FNS (W9) | S | both fuzz targets clean for 3 min |
| GOLDEN-CRUN | `testkit/golden` | sonnet | GEN-C-FNS, CLI-CTARGET (W9) | M | `TestExamplesCCompile`, `TestExamplesCValues` |
| BENCH-CMEM | `benchkit`, `Makefile` | sonnet, opus review | GOLDEN-CRUN (W10) | M | `bench-c-mem` exits 1 on a missed bound |
| PROGEN-C | `progen` | sonnet | GEN-C-FNS (W9) | M | coverage lines; sampled "generated C compiles" |
| EX-C | `examples/features/c` (+ `c` emits on one existing example) | sonnet | GOLDEN-CRUN (W10) | M | two packages, coded table, refs, MANIFEST |
| REALDATA-C | tools | sonnet | GOLDEN-CRUN (W10) | S | `c` kind passes with `C_PATCH`; size table |
| GUIDE-C | guide | sonnet | EX-C (W11) | S | `c.md`, `emit.md`, `changes.md` "What 0.5.2 changes", errors |
| CLEANUP-052 | as found | sonnet, opus review | all (W12) | S | no golden moves |

27 units: 9 opus, 18 sonnet, of which 3 are conditional. Critical path is about 13 units deep: `ir` queue E (one L, two M), then `gen/c` serially (two L, two M), then GOLDEN, BENCH or EX, GUIDE, CLEANUP.

**Optional block, if C translates functions** (D-CTRANSLATE):
- IR-CTRANS (`ir` queue T, opus M).
- CRT-MATH (opus M): checked integer operations, Float32, STDLIB §2.2's own sqrt and pow, bit operations.
- CRT-TEXT (opus L): canonical float text and §9.5 format specs, without allocation.
- GEN-C-PURE (opus L).
- GEN-C-CONF (opus M).
- FMA-C (opus S): GCC ignores `#pragma STDC FP_CONTRACT` and contracts in `gnu*` modes; the C twin of ADR-0027 §3.2.
- GOLDEN-CCONF (sonnet M).
- FUZZ-FORMULAS-C (sonnet M).
- EX-CFORMULAS (sonnet S).

That is 9 more units (6 opus); three of them land on the critical path.

### 4.3 0.5.3

| Unit | Package | Tier | After (wave) | Size | Acceptance |
|---|---|---|---|---|---|
| ROOM-IR-053 | `ir` | sonnet | S2 (W1) | XS | only if the count needs it |
| IR-CBIN | `ir` (queue E) | opus | S2 (W1) | M | data plan names; `unbuilt` row removed; E8153 and E8013 judged for C |
| BINWIRE-CMODE | `binwire` | opus | S2 (W1) | M | only if P5's mode is neither Whole nor TS-lazy |
| CRT-BIN | `gen/c/runtime` | opus: reads hostile bytes | S1 (W1) | L | head checks in §6 order, CRC-32C, varints, UTF-8, key search, chunk directory; 0 allocations; E8154 rendered into caller memory; stamp |
| DIAG-CRTBIN | `diag/catalog` | sonnet | CRT-BIN (W2) | XS | `reBinCall` and the C-only variants |
| GEN-C-BINREAD | `gen/c` | opus | IR-CBIN, CRT-BIN (W2) | L | `Open<V>` over caller bytes; lazy getters; held set; tags; refs; coded ids; refinements; R1-R8 as amended |
| QA-CADDR-BIN | `ir` (address-test queue) | sonnet | GEN-C-BINREAD (W3) | XS | address pin for C data |
| GEN-C-BINDRIVE | `gen/c` | opus | GEN-C-BINREAD (W3) | M | C `DriverSource` equals `Verdict` over every data package's files, hostile sets and mutants; walk allocates nothing |
| BINDIFF-C | `testkit/bindiff` | sonnet, opus review | GEN-C-BINDRIVE (W4) | S | five-reader differential |
| GOLDEN-CBINVERDICT | `testkit/golden` | sonnet | GEN-C-BINDRIVE (W4) | S | C row in `TestBinaryVerdicts` |
| PROGEN-CBIN | `progen` | sonnet | GEN-C-BINDRIVE (W4) | S | `TestBinReaders` includes C |
| FUZZ-C-READER | `Makefile`, harness | sonnet, opus review | BINDIFF-C (W5) | M | `fuzz-c-reader`, and C in `fuzz-binary` |
| BENCH-CBIN | `benchkit` | sonnet | GEN-C-BINDRIVE (W5) | M | C rows; exits 1 on a missed bound |
| EDIT-CEMIT | `edit` | opus | IR-CBIN (W2) | XS | `codeTargets` includes `c`; E34/L5 |
| EX-CBIN | examples | sonnet | GOLDEN-CBINVERDICT (W5) | S | C data copies; program tests |
| REALDATA-CBIN | `Makefile`, tools | sonnet | BENCH-CBIN (W6) | S | C over `BIN_PATCH` with `C_PATCH` |
| GUIDE-CBIN | guide | sonnet | EX-CBIN (W6) | S | `binary.md` C section, `changes.md` "What 0.5.3 changes" |
| CLEANUP-053 | as found | sonnet, opus review | after S4-053 (W8) | S | no golden moves |

18 units: 6 opus, 12 sonnet, of which 2 are conditional. S4-053 sits outside the count as a hard barrier before CLEANUP-053 (ADR-0028 §0 addition 5): `fuzz-binary` with C, `fuzz-c-reader`, and a light dry run.

Optional: GEN-C-EMBED (opus S). The default is that C `embedded` stays `unbuilt`, as Go's and C++'s do (R8). Critical path is about 8 units deep.

### 4.4 Totals and estimate

| Release | Planned | Opus | Sonnet | Expected to run (+35-45%) |
|---|---|---|---|---|
| 0.5.1 | 17 | 4 | 13 | 23-25 |
| 0.5.2 | 27 (36 with C translation) | 9 (15) | 18 (21) | 36-39 (49-52) |
| 0.5.3 | 18 | 6 | 12 | 24-26 |
| **All** | **62** (71) | **19** (25) | **43** (46) | **83-90** (96-103) |

**Calibration, quoted:**
- v0.4 (ADR-0028 §15.6): "planned 105 units ... took 16 calendar days and about 103 active hours, with 149 units". Also: "median unit 2.7 h"; "L opus units 6-10 h"; "94 gate logs, median about 32 minutes loaded"; "10 of about 13 sonnet generator-semantics units failed twice".
- The v0.5 estimate (start prompt l.96-100): "104 units planned ... expect about +40 ... About 120-150 active hours ... then the release, about 10.5 h".
- v0.5 so far (status file, 12-14 19:20): "92 of 104, 28 added" (+30%); gates b00-b62.
  - About 60 h of active time, from first to last commit per day; a lower bound, not a `status.sh` measure.
  - That is about 2 run units per active hour (v0.4: 1.45).
- The TypeScript target's T1 (`b15485d0`): seven review rounds, then 17, 5 and 28 follow-up `gen/ts` commits in the next three releases.

**Hours.** Each estimate takes the larger of two methods: run units divided by 1.4-2.0 units per hour, or the critical path (M opus 3-5 h, L opus 6-10 h, S about 2 h).

| Release | By pace | By critical path | Release steps | Estimate |
|---|---|---|---|---|
| 0.5.1 | 12-18 h | 24-30 h | 10.5 h | 35-40 h |
| 0.5.2 | 18-28 h | 48-70 h | 11 h | 60-80 h (75-105 h with C translation) |
| 0.5.3 | 12-19 h | 33-50 h | 11 h | 45-60 h |
| **All** | | | | **about 140-180 h** (155-205 h with C translation), about v0.5's size |

## 5. Sequencing against the running v0.5.0

Nothing in these releases starts before the v0.5.0 tag. Until then the run owns `main`, the gate worktree, the heavy slots and the DECISIONS numbers, and TIDY-V05 and CLEANUP still touch every package these releases need. The ADRs can be written now.

The releases then run strictly in order. 0.5.1 and 0.5.2 share `check`, `ir` queue E, `build`, `api` and `cli`; 0.5.3 builds on 0.5.2's `gen/c`.

**Re-check after the tag:**
- **DECISIONS numbering:** main is at 688 and 689 is BIN-HELDCHAIN's; the run is still taking numbers.
- **TIDY-V05 and CLEANUP:**
  - recount every `constants.go` and `errors.go`;
  - re-anchor file:line references;
  - CLEANUP's move of the bit-plan walkers into `binwire` or `ir`, and the shared `DriverSource` tables, become 0.5.3's API.
- **BIN-HELDCHAIN** (689; owed 121, 124, 133): defines C's held set.
- **GOLDEN-BINVERDICT, PROGEN-BIN, FUZZ-BIN-READER, BENCH-BINARY, REALDATA-BINARY:** C's rows plug into each harness.
- **EX-BINARY, EX-GUIDE-BINARY and GUIDE's `changes.md`:** 0.5.1 appends its own section; 0.5.3 extends the binary example and guide.
- **S-OWED and FUZZ-OWED:** the final BINARY and CODEGEN text.
- **The v0.5.0 release itself:**
  - the owed list fully ruled, and ADR-0028 §17;
  - the gate scripts in `/var/tmp/canon-v050/` copied and adapted, with `CANON_REQUIRE_SH` and `_CC` added to `common.txt`.

**Independent of what remains of v0.5.0:**
- the sh/env design and generator (it reads `ir` values and `wire`'s canonical text; D-COPYMODE and DATA-LINK are on `main`);
- the C surface in `check` and `ir`;
- C baked and types (coded tables are on `main`: GEN-*-CODED, EXAMPLE-IDS in b61);
- `testkit/sh` and `testkit/cc`.

## 6. Risks and open points (recommendation first, then the alternative)

1. **Translated functions in C.** Every code emit carries every export function (EMT-07), so a refusal excludes any package with a formula from `emit c`.
   - Recommendation: refuse them in 0.5.2 with E8019 and a way out; C formulas come later (0.5.4 or v0.6).
   - Alternative: the optional block (+9 units, +15-25 h, about +55 min per release).
2. **C `types` mode and decoders.** In CODEGEN §2.2, `types` mode has JSON decoders, which C cannot offer without a parser in the runtime.
   - Recommendation (P3's call): C `types` declares types only; the §2.2 cell reads "C: none".
3. **"Lazy, no allocation" against R3/R5.** Adjudication B1 made Go and C++ eager because "a lazy getter would turn a refinement narrowed under an unchanged `$schema` into a failure inside a getter".
   - Recommendation: C checks the whole file at `Open` (Whole mode, so `binwire` needs no new mode and getters never fail), then decodes lazily from the caller's bytes with no allocation. This amends R1, R5 (the container keeps the caller's bytes, as TypeScript's does) and R8.
   - Alternative: per-chunk checks with a caller-provided workspace. Getters can then fail, and `binwire` needs a third mode.
4. **Another package's records in C constant data.** A C static initializer can take another translation unit's address but not copy its object. P2 and P3 must rule. This is the riskiest layout point.
5. **The C runtime file.** Its name must differ from `canon_runtime.h` and it must join `runtimeFiles` (`build/constants.go:147`).
   - Unverified suspicion for the v0.5.0 run (an owed-list line, not a 0.5.x unit): `runtimeFiles` lacks `canon_runtime_bin.h` and `rt/bin.go`, so two packages' C++ data emits sharing one directory may now clash at E8152 (`collide.go:40`).
6. **Markers for sh/env.** `#` is the only comment every shell and `.env` consumer accepts.
   - Today `build` recognises `#` only through `textMarker`; `markerDir` and `markerRuntime` match `//` only (`constants.go:200-201`).
   - A `.env` name is treated as hidden (`stage.go:119-120`, DECISIONS 356).
   - Recommendation: refuse an `env` out whose file name starts with `.` (default `<last>.env`).
   - Alternative: own these files through `canon.outputs`, as text emits are.
7. **The `diag-check` hole.** Signalling calls are found by name (`catalog/constants.go:124-125, 152`). DIAG-CRT and DIAG-CRTBIN close it.
8. **The constants room.** `ir` has 11 lines left, `syntax` 10, `check` 42; `gen/cpp`, `gen/go` and `gen/ts` sit at 499, 499 and 496, which `gen/c` will reach too.
   - Recommendation: apply D-CONSTROOM's rules from `gen/c`'s first unit, and put the C keyword tables in the leaf `gen/c/runtime` (DECISIONS 389).
   - Louis's open §12.20 Q1 (`constants_<concern>.go`) is the only escape once the moves run out: ask it before 0.5.2.
9. **Shell floors.** macOS bash is 3.2; dash is the POSIX reference; busybox ash covers small hosts.
   - `.env` has no standard: prove it against node's `util.parseEnv` (Node 20.12 and later; CI's "20" pin not checked) and, if P1 promises it, against bash `set -a`.
   - Docker compose is present here but not in CI: a manual release check.
10. **Variable names and renames.** Name variables from wire names, so API.md E34 keeps them through a rename (EDIT-SHEMIT). Field names would change them silently.
11. **E8005's ways out.** Its messages say `@{target}(name:)`. Without a `@c` annotation, C needs variants with a true way out (DECISIONS 305).
12. **C floors.**
    - Freestanding headers only, so one clang can size-check 32-bit targets.
    - ISO `-std=c11` turns trigraphs on in GCC, so the printer must escape `?`.
    - MSVC C stays "not verified" while CI is down.
13. **Gate time.** `ir` sets the gate's length (10:34; 674-2,297 s across v0.4's gates). Keep C compile tests out of `ir`, except the address pins.
14. **One ADR or three.** Recommendation: three, one per release, each pointing to ADR-0028's rulebook. D-TARGETLANG and D-POINTREL go in the first.
15. **Already stale:** SPEC.md:119's target list (0.5.1's S1 fixes it) and progen's target words (optional).
16. **v0.6 is not pre-empted.** No encoders, no message frames, no runtime values; the C reader reads only `canon-bin/1` data files.

**Could not verify:**
- P1, P2, P3 and P5's designs (they run in parallel).
- The compile timings: one probe at load 15.
- The hour estimates: they extrapolate, and v0.5's active hours come from commit timestamps.
- The `runtimeFiles` suspicion.
- macOS and Windows shells and compilers, and the CI images.
- Whether Node 20's `parseEnv` exists in the minor CI uses.
- Consumers' GCC contraction defaults; relevant only if C translates functions.

