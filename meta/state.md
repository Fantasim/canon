# State — Canon compiler

Updated: 2026-12-22. **v0.5.2, the C target (`baked`, `types`): all 31 units landed, main `c363fe5d9`, release checks running** ([ADR-0030](decisions/0030-v052-c-baked.md) §11, [log](decisions/log-2026-12-21.md), [owed](owed-v052.md), [status](handoff/2026-12-21-v052-status.md)). **v0.5.1, `emit bash` and `emit env`, is released** ([ADR-0029](decisions/0029-v051-bash-env.md),
DECISIONS 705-720): tag `v0.5.1` at `a7315624`, published 2026-12-21 through the release workflow
([reply](handoff/2026-12-21-canon-reply-v051.md), [notes](handoff/2026-12-21-release-notes-v051.md), [log](decisions/log-2026-12-19.md)).
CI green on Linux, macOS and Windows. It reads `canon: "0.2"`. Not installed here: Louis downloads it. Misses: phase C benchmarks and one
reader ratio unproven on a quiet machine ([owed](owed-v051.md)). v0.5.0 and older: [releases.md](releases.md).
Louis follows the recommendations (2026-12-17): decide, log and report, do not ask. Memory rule: one heavy job at a time (log 12-20).

## Current focus

**Next:** the v0.5.2 release (ADR-0030 §11: phases A, B, C, X, real data, dry run, tag); then ADR-0031 (0.5.3, C data) right away, Louis's go given 2026-12-22 (its run opens with the test tooling's speed pass, log 12-21); the v0.5.1 run is done (19 planned units,
1 added, 26 CI fix units). v0.5 ran by the [start prompt](handoff/2026-12-01-v050-start-prompt.md) and ADR-0028 §0, §15, §16: 104 planned
units and 51 added, the last five inside the release (NIGHTLY-MUT, FORMULA-FINDS, XVET, BINBENCH-10X, JOIN-COMPAT; DECISIONS 700-704).
**In v0.5.0:** `emit bin`, `canon decode`, the `.cbin` format (`internal/binwire`), coded tables and typed ids, the Go and C++
record layout (presence bits), the Go, C++ and TypeScript binary readers (data mode reads only `.cbin`), a faster check and build.
**Read before v0.6:** the reply's "What stays owed" and [owed-v050.md](owed-v050.md) (179 rows, each ruled); DECISIONS 704's gap
(a join's later operand is not checked, owed 179); 703's bounds at 10×; the release's misses (the reply's "Recorded misses").
**Next for the Sovereign sessions:** the pin moved (Resource's pre-push and Scripts' `lib/canon_gate.sh` pin 0.2.0;
Resource `23d54ac6`); the v0.3 reply's migrations remain (Go: wiki 5, monitoring 3, trello 2 sites; TS: admin 1,
monitoring 3; Source: 70 `...FileFile` call sites; Resource: the `WindowIds.h` defines, `expect package` for its
`...Problems` workarounds).
**After v0.5:** v0.6 runtime values: Louis said yes (2026-12-21, [handoff](handoff/2026-12-21-sovereign-v06-go.md); the ADR is to write; [roadmap](handoff/2026-10-31-canon-roadmap-v02-v04.md)); the on-disk cache (Q3) and N1 parked. [Plan](plan.md);
[handoffs](handoff/README.md). `RD_PATCH` applies a diff before `make realdata-compile` (required before every tag, 394).

**Owed (v0.5.2 run):** [owed-v052.md](owed-v052.md). **Owed (v0.5.1 run):** [owed-v051.md](owed-v051.md). **Owed (v0.5 run):** [owed-v050.md](owed-v050.md), one line per item, each ruled.
**Owed:** ADR-0027 §24 and the v0.4 run's owed lines are each ruled in ADR-0028 §11-§12; what stays out is its §17. Parked: the cache's stat table,
`evalAnalysis` -> `KeptSelection`; M4 call (b) declined. Open: studio full reload.
**Documented limits:** `NoHook` is filled for the import closure only (ADR-0021 §2.5); MSVC at scale.
Environment: `internal/workspace` watch tests skip when inotify watches run out. Cloud: `apt-get install
libc++-18-dev libc++abi-18-dev`, `npm ci --prefix tools/tsc`; no systemd (caps by hand under `ulimit -v`).

## Milestones

M0-M5, post-M4, M1.5 done. M6: TS, C++ baked done; legacy C++ waits (Louis). M7 not started.
## What exists (committed)

spec + DECISIONS to 597 at the 11-24 pause (later rulings in the logs); `syntax`, `format`, `jsonsrc`, `wire`, `load`, `check`/`types`, `eval`/`eval/std`
+ `value`, `verify`, `lock`, `rules`, `ir`, `gen/json`, `gen/ts`, `gen/go`, `gen/cpp`, `gen/view`, `views`,
`i18n`, `conform`, `build`, `project`, `workspace`, `writelock`, `lsp`, `edit`, `api`, `cli`
(version/init/new/check/build/test/explain/fmt/guide/help/graph), `internal/testkit`, `tools/audit`.
`examples/features/pkgchecks` is the first `tests.txt`. Units: [m4-units.md](m4-units.md).

## Open Louis-calls

None blocking; both below are built or stopgapped as written.
- ADR-0027 §0's four calls (language 0.2; the 8,192-cell lookup limit refusing Resource's `column`; libFuzzer as a
  toolchain feature; Go `*R` parameters), defaults as written, plus two philosophy questions:
  [questions](handoff/2026-11-08-louis-questions-v040.md).
- ADR-0028 §0's thirteen calls and five philosophy questions, defaults as written (eager Go and C++ readers against
  the roadmap's lazy mapped ones; no string table; `data` mode's JSON loaders removed; `canon-fp v2`; the bench as a
  release gate; the constants room: the audit collision of 11-27, whose default now passes the audit as it stands):
  [questions](handoff/2026-12-01-louis-questions-v050.md).
- Q1 (runtime values as schema packages, v0.6): yes, 2026-12-21; v0.5.2's calls: [defaults taken](handoff/2026-12-21-louis-calls-v052.md).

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
