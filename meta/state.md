# State — Canon compiler

Updated: 2026-11-23 (v0.4 run resumed, about 63 units landed; v0.4 decided whole: [ADR-0027](decisions/0027-v04-formulas.md); v0.3.0 tagged locally, not pushed). **v0.3.0, lean generated code** ([ADR-0026](decisions/0026-v03-lean-generated-code.md)):
every §18 step passed ([final acceptance](decisions/log-2026-11-06.md#final-acceptance-adr-0026-18-step-8-2026-11-07)),
DECISIONS 430-516, [reply](handoff/2026-11-07-canon-reply-v030.md), release notes for `gh release create --notes-file`
in [handoff/2026-11-07-release-notes-v030.md](handoff/2026-11-07-release-notes-v030.md). **Louis pushes** `main` and
the tag; nothing is installed (0.2.0 stays in `~/.local/bin`). v0.2.0 (2026-11-02, tag on `a0fb77a2`) was the
trust release, DECISIONS 398-429 ([ADR-0023](decisions/0023-v02-trust-release.md)). The language stays
`canon: "0.1"` (422, 452). Older releases: [releases.md](releases.md). `main` is the only branch (unmerged agent branches kept locally under `refs/archive/`, 2026-11-08).

## Current focus

**Next for the Sovereign sessions:** the pin moved (Resource's pre-push and Scripts' `lib/canon_gate.sh` pin
0.2.0; Resource `23d54ac6`); the reply's migrations remain (Go: wiki 5, monitoring 3, trello 2 sites; TS: admin 1, monitoring 3; Source: 70 `…FileFile` call
sites; Resource: the `WindowIds.h` defines, `expect package` for its `…Problems` workarounds).

**Done (2026-11-07): v0.3.0.** 34 units, CLEANUP and the §0 new-bug units (DECISIONS 453-516; run log
[log 11-06](decisions/log-2026-11-06.md)). Headlines: smaller generated C++ (Resource `.gen.cpp` 16.45 -> 7.57 MB),
`out_templates`, `canon lint`, ordered `Decode`; edit and layer correctness (486-506, 514); shared values walked
once (507, 509, 511, 513); identity rules (510, 512, E4004); narrowing conditions in error (516); `canon test`'s
ref index shared (515). Bar (Louis, 11-06): a wrong result, hang or crash is fixed in v0.3, the rest is v0.4.
The v0.4 list is ruled item by item in ADR-0027 (§17-§20).
**Planned (2026-11-08): v0.4, formulas** ([ADR-0027](decisions/0027-v04-formulas.md), decision-complete, supersedes
ADR-0025): DECISIONS 517-570, about 110 units, language `canon: "0.2"`; thirteen research passes, five reviews
([log 11-08](decisions/log-2026-11-08.md)). It also fixes bugs found while planning (Go and GCC fused products,
host-dependent build-time `pow`, translated recursion, TS literals past 2^53, three `Float32` defects, a layered edit's
re-check, JSON repairs) and the owed speed debt (`canon check` about -72% CPU on Resource, proven equivalent).
**Added (2026-11-15): ADR-0027 §26**, two of Sovereign's [generator asks](handoff/2026-11-13-sovereign-emit-asks.md):
`emit cpp { mode: defines }` (569) and `@files` methods (570, with a dead-Undo Remove fix); asks 2-3 answered with
`canon.outputs` ([reply](handoff/2026-11-15-canon-reply-emit-asks.md)).
**Resumed (2026-11-22): the v0.4 run.** About 63 of about 120 units on `main` (2026-11-23: batches 10-12 and the
F32 gate); status: [v040-status](handoff/2026-11-23-v040-status.md); logs: [11-22](decisions/log-2026-11-22.md),
[11-23](decisions/log-2026-11-23.md). In flight: the STRUCT generators, the LK stack.
**Next:** Louis pushes and publishes 0.3.0; Resource and Scripts move their pin. Louis answers ADR-0027 §0's four calls
when he likes ([questions](handoff/2026-11-08-louis-questions-v040.md); defaults as written); the v0.4 run starts from
[the start prompt](handoff/2026-11-08-v040-start-prompt.md) at high effort. v0.5 binary data and v0.6 runtime values
are direction ([roadmap](handoff/2026-10-31-canon-roadmap-v02-v04.md)); the on-disk cache (Q3) and N1 parked.
[Plan](plan.md); [handoffs](handoff/README.md).
`RD_PATCH` applies a diff before `make realdata-compile` (required before every tag, 394).

**Owed:** ADR-0027 rules every owed line of the v0.3 run (§20) and every ADR-0026 §19 item (§14-§16, §24); what stays
owed after v0.4 is ADR-0027 §24 (in [plan.md](plan.md)).
Parked: the cache's stat table, `evalAnalysis` → `KeptSelection`; M4 call (b) declined. Open: studio full reload.
**Documented limits:** `NoHook` is filled for the import closure only (ADR-0021 §2.5); MSVC at scale.
Environment: `internal/workspace` watch tests skip when inotify watches run out. Cloud: `apt-get install
libc++-18-dev libc++abi-18-dev`, `npm ci --prefix tools/tsc`; no systemd (caps by hand under `ulimit -v`).

## Milestones

M0-M5, post-M4, M1.5 done. M6: TS, C++ baked done; legacy C++ waits (Louis). M7 not started.
## What exists (committed)

spec + DECISIONS 1-516; `syntax`, `format`, `jsonsrc`, `wire`, `load`, `check`/`types`, `eval`/`eval/std`
+ `value`, `verify`, `lock`, `rules`, `ir`, `gen/json`, `gen/ts`, `gen/go`, `gen/cpp`, `gen/view`, `views`,
`i18n`, `conform`, `build`, `project`, `workspace`, `writelock`, `lsp`, `edit`, `api`, `cli`
(version/init/new/check/build/test/explain/fmt/guide/help/graph), `internal/testkit`, `tools/audit`.
`examples/features/pkgchecks` is the first `tests.txt`. Units: [m4-units.md](m4-units.md).

## Open Louis-calls

None blocking. Decision 9 (Go `exhaustive` blind on opaque enums) was built as written; no veto came.
Q1 (runtime values as schema packages, v0.6) waits for his yes. ADR-0026 §0's four calls were built as written.
ADR-0027 §0 flags four calls (language 0.2; the 8,192-cell lookup limit refusing Resource's `column`; libFuzzer as a
toolchain feature; Go `*R` parameters) and two philosophy questions: [questions](handoff/2026-11-08-louis-questions-v040.md).

## Operating notes

- Every agent test runs under `systemd-run --user --scope -p MemoryMax=3G`; temp dirs in `/var/tmp`.
- Agents share one working tree: never `git stash`; parallel units run in worktrees, cherry-picked
  after `make check`; land only on the run's own `exit=0`, and generator units also run `internal/cli`'s
  goldens and `make diag-check`. Review rules: `.claude/rules/orchestration.md`.
- At most two agents run heavy tests at once; fuzz runs at `-parallel 4`.

## What could not be verified

Windows (no CI): junctions, reported names, the refresh stamp (vet and Linux models only). MSVC. Source not
compiled (70 `…FileFile` sites unmigrated); wiki not in `realdata-compile`; services' CI not run. Older:
[releases.md](releases.md).

## Verify queue
After the push: CI on the tag (CI is down; macOS and Windows were vetted, not run).
