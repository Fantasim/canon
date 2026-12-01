# Plan — compiler v0.1 (M0–M7)

The order of work, condensed from [spec/IMPLEMENTATION-PLAN.md](../spec/IMPLEMENTATION-PLAN.md)
§5–§7, which stays the authority (owners §5.1, phases §5.2, acceptance §6). Owners are the
plan's agent roles; each step names the package(s) it owns. Tick a box only when its acceptance
passes and `make check` is green. **Every milestone also requires** `make check` green, the
`maprange` analyzer clean, `go test -race ./...` green, the determinism job green (§7.5), and
every new diagnostic code tested (§7.2). Never start a step whose gate is not met: record the
block in [state.md](state.md).

**Gate for M0:** the spec-phase consistency pass is closed and v0.1 locked (its outcome: ACCEPTED-CHOICES, DECISIONS 21–24).

## M0 — Contracts

- [x] **M0.1 Audit rules first** (QA, `tools/audit`; addendum, DECISIONS 26–27):
  `diag-message-inline` (enforce), `diag-code-untested` (ratchet), `ignore-count` ratcheted,
  thresholds moved to `tools/audit/thresholds.tsv`. Accept: rules.md in sync, the tool gates
  itself, `make check` green.
- [x] **M0.2 Module skeleton** (QA): every package of §3 with `doc.go`, an Example test,
  `constants.go`/`errors.go` where needed; `internal/testkit/deps_test.go` enforcing §3's
  dependency rule. Accept: `go list -deps` matches the allowed graph.
- [x] **M0.3 Registry** (QA, `internal/diag`): `codes.go` generated from `spec/ERRORS.md`,
  diff-checked by `make check`. Accept: ERRORS.md regenerated from the registry is unchanged.
- [x] **M0.4 The eight frozen contracts** (§4), as compiling Go, each approved by its consumers:
  `source.go` + `ast.go` (SYN), `types.go` and `check/info.go` (TYP), `value.go` and
  `eval/host.go` (EVL), `diag.go` (QA), `ir.go` (IR), `edit/path.go` (API); lock format types
  (VER), `project` schema types (LOD).
- [x] **M0.5 API split** (API, `api/`): `api/canon.go` split by concern per §12.4, no API change.
- [x] **M0.6 Harness** (QA, `internal/testkit`): golden harness skeleton running one trivial
  golden; fixture extractor `fixturegen`; CI skeleton running `make check`.

## M1 — v0: `taxonomy.canon` to baked Go and JSON

- [x] Parser for every example, AST goldens (SYN, `syntax`). Accept: no `E11xx`, dumps equal
  `internal/syntax/testdata/ast/`.
- [x] Resolver + checker (TYP, `check`); evaluator + stdlib subset (EVL, `eval`); verify, lock,
  rules (VER); `project`, `wire` encode (LOD); `ir`, `gen/json`, `build` (IR); `gen/go` baked
  (GO); `cli` check/build/version/init/new (API); `goldens-check` wired in the Makefile (QA).
- [x] Accept (§6 M1): `canon check teamboard` prints its `findings.txt`; `canon build teamboard
  sovcommon...` equals the goldens and a new `expected/MANIFEST`; generated Go builds on the current
  Go (DECISIONS 205); `canon.lock` equals its golden, `E6001` on delete/rename, retire passes;
  the sovcommon `teamboard` integration is deferred by Louis until a full release after M7 (log-2026-09-24).

## M1.5 — Generated-program testing (QA, DECISIONS 200)

- [ ] `internal/testkit` program generator (grammar- and type-directed, seeded, shrinking) and
  the four nightly suites: rule mutation (every ERRORS.md rule), grammar + token mutation,
  well-typed programs (check ⇒ build ⇒ Go compiles ⇒ equals the evaluator), metamorphic.
  Accept: every rule has a mutation operator; one nightly run clean under a 3 GB cap; each
  counterexample kept as a txtar. Budget ~3k lines. Pulled forward, runs beside M2 (206).
  Its suites clean + conformance green = the gate before any consumer integration.
  **Foundation committed** (f498713, 2026-09-24): generator, shrinker, the rule-mutation and
  grammar/corruption suites; 73 open counterexamples (see [state.md](state.md)). Not ticked:
  the counterexamples must be fixed by their owners and the second wave (type-directed,
  metamorphic) built before this box ticks.

## M2 — Pipeline: data mode for Go and C++

- [x] First step: regenerate `examples/pipeline/expected/` (GEN-01); the orchestrator reviews the
  diff and continues, the diff is listed in `meta/handoff/` for Louis (DECISIONS 190). Done
  5cb14f2 ([handoff/2026-09-24-GEN-01-pipeline-diff.md](handoff/2026-09-24-GEN-01-pipeline-diff.md)).
- [x] `jsonsrc` (SYN), `wire` decode + `load.dir` (LOD), `conform` (EVL), fingerprint + reload IR
  (IR), data mode + stores + conformance (GO, CPP), `cli test` (API). All landed 2026-09-24
  (see [state.md](state.md) "What exists").
- [x] Accept (§6 M2): pipeline byte-exact; C++ builds with `-Werror` (on the local g++/clang++;
  the §7.8 matrix is deferred by Louis, 2026-09-24); conformance green with `-race`; `canon test`
  output format; fingerprint refusal; FINGERPRINT.md vectors (`internal/ir/fingerprint_test.go`);
  finding positions in JSON sources (`internal/testkit/golden/position_test.go`, overnight run).

## M3 — Load and the view model

- [x] Every `load` form (LOD); dependent types, views, i18n, layers (TYP, VM: `views`,
  `gen/view`, `i18n`, `api/vm`); C++ `types` mode (CPP); `Check`/`Value`/`ViewModel` (API);
  real-data job + `make check-real` over `testdata-real/` (QA).
- [x] Accept (§6 M3): every example prints its `findings.txt`; view models validate against the
  schema and equal goldens; `balance.parity` golden; `canon explain` golden; C++ `types` decode.
  **Accepted 2026-09-29** (main, `ea3d7e2`), `make check` green: unit ledger
  [m3-units.md](m3-units.md), report [handoff/2026-09-29-m3-complete.md](handoff/2026-09-29-m3-complete.md).

**M3 execution (agreed with Louis 2026-09-24).** Layers/amend/inputs already exist in
`check`/`eval` (M1), and dependent types are partly in `check`/`types`, so no unit rebuilds from the spec
blindly. Waves; one builder per package at a time, ≤ 3 (≤ 6 from 2026-09-28, Louis) in parallel on disjoint packages
(worktrees); review + `make check` + commit per unit; cleanup + progen rule-mutation rerun per
wave; every funded run ends on a wave boundary with a report in `meta/handoff/`.
- [x] **W0 gap map** (sonnet, read-only): per M3 feature, spec rule ids × implemented × tested,
  and what each example fails on today → `meta/m3-gaps.md`. Every later unit is scoped from it.
- [x] **W1** load forms (`load`, `wire`, drop `build.ErrLoad`; sonnet) ∥ dependent types
  (`types`, `check`; opus) ∥ layers + inputs completion and explain provenance (`eval`; opus).
- [x] **W2** dependent verification + assets (`verify`; opus) ∥ view and translation checking
  (`check`, after W1's check unit; opus) ∥ unions + `LoadInputs` (`gen/go` then `gen/cpp`;
  sonnet) ∥ `types` mode in `ir` (opus).
- [x] **W3** `views`, `i18n`, `gen/view` (sonnet, schema + goldens) ∥ C++ `types` mode and TS
  data (`gen/cpp`, `gen/ts`; sonnet) ∥ `api` Check/Value/ViewModel, `api/vm`, `cli explain`
  (opus: frozen contract).
- [x] **W4 acceptance**: progen mutation operators for every new code; real-data run; every
  example equals its `findings.txt`. Real-data findings in `Resource/` go to Louis as a **list
  only** (`meta/handoff/<date>-realdata-findings.md`), no fixes proposed, not gating.

**Owed generator modes (found in the overnight run, 2026-09-25).** CODEGEN §2.1 gives go, cpp and
ts four modes each; gen/go builds `baked` and `data`, gen/cpp only `data`, gen/ts none. M3 builds
cpp `types` and ts `data` (W3); still owed after M3: go `embedded` and `types`, cpp `baked` and
`embedded`, ts `baked`/`embedded`/`types` (the examples declare go/ts `embedded`, ts `baked` and
cpp `baked`; `canon check` accepts them, `canon build` refuses the mode loudly). M1's "CPP/TS: baked
from IR fixtures" and M2's `embedded` example were accepted without these generators.

## M4 — Formatter and the edit API

- [x] `format` (SYN), incremental memo (EVL, API), `edit`, `workspace`, full `api` (API).
- [x] Accept (§6 M4): examples are `fmt` fixed points, 10-minute fuzz clean; every API.md rule
  tested; minimal-write invariant under fuzzing; NFR-01 targets (§7.6); crash and race stress
  tests; studio integration spike postponed (DECISIONS 191: a new studio will be built).
  **Accepted 2026-10-01** (main, `c5324f6`), all six items proved: fixed points and the 10-min format
  fuzzes; `TestEveryAPIRuleHasATest` (148 rules); `make fuzz-edit` (10 min); NFR-01 on the reference
  machine (Edit p95 0.267 s, Evaluate p95 15 ms); `TestCommitCrash*`; `make stress` (60 s). Unit ledger
  [m4-units.md](m4-units.md), report [handoff/2026-10-01-m4-complete.md](handoff/2026-10-01-m4-complete.md).
  CI on `claude/m4-ci8` is green on all three platforms (handoff).
- [x] **M4.1** (post-M4, API): dependent fields in multi-op edits and verified Undos (API.md E1, E22,
  E23). Landed `5541eab` (spec `2dfa071`, DECISIONS 270-273), with the older edit bugs found by review
  ([m4-units.md](m4-units.md), log-2026-09-29 "M4.1 round 6").

## M5, M6, M7 — in parallel once M4 is accepted

- [x] **M5 LSP + agent CLI** (accepted 2026-10-02, CI run 36973712977) (DECISIONS 274; LSP `lsp`, `editors/vscode`; CLI `cli`): a read-only
  server (diagnostics incl. unopened JSON, hover, definition, references, formatting, highlighting;
  no completion, code actions or editor rename): txtar transcripts, UTF-16, 500 ms diagnostics.
  Agent CLI: `canon edit` (API.md §8.8 request, undo round trip), then `canon rename` after its
  own sync (name syntax, API form). Units: L1 lsp core (transport, UTF-16, overlay sync,
  diagnostics), L2 hover/definition/references/formatting, L3 `editors/vscode` + TextMate grammar,
  A1 `canon edit`, A2 rename sync then build.
- [ ] **M6 Legacy C++ and TypeScript** (CPP, TS; may start after M3): `legacycpp` in three modes;
  TS goldens pass `tsc --strict` and `node --test`; `E8101` tested.
  **TypeScript part done** (cloud run 1, 2026-10-03: T1 `b15485d` on `claude/m6-run-1`, DECISIONS
  278, 279; tsc 5.0 and current, node). Legacy C++ part not started.
- [ ] **M7 Migration** (MIG, `convert`; VM for `i18n stub|status`; `infer` dropped, DECISIONS
  188): convert proof; `i18n stub fr` golden.
- [x] **Multi-destination emits** (DECISIONS 229, 269; CG with GO/CPP/TS, after M4, before M7's
  integration): spec sync first (CODEGEN §2.1/§2.3/§2.8, ERRORS, GRAMMAR), then `check`
  (E8009/E8004), `build` and each generator; a feature example with two copies and an import.
  **Landed** `051c3b7` (spec `5c01635`), `examples/features/copies`; ts copies are checked only until M6's
  generator.
- [ ] **Resource migration plan** (owed before or with M7; Louis, log-2026-09-24): how dirty
  `Resource/` data is brought to the Canon types (types win over data), built from the
  real-data findings lists of M3 onward.

## After M5 (Louis, log-2026-10-02)

- [ ] **Hardening**: M1.5 second wave (type-directed + metamorphic progen suites) and acceptance;
  the deferred long fuzz/progen campaigns, each under its memory cap.
  Cloud run 1 (2026-10-03): 85 kept archives triaged, 83 closed (H1 `182eb81`, H2 `6303766`); the
  last two wait on gen/go table fields and cross-package decoders (unit GG). Suites 3-4 exist (A6);
  the grammar suite gains layer, translation and project files (HW1 `e4cef64`); the seed-1
  nightly's 4 archives were operator defects (N1 `4c44b5f`). Acceptance run clean on 3 seeds at
  N=10000 (cf5cf44, log-2026-10-03) under a 12 GB virtual cap (no systemd: the 3 GB MemoryMax cap
  is unverified). No archive open since GC (`b5c0d86`). Long campaigns still deferred.
- [ ] **Telemetry, first real use**: Canon side done 2026-10-04 (dry run `examples/telemetry`, C++
  baked, constexpr lookups, `emit text`; handoff/2026-10-04-telemetry-canon-ready.md). Then the port
  through a handoff (`Source/` X-macros read Canon IDs/metadata; monitoring uses generated Go and
  build-time DDL). M6 and M7 follow.

## Post-v0.1.0 hardening (v0.1.1 to v0.1.8)

Not in IMPLEMENTATION-PLAN §5-§6; recorded here so the order stays visible. DECISIONS are in
[DECISIONS.md](../DECISIONS.md); [state.md](state.md) has the one-line summary.

- [x] **v0.1.1**: the stale `canon guide` fixed.
- [x] **v0.1.2, the Resource port findings** (2026-10-07; handoff
  [findings](handoff/2026-10-07-sovereign-resource-port.md), answered by
  [the reply](handoff/2026-10-07-canon-reply-resource-port.md); shipped as v0.1.2): 326 text-output ownership in `<pkg>/canon.outputs`; 327 absent JSON fields left out;
  328 one budget per package; 329 file modes follow the umask; 330 scoped edit analysis, E7008; 331
  W4001; 332 roots per machine (`optional_roots`, `project.local.canon`); 333 E2102 beside a
  literal; 334 `it` and keys. Performance: frame-owned collections
  ([ADR-0018](decisions/0018-frame-owned-collections.md)), linear reporting of findings. Bugs:
  `hasKey(it)` in a `where`, E3028, the warm re-check losing a failed fold's break.
- [x] **v0.1.3 to v0.1.5** (2026-10-08 and 2026-10-09 asks): 335-338 Go `types` mode, maybe-files,
  map write fix, edit memory ([ADR-0019](decisions/0019-edit-memory-adopted-verdicts.md)) in v0.1.3;
  339-343 open enums, `Decode<Fn>File`, consumer roots and `--only-root`, `E8026`, `E8027` in v0.1.4;
  the 2026-10-09 performance pass in v0.1.5 ([log](decisions/log-2026-10-09.md), reply
  [performance](handoff/2026-10-09-canon-reply-performance.md)).
- [x] **v0.1.6, the Resource review's next versions F1-F19** ([reply](handoff/2026-10-13-canon-reply-v016.md);
  [log-2026-10-12](decisions/log-2026-10-12.md), [log-2026-10-13](decisions/log-2026-10-13.md)): DECISIONS
  344-369 cover the language-server leak, the editor API additions, parity of C++ and TypeScript with Go,
  robustness for parallel writers, format specs and the guide (tag pending Louis's push).
- [x] **v0.1.7**: TS2590 fix (370).
- [x] **v0.1.8** (tagged and pushed 2026-10-14, `c33919a4`): the 2026-10-14 performance pass,
  byte-identical only (371 token store, lambda captures, 372 `E.named`, 373 slim `Prov`).

## v0.1.9 — robustness release (Louis, 2026-10-14; [log](decisions/log-2026-10-14.md))

**Decided whole in [ADR-0021](decisions/0021-v019-robustness-release.md)**: every design, the exact
spec and DECISIONS texts (374-382), 30 units with their order, tiers and tests, and the release
steps. Run it as its §7 says; it leaves no design decision to the run. **All 30 units and S1/S2 landed (`1f3d71b7`..`5413b3b2`); §8, the acceptance gates and release, is the remaining step (in progress).** Estimate 18-24 h of agent
time, 1 to 1.5 days wall plus any rate-limit stop (v0.1.6: ~15 h active, 24 h wall).

- [x] Refresh compares ctime + inode, not only size + mtime (API.md S1; build-tagged per platform).
- [x] `Recover` at Open takes the writer lock.
- [x] Transient `ErrJournal` for two processes editing different packages (ADR-0010).
- [x] The asset kind test follows links unbounded (WIRE §6.5).
- [x] A case-only rename of an `out` directory is `E8001`.
- [x] `NoHook` filled for the import closure only.
- [x] A layer or new entry file cannot name another package's non-nameable member (`E2102`).
- [x] v0.1.4's owed cross-root trap and ConstantID clash: closed in v0.1.6 by 347, 348 (ADR-0021 §2.7).
- [x] **N11, positions are not ids** (urgent; safety by design): spec rule; opaque generated index
  types whose serializers write the key; a warning when an entry position reaches an output, with
  an explicit opt-in. A read-only Resource/Source scan first sizes it.
- [x] **Import tiers** (extremely important): allowed import directions in `project.canon`,
  enforced by `check`.
- [x] M4 call (a): the scan skips dot-prefixed files (API.md O2).
- [x] M4 call (c): a target for the studio's view-model refresh after an edit (240-470 ms today).
- [x] Release gates: `make check`, stress, `fuzz-edit` 10 min, bench, Resource upgrade dry run, tag (v0.1.9 local, 2026-10-15; push and publish are Louis's).

## v0.1.10 — C++ gap release (Louis, 2026-10-20; [ADR-0022](decisions/0022-v0110-cpp-gap-release.md))

- [x] S1 spec sync (DECISIONS 383-388).
- [x] HELPERS: enum helpers as tables in the `.gen.cpp`, `detail::<E>Ordinal` (383).
- [x] TYPES: C++ `types` maps (384), `[T?]`/`{K: V?}` (385), record defaults (386), ref unions (387), C++ side.
- [x] GO (wave 2): `[T?]`/`{K: V?}` and ref unions in every Go mode (385, 387).
- [x] MACRO: standard-library macro names are `E8011` `macro`, `W8006` additions (388).
- [x] CLEANUP, S2, release gates (ADR-0022 §9: Resource dry run, Sovereign C++ farm), tag (local).
- [ ] **Standing release gate, required before every tag (DECISIONS 394):** `make realdata-compile` (the real Sovereign output compiled unit by unit at the consumer's flags; PASS or no tag).

## v0.2: trust (Louis's picks of 2026-10-14, extended 2026-10-31)

**Done 2026-11-02: `v0.2.0` tagged locally on `a0fb77a2`** (Louis pushes and publishes). Decided whole in
[ADR-0023](decisions/0023-v02-trust-release.md): DECISIONS 398-429 (422 is the last of the ADR; 423-429
came from the run's reviews), 36 units plus the run's added ones; [reply](handoff/2026-11-02-canon-reply-v020.md),
[status](handoff/2026-10-31-v020-status.md), [start prompt](handoff/2026-10-31-v020-start-prompt.md). The why is in
the [roadmap](handoff/2026-10-31-canon-roadmap-v02-v04.md) §3.

Louis, 2026-10-31: formulas (v0.4) before binary data (v0.5); the on-disk cache and N1 parked. Q1
(runtime values, roadmap §9) waits for his yes; ADR-0023 §4 Decision 9 (Go exhaustiveness) was built
as written, no veto reached the run.

- [x] **N5, testable package checks** (very important; first in v0.2).
- [x] Decoders check range and length refinements in C++, Go and TS; bounds as constants; stable row
  addresses written down. Refinements enter the IR (§4 review rule). Widths stay declared (GEN-02).
- [x] **Enums without `@codes` as safe as ids** (Louis, 2026-10-14; [ADR-0021](decisions/0021-v019-robustness-release.md)
  §9): Go opaque (`struct` + `Position()`); C++ deleted nlohmann hooks, after a read-only Source scan;
  TS `<E>Index` no longer exported; open enums decided with them. v0.1.9 adds only Go's `MarshalText`.
- [x] Macro names across packages ([handoff](handoff/2026-10-29-sovereign-cpp-macro-collisions.md)),
  after a read-only Resource scan.
- [x] `E3804` dependent types through static typing; `E1905` amend into a dependent map.
- [x] Wire names: a NUL is refused at check; equal wires in one enum.
- [x] Every owed bug: state.md "Owed, small", ADR-0021 §9's list, the logs of 10-21, 10-22 and 10-29.
- [x] Ways out for E9001, E9006 and E8104 (DECISIONS 305); CONFORMANCE §3 against TYPES §7.1;
  CODEGEN §6.3's drift.
- [x] The bugs the planning probes found (ADR-0023 §3, §8.5, §9, §10):
  - gen/go pure refs and gen/ts ids of unselected tables;
  - Go input enums with equal wires;
  - TS map-key widths;
  - folded defaults;
  - J7 listing locks;
  - `.canon` text outputs;
  - Windows junctions, single-file link bounds and reported names.
- M4 call (b), `check.Info` layered maps: declined (ADR-0023 §10.9). It is not easy (about 150
  consumer files) and not risk-free (a shared base).
- [x] Release gates (ADR-0023 §12):
  - `make check`;
  - every fuzz target and progen-nightly;
  - the bench A/B;
  - the Resource dry run;
  - `RD_PATCH=… make realdata-compile`;
  - the consumer compile.

## v0.3: lean generated code ([ADR-0026](decisions/0026-v03-lean-generated-code.md), decision-complete; it supersedes the outline [ADR-0024](decisions/0024-v03-lean-generated-code-outline.md))

34 units, DECISIONS 430-452; run by ADR-0026 §0 and §17. Four calls are flagged for Louis in its §0, none blocking.

**Done 2026-11-07: `v0.3.0` tagged locally** (Louis pushes and publishes). Every unit below landed, plus the
run's §0 new-bug units, DECISIONS 453-516 ([log 11-06](decisions/log-2026-11-06.md), whose final acceptance holds
every §18 result); [reply](handoff/2026-11-07-canon-reply-v030.md),
[release notes](handoff/2026-11-07-release-notes-v030.md). The boxes below are the plan as written; all are done.

- [x] An enum's strings written once, C++ and Go (430).
- [x] The C++ JSON runtime reads a file in one pass, proven against v0.2.0's reader; a NUL after a data
  document refused (431).
- Header weight: measured and dropped (ADR-0026 §5); CODEGEN §7.1's include order corrected.
- [x] Baked containers find their keys in sorted constant tables (432); views of baked data and presence
  bits move to v0.5's record layout.
- [x] TS for bundles: `/*#__PURE__*/` on every construction (433); the helper block stays per file (434).
- [x] Generated functions within 1,000 lines (435).
- [x] C++ runtime copies carry a content stamp (436).
- [x] `ordered_json` C++ `Decode` (437); kind constants (438); N8 output templates (439). Louis's v0.2
  picks, moved here.
- [x] N3 `canon lint` (440).
- [x] The scale bench at 1x, 3x and 5x, for Louis's Q3; the edit bench re-based (441).
- [x] Owed: `E8005` hints (442), `E1118` on locals (443), record-literal defaults (444), the snapshot leak
  (445), dependent literals (446), `where` runs free (447), errors outside `expect` (448), `canon test`
  warnings (449), keyed-list amend lines (450), writelock paths, `E8026` on the first build (451), test
  tidying, the spec wording v0.2 left unwritten.
- [x] Release gates (ADR-0026 §18), the language staying `canon: "0.1"` (452).

## v0.4: formulas ([ADR-0027](decisions/0027-v04-formulas.md), decision-complete; it supersedes the outline [ADR-0025](decisions/0025-v04-formulas-outline.md))

About 110 units, DECISIONS 517-570 (569-570 are §26, Sovereign's two generator asks, added 2026-11-15); run by ADR-0027 §0 and §22, released by §23 (language `canon: "0.2"`). Four
calls and two philosophy questions are flagged for Louis, none blocking
([questions](handoff/2026-11-08-louis-questions-v040.md)); [start prompt](handoff/2026-11-08-v040-start-prompt.md);
[planning log](decisions/log-2026-11-08.md).

- [ ] The floating-point contract by construction: Go's and GCC's fused products fixed, guards and a canary in the C++
  runtime, the evaluator host-independent, C library names refused as C++ namespace segments (§3; 517-519).
- [ ] Control in translated fns: `match`, `var`, bounded `for`, `break`/`continue`; `while` and recursion refused (§4; 520-523).
- [ ] Structured inputs and results: records, optionals, lists of scalars, variants; record results (§5; 524-528).
- [ ] One rule for lookup versus translation (8,192 cells, from the signature), integer-parameter lookups, tables read
  by key (§6; 529-531).
- [ ] `sqrt` and `pow` with an `Int` exponent; build-time `pow` deterministic (§7; 532-533).
- [ ] `Float32` arithmetic is binary32 per operation; three `Float32` defects fixed (§8; 534-536).
- [ ] Bit-operation builtins (§9; 537-538).
- [ ] Floats, `Float32` and Durations in translated templates, every format spec; `E9005` retired (§10; 539).
- [ ] `@ts(bigint)` fns; TS-unsafe literals refused (§11; 540-541).
- [ ] Conformance: caps, the C++ table, operation edges, three-target runs, the formula fuzzer as a release gate (§12; 542-546).
- [ ] The acceptance package `examples/features/formulas` and the guide topic `formulas` (§13).
- [ ] `CanonEvalError` across TS files (§14; 547); reader key orders by node and `make fuzz-reader` (§15; 548).
- [ ] ADR-0026 §19's small items: E34's `@text` reach, `E1118` on ungenerated declarations, E8005's default; foreign
  readers out (§16; 549-551).
- [ ] The owed speed items, proven equivalent: the carried map key index, `canon test` release-first, stage E walking
  shared containers once (§17; 552-553).
- [ ] The owed diagnostics and evaluator items (§18; 554-560), edit and layer items (§19; 561-562), and every owed line
  of the v0.3 run (§20; 563-567).
- [ ] Sovereign's generator asks (§26; 569-570): `emit cpp { mode: defines }`; `@files` methods, and a `Remove` whose
  Undo its template could not place refused up front.
- [ ] The language version 0.2 (§21; 568), then the release gates (§23).

## v0.5: binary data ([ADR-0028](decisions/0028-v05-binary-data.md), decision-complete, proposed 2026-12-01)

104 units in 26 waves, DECISIONS 604-678; run by ADR-0028 §0 and §15, released by §16 (language `canon: "0.2"`
unchanged; formats `canon-fp v2`, `canon-bin/1`). It waits for Louis's go. Thirteen calls and five philosophy
questions are flagged for him, none blocking ([questions](handoff/2026-12-01-louis-questions-v050.md));
[start prompt](handoff/2026-12-01-v050-start-prompt.md); [planning log](decisions/log-2026-12-01.md);
[rulings and prototypes](handoff/2026-12-01-v050-inputs/).

- [ ] The binary encoding `canon-bin/1`, the new `spec/BINARY.md`: rows, inline strings, varints, bit areas, a checked
  head and 256-row chunks as byte ranges of one file, ten vectors (§3; 604-610).
- [ ] `emit bin`; `data` mode reads only binary; a copy chooses its own mode (several emits of one target); one
  `<value>.cbin` per value; every output's SHA-256 in the JSON build report; `canon decode` (§4; 611-618).
- [ ] Coded tables, one declaration per id (N2): ids carry their locked codes in every target and mode; code to
  position; `canon-fp v2` (§5; 619-621).
- [ ] The C++ reader, eager and whole; presence bits by construction in every record; strings stay `std::string`;
  views of baked data out with a trigger; `canon_runtime_bin.h` (§6; 622-626).
- [ ] The Go reader, eager and whole, no `unsafe`; presence bits and alignment order; `rt/bin.go` (§7; 627-630).
- [ ] The TypeScript reader: `open<V>`, a fetch hook, lazy chunks; enum lookups in constant time, a bug (§8; 631-633).
- [ ] Trust: one verdict per mode and held set in four readers, `E8154`'s 65 texts from one table, the dependent tag
  (the 0.4.0 silent wrong arm), resource bounds, the four-reader differential, vectors, fuzzers (§9; 634-640).
- [ ] Acceptance: `examples/features/binary`, the guide topic `binary`, `make bench-binary` and
  `make realdata-binary` as release gates; every consumer ask ruled (§10; 641-643).
- [ ] ADR-0027 §24, every line ruled: result types by declaration, `E9001`'s ways out, `Bool`/`ref` templates,
  `CanonEvalCode()`, a rename placed by its template (a bug), the limits kept (§11; 644-651).
- [ ] Every owed line of the v0.4 run, 126 rows: three lost bug units and four new bugs fixed (the inactive-layer
  rename, the exponential `Bool` match, nested dependent maps prototyped flat, the C++ runtime under `min`/`max`
  macros, `ref == "k"`, `a ?? none`, defines under baked C++); 17 log-only rulings become items (§12; 652-676).
- [ ] Speed debts, each proven equivalent (the family scan, the include scan, the views' define index, the C++ test
  matrix in parallel); the gate's 60-minute timeout and stamps (§13; 677).
- [ ] The constants room under the audit as it stands: templates, kind tables, six ROOM units (§15.1; 678).
- [ ] The release gates (§16).

## After v0.5 (direction, not scheduled; roadmap §6)

- v0.6: runtime values and messages, in Canon, as schema packages (types only; recommended in
  roadmap §9, Q1, waiting for Louis's yes).
- Parked: N1 legacy C++ structs (Louis, 2026-10-31), N7 package moves, M7 `convert`.
- Found while planning v0.5, owed and not scheduled: [ADR-0028 §17](decisions/0028-v05-binary-data.md) (total maps
  `{E: T}!`, views of baked data and string views, cross-package key reads, lists of records as parameters, the
  on-disk cache, MSVC, Windows, big-endian hosts, a real browser with Range requests, a bundler check).

## Later, deferred, passed and refused

- Later, only if very secure: the on-disk cache (safe design in [log-2026-10-14](decisions/log-2026-10-14.md)).
  Louis, 2026-10-31: parked until v0.3's scale bench gives numbers.
- Deferred: F21 warm re-check on entry add/remove; F22 streaming JSON reader; Go/C++ `embedded`.
- Passed (robustness first): per-entry re-check, stage-E memo, per-package parallelism.
- Refused: F20 per-field `@json(codes)` (for good), N4 new wire forms, entry isolation,
  types-only import, N10 `jsonQuote`.
- Refused 2026-10-31 ([log](decisions/log-2026-10-31.md)):
  - a `CAr`-compatible byte layout;
  - member widths from refinements (GEN-02);
  - per-field projections and per-field `since N`;
  - types that change with build flags;
  - `while` and real-exponent `pow` in translated code;
  - compact JSON;
  - consumer-declared pruning.

Found while planning v0.3 (ADR-0026 §19): every item is ruled in ADR-0027 (§14-§16 for the TS runtime, the reader's
orders, E34, ungenerated annotations, E8005's default and the foreign readers; §24 for the rest). Found while planning
v0.4, owed and not scheduled: [ADR-0027 §24](decisions/0027-v04-formulas.md) (a function's class shaping its API,
cross-package key reads, lists of records as parameters, exponential verification of invalid shared values, the on-disk
cache, header weight, J13/J14 through a ref, Windows and MSVC, real arm64 execution, a bundler check).

## Feature examples owed (§7.9, QA)

`entries` (before M1), `pairs` (before M2), `edits` (before M4), `ts` (before M6).
