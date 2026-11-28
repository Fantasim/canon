# State — Canon compiler

Updated: 2026-11-28. **v0.3.0, lean generated code** ([ADR-0026](decisions/0026-v03-lean-generated-code.md)) is tagged
locally, not pushed: every §18 step passed ([final acceptance](decisions/log-2026-11-06.md#final-acceptance-adr-0026-18-step-8-2026-11-07)),
DECISIONS 430-516, [reply](handoff/2026-11-07-canon-reply-v030.md), release notes for `gh release create --notes-file`
in [handoff/2026-11-07-release-notes-v030.md](handoff/2026-11-07-release-notes-v030.md). **Louis pushes** `main` and
the tag; nothing is installed (0.2.0 stays in `~/.local/bin`). v0.2.0 (2026-11-02) was the trust release
([ADR-0023](decisions/0023-v02-trust-release.md)). The language stays `canon: "0.1"` until v0.4's LANG-02. Older
releases: [releases.md](releases.md). `main` is the only branch (unmerged agent branches under `refs/archive/`).

## Current focus

**v0.4, formulas** ([ADR-0027](decisions/0027-v04-formulas.md), decision-complete; language `canon: "0.2"`).
Resumed 2026-11-27: about 96 of about 108 ADR units are on `main`. This session landed 21: SYN-AMENDHEAD, EVAL-LITKEY,
LK-EX, EDIT-QUOTEBUILTINS, EX-MATH, EVAL-OPENRANGE, CHECK-SOMECASE, FILES-EVAL, CHK-COLLOUT, the template stack
(IR/GO/CPP/TS-TEMPLATES + EVAL-F32OPT), EX-CONTROL, EX-STRUCT, FILES-CHECK, EX-FORMULAS, GO-BELOW, EX-GUIDE, FILES-EDIT.
**Sovereign asks** ([asks](handoff/2026-11-13-sovereign-emit-asks.md)): ask 4 (computed `@files` segment) complete;
ask 1 (`emit cpp { mode: defines }`) in flight as one batch (CHECK/IR/CPP/CNF-DEFINESMODE, then BUILD-DEFINESMODE,
EX-DEFINESONLY); asks 2-3 answered with `canon.outputs` ([reply](handoff/2026-11-15-canon-reply-emit-asks.md)).
**In flight:** FUZZ-CORE (found three generator bugs, fixed in TS-LETPATHFOREIGN and CPP-OWED), CPP-OWED (with
IR-OWED), TS-LETPATHFOREIGN, F32-FOLDTEXT + CHECK-CONSTKEYFOLD, DRAFT-UNDOALL.
**Remaining:** FUZZ-V04, EDIT-WAYRECHECK, DIAG-VALUEQUOTE, LOAD-LETPATHKEY, GEN-TAUTOLOGY (decide at TIDY); then GUIDE,
TIDY, CLEANUP, LANG-02, and the §23 release with ADR §22's S4 gates.
**Resume from:** [log 11-28](decisions/log-2026-11-28.md) ("What remains", then every later entry), with
[log 11-27](decisions/log-2026-11-27.md); earlier: [11-22](decisions/log-2026-11-22.md), [11-23](decisions/log-2026-11-23.md).
The [11-24 pause](handoff/2026-11-24-v040-pause.md) and [v040-status](handoff/2026-11-23-v040-status.md) are superseded.
**Next for the Sovereign sessions:** the pin moved (Resource's pre-push and Scripts' `lib/canon_gate.sh` pin 0.2.0;
Resource `23d54ac6`); the v0.3 reply's migrations remain (Go: wiki 5, monitoring 3, trello 2 sites; TS: admin 1,
monitoring 3; Source: 70 `...FileFile` call sites; Resource: the `WindowIds.h` defines, `expect package` for its
`...Problems` workarounds).
**After v0.4:** Louis pushes and publishes; v0.5 binary data and v0.6 runtime values are direction
([roadmap](handoff/2026-10-31-canon-roadmap-v02-v04.md)); the on-disk cache (Q3) and N1 parked. [Plan](plan.md);
[handoffs](handoff/README.md). `RD_PATCH` applies a diff before `make realdata-compile` (required before every tag, 394).

**Owed:** what stays owed after v0.4 is ADR-0027 §24 (in [plan.md](plan.md)). Parked: the cache's stat table,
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
- Audit doctrine collision: DOCTRINE-code §1's 500-line cap vs `const-placement` (allowing `constants_<concern>.go`
  changes an audit rule): [log 11-27](decisions/log-2026-11-27.md#ts-templates-review-fail-on-an-evaluator-defect-new-unit-eval-f32opt).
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
