# State — Canon compiler

Updated: 2026-12-01. **v0.4.0, formulas and language 0.2** ([ADR-0027](decisions/0027-v04-formulas.md)) is tagged
at `5992542a`, **pushed and published** on 2026-12-01 at Louis's request (GitHub release v0.4.0, Latest, 5
archives + checksums): every §23 step passed ([final acceptance](decisions/log-2026-12-01.md)),
DECISIONS 517-603, [reply](handoff/2026-12-01-canon-reply-v040.md), release notes for `gh release create --notes-file`
in [handoff/2026-12-01-release-notes-v040.md](handoff/2026-12-01-release-notes-v040.md), `dist/` built and verified.
Nothing is installed: Louis installs 0.4.0 himself (0.3.0 stays in `~/.local/bin` until then).
Compiler 0.4 reads `canon: "0.2"` only. Older releases: [releases.md](releases.md).
`main` is the only branch (unmerged agent branches under `refs/archive/`).
**v0.5, binary data, is planned** ([ADR-0028](decisions/0028-v05-binary-data.md), proposed 2026-12-01, DECISIONS 604-678
reserved): it waits for Louis's go; nothing of it is built.

## Current focus

**v0.4, formulas** ([ADR-0027](decisions/0027-v04-formulas.md); language `canon: "0.2"`, LANG-02 `a7f69aed`).
**Every unit is on `main`** (2026-11-30): all ADR units, the owed units, TIDY (the log's list and ADR §22.2's rows:
GEN-TAUTOLOGY, TIDY-E9008, TIDY-EDITNITS, TIDY-FIXEDLOCALS, LOAD-LETPATHKEY, TIDY-NITS, TIDY-IR), CLEANUP and LANG-02;
DECISIONS 598-602 written. Gates b39-b46 green; gates now run internal/ir and internal/gen/cpp alone
(`/var/tmp/canon-v040/gate.sh`): under load both can exceed `make check`'s 30-minute timeout.
**Now:** v0.4 is released; Louis installs; Scripts' canon-bump moves the pin to v0.4.0 with Resource's one-line
`canon: "0.2"`. **v0.5 is decided whole in ADR-0028** (104 units in 26 waves; the encoding `canon-bin/1` and
`spec/BINARY.md`, `emit bin`, coded tables and `canon-fp v2`, three readers, ADR-0027 §24 and the v0.4 run's owed lines
ruled, 7 bugs found while planning fixed). To start it: [start prompt](handoff/2026-12-01-v050-start-prompt.md).
**Resume from:** [log 12-01](decisions/log-2026-12-01.md).
Earlier: [11-28](decisions/log-2026-11-28.md), [11-27](decisions/log-2026-11-27.md).
**Next for the Sovereign sessions:** the pin moved (Resource's pre-push and Scripts' `lib/canon_gate.sh` pin 0.2.0;
Resource `23d54ac6`); the v0.3 reply's migrations remain (Go: wiki 5, monitoring 3, trello 2 sites; TS: admin 1,
monitoring 3; Source: 70 `...FileFile` call sites; Resource: the `WindowIds.h` defines, `expect package` for its
`...Problems` workarounds).
**After v0.5:** v0.6 runtime values are direction ([roadmap](handoff/2026-10-31-canon-roadmap-v02-v04.md)); the on-disk cache (Q3) and N1 parked. [Plan](plan.md);
[handoffs](handoff/README.md). `RD_PATCH` applies a diff before `make realdata-compile` (required before every tag, 394).

**Owed (v0.5 run):** [owed-v050.md](owed-v050.md), one line per item, each ruled.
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
- Q1 (runtime values as schema packages, v0.6) waits for his yes.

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
