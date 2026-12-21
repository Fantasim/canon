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
(runtime values, roadmap §9) has his yes (2026-12-21, `handoff/2026-12-21-sovereign-v06-go.md`; the v0.6 ADR is to write); ADR-0023 §4 Decision 9 (Go exhaustiveness) was built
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

## v0.5: binary data ([ADR-0028](decisions/0028-v05-binary-data.md)): released 2026-12-18 as v0.5.0 (tag `efae34fa`, [reply](handoff/2026-12-18-canon-reply-v050.md))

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
  roadmap §9, Q1; Louis said yes 2026-12-21, `handoff/2026-12-21-sovereign-v06-go.md`).
- Parked: N1 legacy C++ structs (Louis, 2026-10-31), N7 package moves, M7 `convert`.
- Found while planning v0.5, owed and not scheduled ([ADR-0028 §12.1](decisions/0028-v05-binary-data.md) OWED rows and
  §17; the run's own list is `owed-v050.md`). Trigger for every row of §17.3: §0's bar; a row met as a wrong verdict,
  wrong generated code, a hang or a crash becomes a FIX unit the day it is met.

**OWED rows of ADR-0028 §12.1 (row number, reason):**

- Row 5: `canon::At`'s `T{}` fallback for an enum whose first member is not 0; reached only after a returning handler
  on an already-signalled call, nothing computes with it.
- Row 12: `if c {r.a} else {1.0 / 3.0}` stays E3008 (a refusal naming its way out, annotate); widening §6.4's join is a
  language change with no consumer.
- Row 18: clip shared buckets once at sharing time; quadratic only for keys sharing a hash, which `E3011` makes
  unreachable (speed; robustness first).
- Row 20: platform names beyond ISO C as a default namespace (576); documented limit, loud compile error, way out
  `namespace`; the spec gets the sentence (S-7).
- Row 23: `<atomic>`'s `ATOMIC_*` macros also break a namespace; implausible, same loud limit as row 20.
- Row 37: `load.dir` skips links (W7115) on an FS without `EvalSymlinks`; API.md §2.2 requires the method, so no
  conforming FS reaches it.
- Row 59: which of two findings of an invalid collection literal comes first (`let xs: [Float32] = [f, h / 0.0]`);
  no valid program differs.
- Row 60: the checker has no internal-error channel (the settle pass's `orError`); reachable only by a checker bug,
  fuzzers green.
- Row 63: a `match` arm as a third place for a record result; a widening, no consumer.
- Row 70: one combined way out for wrong stem plus wrong directory; a true refusal, each separate way out works.
- Row 77: record-result code-mismatch and absent-sub-record messages differ per target; already specified per target
  (CONFORMANCE §7.2), aligning moves three runtimes for no value.
- Row 79: a `NoneLit` bound to a const before an optional exit check; correct output, bytes only.
- Row 89: a `@ts(bigint)` fn does not entry-check a read past int64; only hand-built values exceed it (GEN-02 decoders
  check widths).
- Row 96 (UBSan half): UBSan on example conformance is manual; no release step runs it (§17).
- Row 105: studio full reload; measured when the new studio exists (DECISIONS 191).
- Row 106: `NoHook` filled for the import closure only; correct by construction (ADR-0021 §2.5, pinned).
- Row 109: Source not compiled (70 `...FileFile` sites unmigrated), services' CI not run; Sovereign's sessions.
- Row 112: Q1, runtime values as schema packages (v0.6); Louis's yes 2026-12-21; the v0.6 ADR is to write.
- Row 120: a copy made before its source was marked invalid carries no mark (E4102); an extra finding on an
  already-invalid value.
- Row 125: pre-existing consumer `go vet` and `tsc` failures in the release's consumer compile; Sovereign's, the reply
  restates them.
- Row 121's kept limit (§12.4, D-KEPTLIMITS): shared dependent maps beyond D-REUSECHARGED's reach (no reuse in a
  precomputed result's or kept literal's walk; steps charged per place, `E4401` from depth about 23); trigger: a real
  or fuzzed input over 10 s or 1 GB of `check` there, or a real project reaching `E4401` on a valid shared tree.

**ADR-0028 §17, one line per item:**

- 17.1 Binary decoding of an opened coded id (§5 gap 2; X9): trigger v0.6's messages giving an open id a code-only state.
- 17.1 `types` mode reading binary, encoders in generated code, a binary codec, a frame of tagged records (§10.6): v0.6,
  schema packages (Q1); a record's bytes never depend on the file around them.
- 17.1 Total maps `{E: T}!` (§5.14; flagged, default not in v0.5): a new type form (edit API, view model, checker); its
  own design later.
- 17.1 Go and C++ `embedded` over binary (§4 gap 2; row 114; A10): `E8019` `unbuilt` stays; trigger a consumer needing a
  program to compile its data in.
- 17.1 Views of baked data (§6.12, D-BAKEDVIEWS): trigger measured first-use copies past 10 MB or 50 ms CPU at `-O2`, or
  a Canon string type in the C++ API (v0.6).
- 17.1 C++ string views in loaded records (§6.5, D-CPPSTRINGS; flagged, default none): trigger the same string type (v0.6).
- 17.1 Compression inside the format (§3; flagged, default none): transport or deploy-step split compresses; per-chunk
  CRCs keep chunks verifiable.
- 17.1 Chunk files and a SHA-256 per chunk (§10.6; A2): trigger measured CDN cache churn on a real browser deploy.
- 17.1 A pruned field set per consumer (§10.6): refused as a knob; trigger a measured browser first load with over half
  of one value's bytes unused, answered by records per audience, never a knob.
- 17.1 An asset's content hash and size in data (§10.6): the baker's; trigger a hash no baker can join by logical id,
  then a `load` form under roots, cost measured on 15,000 files.
- 17.1 Runtime inputs in TypeScript, `E8104` (§10.6): DECISIONS 414 stands; trigger a TS consumer with a declared
  environment and a spec for where it reads an input.
- 17.1 `canon decode`'s cost (§4 gap 1): a full check of the selection (31 s for Sovereign); a types-only path parked.
- 17.1 `E8155` `fileSize` found only by `canon build` (§4 gap 3): needs the encoded bytes; a 1 GiB file is not real.
- 17.1 The fingerprint's cost at `ItemId` scale (§5 gap 9): about 300 KB of fingerprint text per value, not measured;
  trigger the `ItemId` migration measuring stage E's `Schema` CPU and allocations first.
- 17.1 Moving a lock from a `@codes` enum to a coded table (§5 gap 1) is by hand; the guide recipe has the reviewer
  compare the deleted `enum` lines with the new `field` lines (N7 parked).
- 17.2 ADR-0027 §24 line 2, key reads across packages and an entry's precomputed method in a key read (§11.2): trigger a
  real formula a record parameter cannot express.
- 17.2 Line 3, lists of records as parameters (§11.3): trigger an aggregate a caller cannot pass as per-field lists.
- 17.2 Line 5, a `Float32` `pow` and a logical right shift (§11.5): trigger a formula needing per-step binary32
  rounding, or packing code the masked form makes unreadable.
- 17.2 Line 8, cutting foreign readers (§11.8): largest 101 lines (Go), 77 (C++) against a 750-line trigger, now a test
  (RD-TRIGGERS); a failure opens the item in the next ADR.
- 17.2 Line 9, exponential verification of invalid shared values (§11.9; 509, 513, D-KEPTLIMITS): trigger a real or
  fuzzed input over 10 s or 1 GB of `check`; the value-size cap stays Louis's (195).
- 17.2 Line 10, the map copy's `O(n^2)` memmove (§11.10): trigger a real site over 5 s of `check` CPU in the map copy
  (CPU profile).
- 17.2 Line 11, the on-disk cache (§11.11): parked; the scale bench is linear (§13).
- 17.2 Line 12, stacked-layer carried keys judged against the source (§11.12, D-KEPTLIMITS): trigger a consumer refused
  a rename under two or more active layers for this reason.
- 17.2 Line 13, `TestResult.Manifest` (§11.13): trigger the cache's unit, which makes it the union of both runs.
- 17.2 Line 14, header weight (§11.14): trigger generated headers above 50% of the summed preprocessed bytes; the
  release re-measures (§16).
- 17.2 Line 16, Windows spellings, MSVC at scale, real arm64, ppc64le, s390x, loong64 execution (§11.16): trigger CI
  with those runners, or Louis installing `qemu-user-static` with binfmt (flagged, default no).
- 17.2 Line 17, a bundler check of TypeScript output (§11.17): a new dev dependency, Louis's call (flagged, default not
  taken); if yes, TS-BUNDLE.
- 17.2 Line 18, parked speed items (§11.18; §13.8): unchanged, see 17.5.
- 17.2 Line 19, dead `@cpp` configuration (§11.19; flagged, default no): trigger Louis's yes or a consumer reporting a
  misleading ignored annotation; the rule then covers `@go`, `@ts`, `@cpp`.
- 17.2 Line 22, the two documented limits of `canon test`'s two runs (§11.22): trigger the runs merging.
- 17.3 The §12.1 OWED rows, listed above, with the row 121 limit and the one trigger.
- 17.4 Gaps with defaults, §3: `canon-fp v2` texts of Vectors 8-10 hand-written, Vector 7 recomputed (`TestVectors`
  decides); a keyed list keyed by a ref into a coded table not prototyped; zero-size lists not looked for in real data.
- 17.4 §5: `features.ids.peer`'s unknown-key test needs hand-made JSON; two example coded tables
  (`resource.vocab.eventTypes`, `guide.legacyport.weapons`) move their goldens at the upgrade.
- 17.4 §6: the short-file per-chunk path not prototyped (`TestBinReadShortRows` under ASan); readers check repeats only
  for a coded table's codes, `FindBy<F>` keeps the first row for other `@stable` fields.
- 17.4 §7: the Go prototype lacks hooks, doc comments, `FindBy<F>`, maps and unions over non-`String` bases; its numbers
  are lower bounds (GO-BIN-READ re-measures).
- 17.4 §8: map, union, nested-table and lookup readers ran on vectors only (EX-BINARY covers three targets).
- 17.4 §9: generated lookups take only enum and `Bool` parameters, so integer and ref domains are `binwire`'s alone;
  `TestBinReaders` nightly cost estimated, may double.
- 17.4 §10: the bench's JSON text is the `@text` form of an `ItemFile`-shaped record; B6's check (a) cannot be measured
  before v0.5's `types` layout exists.
- 17.4 §11: structured-parameter methods keep getter-typed parameters; C++ `-Wconversion` on line 1's `static_cast`
  unchecked; line 20's keyed-list cascade and `load.dir` paths and large-project cost not probed.
- 17.4 §12: rows 72, 85, 101 rest on the logs' reproductions; IR-DEFINESCPPBAKED's record-field case unprobed;
  D-REUSECHARGED's prototype ran no `make check`, audit or `-race`; two spec sentences unconfirmed; row 122's two
  examples may already be run elsewhere (EX-GOMOD checks first).
- 17.4 §13: the cold-check +6% not located (over 10% at the release A/B is a bug); CPP-STDSCAN's gain not prototyped;
  post-`go test` targets of `make check` not itemised.
- 17.4 §15 (D-CONSTROOM): the audit judges a `var` block whole (10 literal-only specs in 6 blocks pass); judging per
  spec is after v0.5, with Louis's Q1 (§12.20).
- 17.5 The on-disk cache (Q3): the scale bench is linear (1x 7.34 s, 2x 15.05 s).
- 17.5 Per-package parallelism and partial re-check; Lint, Graph and Refs each running their own pass; the merged Check
  not kept on the snapshot; `evalAnalysis` never calling `KeptSelection`.
- 17.5 GC tuning: raising GOGC trades about 1 GB RSS for about 20% CPU and breaks DECISIONS 553's 2.5 GB bound.
- 17.5 `collide`'s name-only path for the existing targets (5.2 s, 7% of `check`): could give a wrong collision verdict.
- 17.5 Cold `check` +6% and the LSP's cold first pass +7.6% against 0.3.0: under 10%, not located.
- 17.5 The chain folding of GEN-TAUTOLOGY, about N^2 (400 operands 0.67 s): bounded by one expression's size.
- 17.5 `canon test`'s second full check (about 2.1x `check`'s CPU): kept by DECISIONS 553.
- 17.6 Not verified: MSVC (g++ 15 and clang++ 21 only); Windows (no CI; replacing a file a reader holds open); macOS
  (vetted with `GOOS` only).
- 17.6 Not verified: big-endian hosts (s390x; `TestNoHostByteOrder`, `TestBinRuntimeByteOrder` text scans only); real
  arm64, ppc64le, loong64 execution (assembly scans).
- 17.6 Not verified: a real browser, CDN, service worker, CORS `Range`, HTTP content coding (node 24 with a stubbed fetch
  hook only); bundling (hand-checked with esbuild 0.27.3; TS-BUNDLE on Louis's yes).
- 17.6 Not verified in planning: linearity (B7) in CPU and the build bound (B8) (the bench's first run measures; a miss
  stops the unit); differential runs of coded-table rules, `$fns`, `armMismatch`, `domain`, `literal`; true dependent
  tags in C++ on real data (`TestBinReadItemsShape`, `make realdata-binary`).
- 17.6 Not verified: `$fns` in a real data file (Vector 7 alone); `Doc.Document()`, Go coded tables and TypeScript
  `UInt64 @ts(bigint)` codes past 2^53 designed not prototyped; absolute times taken on a loaded machine.

## Later, deferred, passed and refused

- Later, only if very secure: the on-disk cache (safe design in [log-2026-10-14](decisions/log-2026-10-14.md)).
  Louis, 2026-10-31: parked until v0.3's scale bench gives numbers.
  Its unit also makes `canon test`'s manifest the union of its test run's and its warning run's inputs (`internal/build/tests.go:75` lists only the test run's today; nothing reads it until the cache does; ADR-0027 §20 row 22).
- Foreign readers (DECISIONS 435's exemption): cut only when `TestForeignReaderTrigger` (run by `make realdata-compile`) finds one over 750 lines, or a class of more than 75 members is read across packages by a Go emit (ADR-0027 §16.4). 0.4.0: Go 101, C++ 77 lines.
- Forward-declaring C++ headers (ADR-0026 §5): revisit when generated headers pass 50% of the generated translation units' preprocessed bytes (`clang++ -std=c++20 -E`); 0.4.0: 20.3%, 22.0% without nlohmann.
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
