# Owed list, v0.5.2 run (ADR-0030 §0; ADR-0028 §0 addition 4)

One line per item a builder, reviewer or recon reports as owed, written the same hour, with a unit name or
"out: <reason>". The status file and the reply are generated from this list. The release starts only when no line is
unruled.

| # | Date | From | Item | Ruling |
|---|---|---|---|---|
| 1 | 2026-12-21 | S2 (held back) | ERRORS.md `E8003` `target` list gains `c` | CHECK-CEMIT: **done** in its branch (`a75e1f49`) |
| 2 | 2026-12-21 | S1 review 9, S2 (held back) | ERRORS.md `E1019` `target` list gains `c` | PROJECT-CTARGET: **done** (parked, `3ef52458`) |
| 3 | 2026-12-21 | S2 (held back) | ERRORS.md §1.4 kinds `CTranslatedFn`, `WayCTranslatedFn`, `CInputField`, `WayCInputField` | IR-CEMIT (with `wayOf` rows) |
| 4 | 2026-12-21 | S2 (held back) | ERRORS.md §1.6: `canon_c.h` joins the runtime helper texts, with `E3201` and `E3204`'s pairs | CRT / DIAG-CRT |
| 5 | 2026-12-21 | S2 review round 2 | ERRORS.md §1.4 kind `HeaderName` (a `header` value that is no bare word, `E8009` `kind`, DECISIONS 734) | CHECK-CEMIT: **done** in its branch (`a75e1f49`) |
| 6 | 2026-12-21 | S1 | CODEGEN §8a.2 CL-02 (walk order) and CL-16 (string length) placeholders | **done**: CL-16 (a) (re-ruled after review), CL-02 field-major, DECISIONS 735, CODEGEN written on main |
| 7 | 2026-12-21 | S1 | CODEGEN §8a.10 sample | GEN-C-BAKED regenerates it from ADR-0030 §4.9's source |
| 8 | 2026-12-21 | SYNTAX-CANN | `internal/ir/rules_cppdefines.go` `targetAnnotations = {AnnGo, AnnTS, AnnCpp}` lacks `c` (and `annC` is unexported in `syntax`) | IR-CEMIT: `c` in `targetAnnotations`, E1118 for `@c` with its txtar, granted `annC` → `AnnC` in `internal/syntax` (log 12-21) |
| 9 | 2026-12-21 | LAYOUT-MODEL review (MAJOR 2) | `clayout`'s `heldKeys` stores a ref into another package's table by key where that package's C emit is `baked` (CL-04: by entry position); the reference reader copies the rule | GEN-C-FOREIGN, with a two-package fixture, once IR-CEMIT gives `TargetC`; the reader reads what the layout records |
| 10 | 2026-12-21 | LAYOUT-MODEL review (8) | `clayout` copies `ir`'s `classDeps` and `casesWithFields` (CL-02 defines the graph as `ir`'s `deps`) | IR-CPLAN-DATA exports the class edges and `clayout` uses them; else CLEANUP-052 |
| 11 | 2026-12-21 | LAYOUT-MODEL review (NIT 14) | CT-12's read-back of `testkit/progen`'s programs | PROGEN-C |
| 12 | 2026-12-21 | CHECK-CEMIT | `check`'s `headerInline`, `headerStable`, `defaultCPrefix` (and `syntax`'s `annC`) unexported until a reader exists | IR-CEMIT, granted their export (one line each), so `ir` reads them instead of re-deriving |
| 13 | 2026-12-21 | CHECK-CEMIT review (NIT 1) | `emitc_test.go`'s `checkPackageSource` and `distinctMessages` near-copy `emitshell_test.go`'s `checkShellSource` and `messages` (the latter may undercount a finding expected twice) | CLEANUP-052: one helper each, the distinct-span one kept |
| 14 | 2026-12-21 | CHECK-CEMIT review (gap) | CN-01's reserved shapes omit C17 §7.31's other reserved prefixes (`LC_`, `SIG`/`SIG_`, `FE_`, `PRI`/`SCN`, `atomic_`, `memory_order_`, `cnd_`, `mtx_`, `thrd_`, `tss_`, `TIME_`, `int…_t`) | out of 0.5.2 (ADR-0030's ruled text; under the bug bar); IR-CPLAN reports its E8011 `cReserved` set; v0.6 decides a wider set |
| 15 | 2026-12-21 | LAYOUT-MODEL round 3 | a literal union over a `@json(codes)` enum: C stores the member's wire name as C++'s `unionLit` does, `DumpValue` reads the code; no fixture covers it | **closed**: unreachable, TYPES §13.2 refuses such a union (`E3002`, the base needs a string wire; the reviewer ran `canon check` on it) |
| 16 | 2026-12-21 | LAYOUT-FORMS | `internal/gen/c/layout` has 20 production files, over the observe-only `pkg-size` 15 | CLEANUP-052 (observe-only, not a failure; split only if the audit enforces it) |
| 17 | 2026-12-21 | IR-CEMIT review | DECISIONS 733's C half of E8011's define check (C-only keywords `restrict`, `_Bool`, `_Alignas`…, and `canon_c.h`'s names) for a package with a C emit | IR-CPLAN (it consumes CRT's keyword sets) |
| 18 | 2026-12-21 | IR-CEMIT round 2 | `reportCycle` (`rules_gen_methodcycle.go:172`) names `modeWords[e.Mode]`, empty under a refused mode word ("emit cpp in  mode …"), pre-existing | out: a message's wording (ADR-0028 §0); v0.6, or CLEANUP-052 using IR-CEMIT's `namedMode` if its room allows |
| 19 | 2026-12-21 | LAYOUT-FORMS round 3 | `clayout` exports no accessor for a scalar String result's pool offset (only the test-only `PoolOffset`) | GEN-C-TYPES: a grant to export it in `gen/c/layout` (queue after LAYOUT-FORMS), or the CL-22 record carries it |
| 20 | 2026-12-21 | LAYOUT-FORMS round 3 | a stored fn's value `<fn>Result` collides with a `let` of that name in positions (CN-04) | IR-CPLAN-DATA (positions and their names, E8005 `both`) |
| 21 | 2026-12-21 | CRT | `cruntime`'s `text/c_library.txt` and `Cpp20Keywords` repeat `internal/check`'s `cLibraryNames` and `cppKeywords` word for word | CLEANUP-052: `check` reads `cruntime` (a Consumes entry in IMPLEMENTATION-PLAN §3) |
| 22 | 2026-12-21 | CRT | `cruntime`'s own compile harness (`cc_test.go`), until TESTKIT-CC lands | CLEANUP-052 (or TESTKIT-CC's follow-up): `cruntime`'s tests use `internal/testkit/cc` |
| 23 | 2026-12-21 | CLI-CTARGET review | goldens that flip when the C generator writes files: `internal/cli` `build_target_c.txtar` (a `c:` group, exit 1 under `--check`), `build_target_c_build.txtar` (three `[file …]` blocks, its first line), `build_report_order.txtar` (a `c:` group before `json:`); `api`'s `TestBuildTargetC` exact list | BUILD-CTARGET regenerates them (its brief lists them) |
| 24 | 2026-12-21 | CRT round 2 (NIT) | `cppruntime.Code` swallows the line break ending a `//` comment, so a directive right after a `code // comment` line would enter `cruntime`'s identifier set (stricter); nothing pins "no directive name in `Identifiers()`" | CLEANUP-052: pin it in `TestIdentifiersOfText` or the Example |
| 25 | 2026-12-21 | GATE-CC review | `cruntime`'s provisional harness (`cc_test.go`) would run on check-windows (Mingw gcc, COFF objects) where `readelf` fails, turning the job red | with owed 22: CRT's tests move to `testkit/cc` (which skips non-ELF hosts) before the release's CI run |
| 26 | 2026-12-21 | GATE-CC review (gap) | GOLDEN-CRUN's `TestCValues` compares C with the C++ `baked` oracle; check-macos requires CXX but cannot serve C (718's "installs and requires every one") | GOLDEN-CRUN: the C side skips, logged, without `CANON_REQUIRE_CC`; its brief says so |
| 27 | 2026-12-21 | GATE-CC review (NIT) | check-macos sets no `CANON_REQUIRE_SHELL` and has no shell report step, though 718 says the shells are proven on Linux and macOS (pre-existing, 0.5.1) | out of 0.5.2's units: CI is down; recorded for the next CI unit |
| 28 | 2026-12-21 | GATE-CC round 3 (NIT) | on a non-Linux host `TestReportDroppedRows` prints "compiler not found" for every C row (findOn returns an empty Toolchain); the first line names the host correctly | CLEANUP-052: per-row "not run: host is not linux" |
| 29 | 2026-12-21 | IR-CPLAN (gap 1) | `ExportFn` (`fn.go`, queue T) has no `C NameOptions`: `@c(name:)` on a fn is read nowhere; function names `pfx_<Fn>` are not planned | IR-CPLAN-DATA, granted `fn.go`'s field and its reading (queue T is idle) |
| 30 | 2026-12-21 | IR-CPLAN (gaps 2-4) | view member words, CN-06's escape for members and parameters, `E8011` `written` for c (DECISIONS 742) | IR-CPLAN-DATA (views and accessors are its acceptance) |
| 31 | 2026-12-21 | IR-CPLAN | `internal/ir/constants.go` at 499 lines after IR-CPLAN: IR-CPLAN-DATA has no room | a ROOM-IR-2 step (sonnet) before IR-CPLAN-DATA (D-CONSTROOM rule 5) |
| 32 | 2026-12-21 | IR-CPLAN | `ir`'s `cPrefixForm` re-derives `check`'s CN-01 rule | CLEANUP-052: `check` exports its form and `ir` reads it |
| 33 | 2026-12-21 | DIAG-CRT review (NITs) | the `canon_c_signal` pattern accepts only a bare identifier as the first argument (`&ev`, `ctx->ev`, `0` go unchecked); the test copies `checkRuntimeText`'s loop | CLEANUP-052: widen to any first argument; assert through the real path |
