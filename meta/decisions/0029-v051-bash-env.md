# ADR-0029 — v0.5.1, the `bash` and `env` emit targets: every decision, and how the run builds it

Date: 2026-12-14. **Status: accepted** 2026-12-19 (Louis, 2026-12-19: "Can you start the adr 0.5.1 ?"; S1 numbered its tags
DECISIONS 705-713, [log](log-2026-12-19.md)). Proposed 2026-12-14 (Louis, 2026-12-14: "Would that take time to add support for C langage and bash
(bash to some extend of course but like having some config in bash would be a decent help i guess for people)"; then
"do 0.5.1 0.5.2 0.5.3" and "Write the 3 adr now"). It does not run before the v0.5.0 tag and Louis's go; until then
nothing it describes touches `main`, the gate worktree or the v0.5.0 run (Louis, 2026-12-14: "take care to not disturb
anything going on currently on the dev of 0.5.0").

**Scope.** Two new emit targets and nothing else: `emit bash` writes one file a bash script sources, `emit env` writes
one `.env` file that Docker, docker compose, systemd and the dotenv libraries read. Both are data emitters over the
values a package already evaluates; no type, function, decoder, runtime or encoder is generated. One new package,
`internal/gen/sh`, writes both; one new companion document, `spec/SHELL.md`, owns both (§3).

Designs are the orchestrator's (technical calls are its own, DECISIONS 207). They come from two read-only research
passes (opus) of 2026-12-14 over `main` at `17c66806` (the worktree `adr-v05x-c-sh`), and over the real project built
with that compiler in `/var/tmp/canon-05x-plan/measure/` (`DONE` reads `exit=0`): **P1** designed both targets and
measured them with a prototype emitter, a quoting fuzzer against real shells and a differential of nine env readers
(`/var/tmp/canon-05x-plan/P1/`, report
[P1-bash-and-env.md](../handoff/2026-12-14-v05x-inputs/P1-bash-and-env.md)); **P4** mapped every place in the code and
the documents that knows the list of targets, and planned the gates and units
([P4-integration-and-units.md](../handoff/2026-12-14-v05x-inputs/P4-integration-and-units.md)). Where the two disagreed,
the orchestrator's rulings decide ([rulings.md](../handoff/2026-12-14-v05x-inputs/rulings.md), sections A and B;
"ruling Bn" in this text names one of them). Every file:line reference below was re-read on `17c66806` while this ADR
was assembled; the discrepancies found between the passes and the repository are listed in §13.

ADR-0030 (0.5.2, C baked and types) and ADR-0031 (0.5.3, C data over `canon-bin/1`) follow this one; the three run in
that order (ruling A3). D-TARGETLANG and D-POINTREL, which serve all three, live here (ruling A1).

This ADR extends DECISIONS 229 (copies), 356 (strays, to `#` markers) and 394 (real data, two new unit kinds); follows
25, 200, 202, 305, 308, 319, 320, 326, 344, 546, 638, 642 and 643; applies 422, 452 and 617; and writes one in-place
note on 201.

**Review and rulings.** The assembled text was reviewed (spec-reviewer, opus) and failed (1 CRITICAL, 8 MAJOR, 20
MINOR); every finding is applied here. The orchestrator then ruled every open point of the first draft
([rulings.md](../handoff/2026-12-14-v05x-inputs/rulings.md) §E, and its rulings on the review): §13.2 keeps a one-line
record of each, and the body states the rule.

## 0. How to run this ADR

**The rulebook is ADR-0028 §0** ([0028-v05-binary-data.md](0028-v05-binary-data.md)): its bullets (the ADR is
decision-complete; readings and the failing-test-first rule; the fallback for a small question; a real gap; the bar for
a new bug; philosophy questions only to Louis), its additions 1-10 and its list of what a high-effort orchestrator
still gets wrong, together with §15.1's rules and caps, §15.3's integration rules and §16's release discipline. They
bind this run as written there. Read them, then this section, which states only the differences.

1. **DECISIONS numbers are assigned at S1, not here** (ruling A2). This ADR names its items by tag only (§1's table).
   On `17c66806` the last item is 688; 689 is BIN-HELDCHAIN's, and the v0.5.0 run is still taking numbers. S1 numbers
   this ADR's tags after the then-last item, in §1's order, and writes the number, never the tag. The file number 0029
   is provisional the same way: if the v0.5.0 run takes it, this file is renamed at the merge.
2. **File:line references** are from `17c66806`. They locate; they do not bind. TIDY-V05 and CLEANUP of the v0.5.0 run
   will move code before this run starts: find the construct by name.
3. **Measured numbers** come from P1's tree (`/var/tmp/canon-05x-plan/P1/`) and P4's probes (`/var/tmp/canon-05x-plan/P4/`).
   `/var/tmp` ages files out. Every unit builds from this text, so a missing probe changes nothing, with one exception
   now closed: the exact rule-B probe values existed only in P1's generator, so they were regenerated while applying
   the review and committed beside this ADR as `meta/handoff/2026-12-14-v05x-inputs/ruleb-values.txt` (§5.1). A number this
   ADR uses to decide something (§2) is re-checked by the unit that builds on it; a reversal stops that unit.
4. **The gate scripts** live in a new directory, `/var/tmp/canon-v051/`: S0 copies `heavy.sh`, `gate.sh`, `land.sh`,
   `status.sh` and `common.txt` from `/var/tmp/canon-v050/` as v0.5.0's release left them, rewrites their paths to
   `canon-v051`, and adds `CANON_REQUIRE_SHELL=1` to every VERIFY line of `common.txt`. There
   is a light S4 after BUILD-SH (§8.2), so S0 writes a short `s4.sh`. The owed list is `meta/owed-v051.md`, the status file
   `meta/handoff/<date>-v051-status.md`, the logs `meta/decisions/log-<date>.md`.
5. **The new environment switch** is `CANON_REQUIRE_SHELL` (ruling B2). Like `CANON_REQUIRE_CXX` and `CANON_REQUIRE_TS`
   (`internal/testkit/cxx/config/config.go:15`, `internal/testkit/tsc/config/config.go:6`), it turns a missing shell
   from a skipped test into a failed one; `make check` exports it (`Makefile:31-33` today exports the other two), and
   every builder's VERIFY line carries it through `common.txt`.
6. **Re-checked after the v0.5.0 tag, before S1** (ruling A3, P4 §5), each logged:
   - the DECISIONS numbering (point 1) and the ADR file number;
   - the constants room: `internal/ir/constants.go` is 489 of 500 lines and `internal/check/constants.go` 458 on
     `17c66806`; recount both after TIDY-V05 and CLEANUP, and drop ROOM-IR-051 if `ir` has room for about 15 lines;
   - every file:line reference of §4's integration table, re-anchored after TIDY-V05 and CLEANUP;
   - the guide: v0.5.0's GUIDE unit writes `changes.md`'s "What 0.5 changes"; GUIDE-SH appends "What 0.5.1 changes"
     after it;
   - v0.5.0's owed list (`meta/owed-v050.md`): a line naming `build`, `check` or `ir` code this run touches is read
     before the unit that touches it;
   - the gate scripts as v0.5.0's release left them (point 4);
   - **the `binwire` defect P5 found** (ruling D6; reported to the v0.5.0 run): if `internal/binwire/decode_chunk.go:37`
     still passes the untyped `0` (`refuseAt(vRowLength, int64(d.cur.pos), 0)`) at the tag, BIN-FNSROWLEN (§8.3) is
     the first unit of this run; if the v0.5.0 run fixed it, the unit is dropped and the drop logged.
7. **Every open point is ruled.** §13.2 records the orchestrator's ruling on each point the first draft left open; the
   body states the rule. A new question found by the run follows ADR-0028 §0's fallback and gap rules.
8. **The bug bar** is ADR-0028 §0's, extended for this release: fixed in 0.5.1 is also a `bash` file whose sourcing,
   in a shell SHELL.md §9 supports, leaves a variable holding other bytes than SHELL.md says, sets a name SHELL.md does
   not list, or runs anything; and an `env` file that a reader SHELL.md §9 lists as verified reads as other bytes.
9. **Tiers** follow ADR-0028 §0 addition 6; §8's table applies it to every unit.

## 1. Context and scope

- **What 0.5.1 is.** A point release after v0.5.0 that adds two emit targets, `bash` and `env` (ruling B1), written by
  one new package `internal/gen/sh` (package `shgen`, ruling B2) from stage-E rules in `internal/ir`, specified by one
  new companion document `spec/SHELL.md` (ruling B3). A script gets the package's configuration as shell variables
  (`. ./config.sh`, then `$CONFIG_SERVER_PORT`, `${ITEMS_LABEL[$id]}`); a container or a unit file gets it as an
  environment file (`--env-file app.env`, `env_file: .env`, `EnvironmentFile=`).
- **What it is not.** No reader: nothing parses a shell or env file back. No encoder: writing data from the consumer's
  program stays v0.6's (ruling A5, flagged for Louis, §11). No new language construct: the language stays
  `canon: "0.2"` (§7, D-TARGETLANG). No change to any existing output: every byte `canon` 0.5.0 writes, 0.5.1 writes
  alike (D-POINTREL). No other shell: zsh, fish, csh, PowerShell and a POSIX-arrays form are out (§10).
- **Why these two words.** `bash`, because a file that holds a collection uses bash arrays, and the word says what
  reads it; a file that holds no collection is POSIX sh, and that is promised and tested in dash and busybox ash, so a
  POSIX `sh` user has a path without a third target (ruling B1, SHELL.md SH-21). `env`, because that is the file's name
  in every reader it serves; it is a contextual keyword only after `from` (`internal/syntax/constants.go:405`), never in
  an `emit` target position.
- **Size.** 20 planned units (§8): 5 opus, 15 sonnet, BIN-FNSROWLEN and ROOM-IR-051 conditional; about 39-53 active
  hours with S4 and the release, S0-S2 apart (§8.6).

| # | Item | § | DECISIONS | Amends, extends, follows | Units (§8) |
|---|---|---|---|---|---|
| 1 | `emit bash`: one file per copy, what it selects (public `const`s and `let`s), in what order, its header lines, its cost warning | 3 (SH-01-SH-07, SH-25), 4 | D-SHEMIT | extends 229; follows 319 (`valuesEmpty`) | CHECK-SHEMIT, IR-SHPLAN, GEN-SH, API-SH, CLI-SH |
| 2 | `emit env`: the same selection, scalars and records only, written for dotenv readers; never sourced | 3 (SH-01-SH-07, SH-23, SH-24) | D-ENVEMIT | none | CHECK-SHEMIT, IR-SHPLAN, GEN-SH |
| 3 | Names: `prefix` + upper-snake of the declaration and of each field's wire name; collisions and reserved names in stage E | 3 (SH-14-SH-18) | D-SHNAMES | follows 202; applies WIRE §5.5.2 and API.md E34 | IR-SHPLAN, EDIT-SHEMIT |
| 4 | Shell forms: which types have one, per target; every refusal names its way out | 3 (SH-08-SH-13) | D-SHFORMS | follows 305, 308, 320 | IR-SHPLAN, GEN-SH |
| 5 | Quoting: `'…'` with `'\''`, element-wise arrays, the POSIX subset | 3 (SH-19-SH-22) | D-SHQUOTE | none | GEN-SH, GEN-SH-RUN |
| 6 | Ownership: the `#` marker, `.env` names, strays | 3 (SH-05), 4.4 | D-SHOWN | extends 356; the marker is 326's form | BUILD-SH, PROJECT-SHTPL |
| 7 | Trust: real shells as the oracle, the round trip against `emit json`, the fuzz targets, `CANON_REQUIRE_SHELL`, the real-data kinds | 5 | D-SHTESTS | extends 394; follows 200 | TESTKIT-SHELL, GATE-SH, GEN-SH-RUN, GOLDEN-SHRUN, PROGEN-SH, REALDATA-SH |
| 8 | A new emit target is additive: the language stays `canon: "0.2"` (serves 0.5.1-0.5.3) | 7.1 | D-TARGETLANG | applies 422, 452, 617 | none |
| 9 | What a point release may change and must pass (serves 0.5.1-0.5.3) | 7.2, 9 | D-POINTREL | follows 25, 344, 394, 546, 638, 642, 643 | the release (§9) |
| 10 | The run and the release | 8, 9 | none | none | S0-S2, S4, BIN-FNSROWLEN (ruling D6, conditional), DIAG-SH, ROOM-IR-051, EX-SHELL, GUIDE-SH, CLEANUP-051 |

**DECISIONS items of this ADR, in the order S1 numbers them** (point 1 of §0): D-SHEMIT, D-ENVEMIT, D-SHNAMES,
D-SHFORMS, D-SHQUOTE, D-SHOWN, D-SHTESTS, D-TARGETLANG, D-POINTREL. Their texts are in §3.4, §4.8, §5.7 and §7.3. S1
also writes one in-place note on DECISIONS 201, whose v0.5 note lists the targets `BuildOptions.Targets` accepts:
"Note (v0.5.1): bash and env join the list (API.md §13.1 B1b)." No existing item is amended.

**Frozen contracts touched** (IMPLEMENTATION-PLAN §4; ruling A6), each additive, under §4's review rule ("A change
after M0 needs a pull request from the owner, approved by the owner of every consuming package", `spec/IMPLEMENTATION-PLAN.md:160-161`),
as `TargetBin` was in v0.5 (§4.5's line "Target gains TargetBin (§4 review rule)", `:545`):
- `ir.Target` gains `TargetBash` and `TargetEnv`, appended before `targetCount` (`internal/ir/constants.go:6-15`), so
  no existing value moves;
- `ir.Emit` gains `Prefix string` (`internal/ir/ir.go:179-192`), the typed `prefix` option of the two targets;
- `ir` exports the shell name plan, `PlanShellNames(p *Package, e *Emit) *ShellPlan`, in the style of `PlanCppNames`
  and `PlanGoNames` (`internal/ir/cppplan.go:42`, `internal/ir/goplan.go:79`), so the generator writes exactly the
  selection and the names stage E has judged; its Go shape is §4.2's;
- the public `api` gains `TargetBash` and `TargetEnv` (`api/constants.go:146-155`) and B1b's list (API.md §13.1). This
  is additive under §4's review rule; `api/canon.go` is not edited (ruling A6). CLAUDE.md lists a change to a frozen
  contract outside §4's review rule as Louis's: flagged in §11, default as written.

The reviews: IR's owner and the owners of every consumer of `ir.Target` and `ir.Emit` (GO, CPP, TS, VM, API;
IMPLEMENTATION-PLAN §5.1) read IR-SHPLAN's contract lines; API's owner reads API-SH's. The spec-reviewer checks both
against this section.

## 2. What was measured first

Every number is from P1's tree (`/var/tmp/canon-05x-plan/P1/`, file named per row; P1's report §11 lists every
command) or from P4's probes, on `main` at `17c66806` and on the real project built with it. **The machine was shared
and loaded**: P1 ran under `nice -n 19`, at most two jobs at once, at a one-minute load of 9-11 ("treat CPU figures as
±20%", P1 §0); P4's compile probes ran at a load of about 15. Read the counts, bytes and RSS; read CPU as ±20%.

| Measurement | Result | What it decided |
|---|---|---|
| The real project, built with the `17c66806` compiler with two `emit json` files added (`canon build items services.admin`, `build1.log`) | exit 0, 20.09 user-s, 1,749,572 KB peak; `items.items` 7,696 rows × 90 leaves, `items.itemTexts` 21,287 rows × 5 strings, three `services.admin` values (P1 §1) | the base of every cost below |
| Public declarations of the real project (P1 §1) | 5,550 public `const`s (194 of them collection or record literals), 467 public `let`s; `services/common/auth/auth.canon` holds 26 scalar `const`s and no `let` | the selection includes `const`s (SH-04); the default is every public `const` and `let` |
| The quoting, fuzzed against real shells: four passing runs (`fuzzq-seed7.txt`, `fuzzq-seed11.txt`, `fuzzq-elements-seed31.txt`, `fuzzq-docker-elements.txt`) | 1,008,000 hostile strings in 45,300 shell runs (bash 5.3.9 in `C`, `C.UTF-8`, `en_US.UTF-8`, `zh_CN.GBK`, `zh_TW.BIG5`, `ja_JP.SJIS` and `--posix`, the `en_US.UTF-8` run alone sourced twice inside a function; dash; busybox sh; in docker bash 5.1.16 (twice inside a function), bash 5.2.37, dash 0.5.12; `fuzzq-seed7.txt` is transcribed from the run's terminal): **0 mismatches, 0 commands run** (P1 §4.2) | SH-19: one quoting, `'…'` with `'\''` |
| Two mutant quotings (`"…"` with `\"`; `'…'` unescaped), `fuzzmut/` | 168 of 168 shell runs fail each; 5 and 4 sentinel files created (P1 §4.2). **Reported by P1, result files not kept**: `fuzzmut/` now holds the failing files and 4 sentinel files, no summary | the oracle bites; the fuzz targets carry the same mutant check (§5.3) |
| bash 5.1.16 (`mssql/server:2022`, Ubuntu 22.04) on compound array assignment, exhaustive over the 258 strings of length 1-3 over `{\x01, \x7f, a, ', \, \x02}` (`ctlesc/`) | compound list and compound associative: **24 of 258 wrong** (a `\x01` before `\x01` or `\x7f` dropped); element-wise and scalars: 0 (**reported by P1, result files not kept**: the count is from the terminal; `ctlesc/` holds the generator, the readers and the inputs); bash 5.2.37 and 5.3.9: 0 (P1 §4.2); the docker fuzz with compound arrays: 4 of 60 runs fail on bash 5.1.16 (`fuzzq-docker-compound.txt`) | SH-20: arrays are assigned element by element, never compound (ruling B9) |
| Nine env readers, 149 character probes at the middle, start and end of a value (`envprobe-chars.txt`) | at an end, every refused class has a non-shell reader that reads it otherwise; inside a value, a tab, `"`, `'`, the backtick and U+0085 are read alike by all seven non-shell readers (`envprobe-chars.txt:7, 22, 85, 100, 106`); other C0 controls than the tab, DEL and C1 controls other than U+0085 were not probed (P1 §4.3) | rule B's refused characters, a strictest-option set (SH-23) |
| Rule B over seven non-shell readers (`envprobe-loose.txt`) | 310 accepted values read back identically by Docker `--env-file`, compose `env_file`, systemd `EnvironmentFile=`, node dotenv 16.6.1 and 17.3.1, godotenv v1.5.1, gotenv v1.4.1; dash and bash read 246 of them otherwise, and sourcing them created **32 files** through `>` (P1 §4.3) | rule B (ruling B8); "never source an env file" in SHELL.md's first paragraph |
| Rule A (also sh-safe) over nine readers (`envprobe-accepted.txt`) | 409 accepted values read alike by all nine, no command run (P1 §4.3) | the rejected alternative (§10) |
| Both rules over every string of the real values (`envstat.txt`) | `itemTexts` (95,245 strings): rule A accepts **18.2%**, rule B 96.2%; `items` (568,433): both 100.0%; `reviewLimits` 21.8% / 99.8% (P1 §4.3) | rule B: rule A refuses four in five real label strings (ruling B8) |
| Line length (`probe/L65535.env`-`L65537.env`) | a 65,535-byte line is read by every reader; at 65,536 Docker refuses the file (`bufio.Scanner: token too long`) and gotenv drops the variable (P1 §4.3) | SH-24: a line is at most 65,535 bytes |
| Sourcing cost, bash 5.3.9, min of 3 (`measure-elements.txt`, `measure-assoc.txt`, `measure-flat-*.txt`) | `itemTexts` element-wise 8,201,296 B, **0.32 s**, 26,564 KB; compound 0.83-1.06 s, 36,120-36,440 KB; flat scalars 0.34 s in bash and **23.04 s in dash**. `items` element-wise 35,782,200 B, **2.10 s**, 119,904 KB; compound 3.37-3.90 s, 111,336-112,836 KB; flat 2.09 s, **215,492 KB** (P1 §6; an empty shell is 7.9-8.2 MB) | element-wise arrays; no flat "key in the name" form (§10) |
| Lookups on `items` (`lookup.sh`) | one cell 100,000 times: associative 0.25-0.46 s against a 0.22-0.29 s assignment baseline, flat `${!n}` 0.66 s; one pass over 7,696 keys 0.045-0.066 s (`measure-assoc.txt`; P1 §6 rounds it to 0.04-0.06) | lookup is never the cost; sourcing is |
| Scaling, synthetic tables (`measure-scale.txt`) | linear: 10,000 cells 0.03 s; 100,000 cells 0.37 s and 24 MB; 1,000,000 cells 3.50-3.95 s and 166-202 MB; 3,000,000 cells 11.63 s and 609 MB (compound form); element-wise 2.5-3.0 µs per cell on the real tables (P1 §6) | SH-25: a warning past 100,000 array elements per file, never an error |
| ShellCheck 0.11.0 on the real outputs (`measure-assoc.txt`) | `items` file: **292.6 user-s and 11.9 GB**; `itemTexts`: 44.2 s and 2.3 GB; every file without a directive gets SC2148 and SC2034, literal data SC1003, SC1112, SC2016, SC2088 (P1 §5) | line 2 `# shellcheck shell=bash disable=all`; ShellCheck in no gate (ruling B4) |
| An empty associative key (P1 §2.3) | `declare -gA A=(); A['']=x` gives `bash: A['']: bad array subscript`, and the rest of the command does not run | the `emptyKey` refusal (SH-25's table) |
| Re-sourcing (`probe/ro.sh`, `probe/v1.sh`, `probe/v2.sh`) | a `readonly` variable fails a second source and aborts under `set -e`; a value whose shape changed (list to map) fails to re-source without `unset`, and re-sources exactly with it (P1 §7) | no `readonly`; `unset N` before every array (SH-20, SH-22) |
| A scalar assigned over an array (this assembly, bash 5.3.9) | `declare -ga N=(); N[0]=a; N[1]=b; N=x` leaves `N=([0]="x" [1]="b")`; over an associative array, `M=x` adds the key `0` | a file sourced over one in which a name had another shape is exact only for names that kept their shape (SH-10, SH-20) |
| `. file` without a `/` | dash and `bash --posix` search `PATH` and found nothing until called as `. ./file` (P1 §5) | the guide and SHELL.md §10 write `. ./config.sh` |
| P4's probe of the gate cost (P4 §3.1) | a shell run takes 3-10 ms (an estimate); the whole addition to `make check` under 30 s, ShellCheck included | §5.6's cost; ShellCheck is now out (ruling B4) |
| Integer range [reading] | TYPES.md §7.2 limits `UInt64` to `0..=9223372036854775807` and every integer is a signed 64-bit `Int` in expressions; `value.Int` holds an `int64` (`internal/value/scalar.go:27-31`) | P1's `int64` refusal cannot fire and is dropped (§13, D1) |

## 3. `spec/SHELL.md`: what the two files hold (DECISIONS D-SHEMIT, D-ENVEMIT, D-SHNAMES, D-SHFORMS, D-SHQUOTE; extends 229; follows 202, 305, 308, 319, 320)

### 3.1 Decision

1. **A new companion document owns both targets** (ruling B3). P1's rules run past P4's 150-line threshold for a WIRE.md
   section, so they live in `spec/SHELL.md`, as BINARY.md owns `canon-bin/1`; WIRE.md gains pointers only (§6).
2. **One rule for shapes** (P1 §2.1): a shell file holds names bound to scalars; records only add `_`-joined name
   segments; `bash` adds one array level. Everything else has no shell form and is refused at the type level in
   stage E, naming its way out (DECISIONS 305). Rejected: a silent skip of what has no form; one emit per value (a
   script sources one file); flattening collections into `env` values with a separator (the separator and its escaping
   would be a convention Canon picks silently; a `String` `let` built with `join` makes it visible); keys mangled into
   names (the "flat" form: names would depend on the data, dash sources it in 23.04 s against 0.34 s, bash's RSS
   doubles on `items`, §2).
3. **The selection includes `const`s** (P1 §2.1): the configuration of a service is often only constants (`auth.canon`:
   26 `const`s, no `let`). Default: every public `const`, then every public `let`, each in declaration order (CODEGEN
   §2.7's section order, constants before values); `values` may name either, for these two targets only.
4. **Scalars**: `Bool` as `true`/`false` (P1 open point 12), integers in decimal, floats in WIRE §7.2's text, `Duration`
   as integer milliseconds (open point 2: lossless and arithmetic-friendly; Canon's text form `1m30s` cannot be
   computed with, seconds lose precision), enums as their wire value (never the code), refs as their key, `none` as
   `unset` in bash and no line in env.
5. **Names** (ruling B6): `prefix` + WIRE §5.5.2's `upper_snake` of the declaration's name and of each field's **wire
   name**, so a field renamed by `canon edit` keeps its shell names (API.md E34 gives it its old wire name). P1
   proposed Canon names; the ruling chose wire names. No default prefix (an env file is an interface whose names its
   reader fixes: a Docker image wants `POSTGRES_DB`); no `@bash(name:)` override (open point 5, §10).
6. **One quoting for bash** (P1 §4.1): `'…'`, each `'` written `'\''`, numbers and booleans bare. Proven on 1,008,000
   hostile strings with zero mismatches and zero commands run (§2). Arrays are assigned **element by element**, never
   by compound assignment (bash 5.1.16 corrupts compound assignments, §2; ruling B9).
7. **env values follow rule B** (ruling B8): unquoted; refused unless the seven non-shell readers read the same bytes.
   The file is never to be sourced, and SHELL.md says so in its first paragraph. Rejected: rule A (also sh-safe), which
   refuses 81.8% of the real label strings (§2); an option `sourceable: true` (two rules behind one target).
8. **A warning, never an error, past 100,000 array elements in one bash file** (open point 10): the size is the
   consumer's choice and `emit bin` is Canon's large-data answer. Rejected: an error past 1,000,000 (nothing breaks
   there; it is slow).
9. **The floor is bash 4.2** (ruling B9), stated "from the documented constructs, run on 5.1, 5.2 and 5.3 only". No
   version guard is written (open point 6).
10. **P1's `int64` refusal is dropped**: every Canon integer fits a signed 64-bit integer (TYPES.md §7.2 limits
    `UInt64` to `0..=9223372036854775807`), so the refusal could never fire (§13, D1).

### 3.2 Spec text: `spec/SHELL.md` (new; applied verbatim by S1)

The document below is final wording. Its §11 names the codes by meaning. S1 writes it with the placeholders
"(new, numbered at S2)"; S2, which writes the ERRORS.md rows (§3.5) and numbers the two new codes, replaces each
placeholder in SHELL.md in its own commit.

````markdown
# Canon shell and env files

Status: **normative** companion of [SPEC.md](../SPEC.md). Defines the files `emit bash` and `emit env` write: which
values they hold, the names and forms of their variables, the quoting, and what a reader may rely on.

**An env file is never sourced.** `emit env` writes a file for Docker `--env-file`, docker compose `env_file`, systemd
`EnvironmentFile=` and the dotenv libraries (§9). Its strings are not quoted for a shell: `. ./app.env` or
`set -a; . ./app.env` in sh or bash runs or redirects whatever a value's space, `;`, `&`, `|`, `<` or `>` says. A shell
script reads the file of `emit bash`.

Owned rules: SH-01..SH-26.

Related documents:

| Document | What this document assumes from it |
|---|---|
| [WIRE.md](WIRE.md) | the values written (§5); wire names and the `upper_snake` conversion (§5.5.2); enum wire values (§5.3); number text (§7.2); map keys (§5.8); refs, assets, unions and dependent types (§5.9) |
| [CODEGEN.md](CODEGEN.md) | the typing of emit options, copies, templates and `out` rules (§2.1); output files, markers, ownership and strays (§2.3, §2.4); declaration order (§2.7); `E8005` and `E8011` (§3.5) |
| [LOCK.md](LOCK.md) | retired entries in every output (§7) |
| TYPES.md | integer and `Duration` ranges (§7.2) |
| [API.md](API.md) | a field renamed by `canon edit` keeps its wire name (E34); generated names follow a rename at the next build (E36) |
| [ERRORS.md](ERRORS.md) | the messages of §11's codes |

Words: **must** and **is an error** are requirements. A code in brackets is the diagnostic emitted when a requirement
is broken; §11 lists them.

## 1. Terms

- **Selection**: the declarations an emit writes (SH-04).
- **Shell form** of a type at a name `N`: the variables a value of that type writes, with their names (SH-08).
- **Leaf**: a scalar reached from a declaration through record fields, and at most one collection (SH-08).
- **Name**: a full variable name the file writes, its prefix included (SH-14).
- **Element assignment**: one line `N[i]=…` or `N['k']=…` (SH-20).

## 2. The emits

**SH-01. Declaration.**

```
emit bash { out: "<file>.sh", values: [d1, d2, …], prefix: "<PREFIX>" }
emit env  { out: "<file>.env", values: [d1, d2, …], prefix: "<PREFIX>" }
```

- Options: `out` (required, `E8009` `missing`), `values` and `prefix` (optional). Any other option, `mode` included, is
  `E8003` `option`. The options are typed as CODEGEN.md §2.1 types every emit's: nothing in them is evaluated or
  resolved in scope; `prefix` is a constant string (`E1132` for an interpolation, `E8009` `kind` for another kind of
  value); an option given twice is `E8009` `optionTwice`.
- A package has at most one `emit bash` and one `emit env` (`E8002` `once`, CODEGEN.md §2.1).
- `out` is a constant string, or a root name with a `bash` or `env` template of `out_templates` (CODEGEN.md §2.1,
  "Templates"), or a non-empty list of them. Each entry is a copy (CODEGEN.md §2.1, "Copies"; DECISIONS 229): the same
  file, byte for byte, written at that place. Every rule of CODEGEN.md §2.1 and §2.4 that judges an `out` entry judges
  each entry once expanded: `outChars`, `outEmpty`, `outRoot`, `outTemplate`, `outQuoted`, `E8152`, `E8026`, `E8027`,
  `E8028`, absent and consumer roots, and ownership (SH-05).

**SH-02. File names.** The last segment of each `out` entry, once expanded:

- `bash`: ends in `.sh`, has at least one character before it, and does not start with `.` (`config.sh`) [`E8009`
  `shOut`]. A hidden file escapes the stray scan (below), and a script's file has no reason to hide;
- `env`: is `.env`; or `.env.` followed by one or more of `A-Z a-z 0-9 _ -` (`.env.production`, compose's
  convention); or ends in `.env`, has at least one character before it, and does not start with `.` (`app.env`)
  [`E8009` `envOut`]. `.env` and `.env.<word>` are the exception because they are the names their readers look for.

The forms are case-sensitive, as CODEGEN.md §2.1's `.ts` is: `App.ENV` is `envOut`. A template of `out_templates`
(GRAMMAR.md §7.1) has two placeholders (`internal/project/constants.go:136`): `{dir}`, the package path with `.`
replaced by `/`, and `{dotted}`, the package path as written (`internal/project/templates.go:53-54`). A package path's
segments are identifiers, so `{dir}` expands to identifiers and `/`, `{dotted}` to identifiers and `.`, and neither
starts with `.`. The template's last segment is judged on its fixed text, a placeholder standing for one or more of
those characters and **never supplying an ending**: a `bash` template's last segment ends in `.sh` written as text
after at least one character (`{dotted}.sh`); an `env` template's is `.env` or `.env.<word>` written as text, or ends
in `.env` written as text after at least one character (`{dotted}.env`). Otherwise it is `E1019` `sh` or `env`:
`{dir}` alone is refused, and so is `{dotted}` alone, even for a package whose last segment is `env` (`config.env`
would expand to a valid name), since one template serves every package under its root. Each `out` entry's expansion
is then judged as above (`E8009` `shOut`, `envOut`).

A file named `.env` or `.env.<word>` is hidden. `canon build` writes and owns it as any other output (SH-05), and never
takes it for one of its own staging files (whose names end in `.canon-tmp`). The stray scan of CODEGEN.md §2.4 skips
hidden files, so a `.env` that no emit writes any more is never reported (`E8029`, `W8030`): delete it by hand.

**SH-03. `prefix`.** A constant string, `""` (the default) or matching `^[A-Z][A-Z0-9_]*$` [`E8009` `prefix`]. It is
prepended to every name as written, so the user chooses the separator: `prefix: "RS_"` gives `RS_CONFIG_SERVER_PORT`.
Upper case because every name SH-14 derives is upper case: a prefix of the same case keeps one convention in the
file, never starts with a digit, and holds no character a reader of §9 refuses in a name.

**SH-04. Selection.**

- `values` lists public top-level `let`s **and `const`s** of the package, each once [`E8009` `valuesTwice`]; a name
  that is neither is `E8009` (`shellValues`), and an empty list is `E8009` `valuesEmpty`: omit `values` to mean every
  declaration (DECISIONS 319). For every other target `values` lists `let`s only (CODEGEN.md §2.1).
- Without `values`, the selection is every public `const`, then every public `let`, each in declaration order
  (CODEGEN.md §2.7: files of the package in byte order of their path, then source order). With `values`, its order.
- Never written: types, functions, `$fns` and the `$` results of export functions, `input` fields (they have no value
  in the build, WIRE.md §5.5.4), `local` declarations. `@deprecated` fields are written.
- A selected declaration may hold records, enums and refs of other packages. The file holds data and never a type, so
  those packages need no emit of this target (no `E8004`).
- **An emit that writes nothing is refused** [`E8009` `shellEmpty` (new variant), at the target word; the way out is
  to remove the emit], as `E8009` `textEmpty` and `definesEmpty` refuse theirs (DECISIONS 25). "Writes nothing" is
  judged on types, never on values, by `check` from the declarations' types: the emit's name plan (§5) holds no name,
  because the package has no public `const` or `let`, or because every selected declaration's form writes nothing (a
  record whose every field, recursively, is an `input`). A type-level refusal wins: `check` counts every other
  declaration as writing a name, so a declaration SH-13 refuses gives its `E8019` (or `E8151`) alone, never
  `shellEmpty` too. An emit whose plan holds names writes them whatever the values: an `env` emit whose values are all `none` writes its header line
  alone.

## 3. The file

**SH-05. Header lines and ownership.**

- Line 1 of both files: `# GENERATED by canon from <dir>/. DO NOT EDIT.`, `<dir>` as CODEGEN.md §2.4 says (the package
  directory relative to the project root, `/`-separated). It is the form of `canon.outputs`' marker (DECISIONS 326).
  Every reader of SH-26 reads it as a comment.
- Line 2 of a `bash` file: `# shellcheck shell=bash disable=all`. A data file has nothing to lint, and the checks a
  literal value triggers grow with ShellCheck's versions (SC1003, SC1112, SC2016, SC2034, SC2088 in 0.11.0); ShellCheck
  0.8 and later read the directive. A consumer's own script, checked with `shellcheck -x`, keeps its own findings.
- `canon build` overwrites an existing output of either target only if its first line matches
  `^# GENERATED by canon\b.* DO NOT EDIT\.$`; otherwise `E8001`, and nothing is written: delete or move the
  hand-written file, since neither target's file is ever adopted (`--adopt` refuses it). `canon.outputs` never lists
  one.
- In the stray scan (CODEGEN.md §2.4; DECISIONS 356), a regular, non-hidden file whose name has one of SH-02's forms
  and whose first line matches `^# GENERATED by canon from (.+)/\. DO NOT EDIT\.$` carries a marker naming the package
  of that directory. A `#` first line on any other file is no marker: a package's `canon.outputs` is never a stray.
- A marker is forgeable (DECISIONS 356): a hand-written `*.sh` or `*.env` whose first line is the marker is taken for
  generated, overwritten when an emit writes its path, reported as a stray (`E8029`, `W8030`) when none does, and never
  deleted.

**SH-06. Layout and determinism.** Strings are written as their UTF-8 bytes. Every line ends in `\n`, never CR LF, and
the file ends with exactly one `\n`. One assignment or command per line; a quoted string holding a line break continues
over the following lines. No blank line and no comment beyond SH-05's. The bytes are a function of the selection's
values, their types, the emit's options and `<dir>`: no clock, no environment, no absolute path, no map iteration
order; every copy and every machine writes the same bytes.

**SH-07. Order.** Declarations in SH-04's order. Within one, its names in the order of its shell form: a record's
fields in declaration order, depth first; for a collection, its `_KEYS` or `_LEN` name first, then its arrays in leaf
order, then `_RETIRED`. Inside an array, elements in entry order: a table's entry order (retired entries included), a
keyed list's or a list's order, a map's insertion order.

## 4. Shell forms

**SH-08. The rule.** The shell form of a type at the name `N`:

- a **scalar** (SH-09) is one variable `N`;
- a **record** is the shell forms of its fields at `N_<F>` (SH-14), in declaration order, `input` fields left out; a
  record with no written field writes nothing;
- in **`bash` only**, a **collection** whose elements are scalars, or records each of whose leaves is a scalar, is
  arrays (SH-11). At most one collection lies on any path from a declaration to a leaf;
- everything else has **no shell form** (SH-13).

**SH-09. Scalars.**

| Canon | `bash` | `env` |
|---|---|---|
| `Bool` | `true` or `false`, bare | the same |
| every integer type | decimal, `-` for a negative, as WIRE.md §7.2; bare | the same |
| `Float`, `Float32` | WIRE.md §7.2's text (`0.1`, `1e+21`, `5e-324`; `-0` is `0`); bare | the same |
| `Duration` | its integer count of milliseconds; bare | the same |
| `String` (refined or not), an asset (its path, WIRE.md §5.9) | quoted (SH-19) | unquoted (SH-23) |
| an enum member | its wire value (WIRE.md §5.3: its name, its `= "…"` string or its `@json("…")` name), as a string; never its code, `@json(codes)` included | the same, unquoted |
| a literal union | the literal, as a string, or the base type's form | the same |
| a `ref` | its key, as a string: a table's or define table's entry key; a keyed list's key field read to its chain's leaf (WIRE.md §5.9, DECISIONS 456), an integer in decimal; a coded table's key, never its code | the same, unquoted |
| a dependent type | the form of the selected branch (a branch is a scalar, `String`, enum or `ref`, `E8017`); a `Never` branch is `none` | the same |
| `T?` holding `none` | SH-10 | SH-10 |

The JSON-only annotations `@json(int)`, `@json(unit:)`, `@json(codes)`, `@json(bits)` and `@json(none:)` change
nothing here. A number is read by shell arithmetic (integers), `awk` and `printf '%f'`; `bc` does not read `e`-notation.

**SH-10. `none`.** In `bash`, a `none` at `N` is `unset` of every name the type's form writes at `N` (each leaf of a
record; a collection's arrays and its `_KEYS`, `_LEN` and `_RETIRED`), one line each, so a newer file sourced over an
older one leaves no stale value of a name that kept its shape. A name whose shape changed from an array to a scalar
between two builds keeps the old elements above index 0 (bash assigns `N=x` to `N[0]`, and to the key `0` of an
associative array): a script that sources a newer file over an older one starts a fresh shell or unsets those names
first. Inside an array, a `none` element, a `none` leaf of an element and a `none` record element are absent from the
arrays they would fill (an absent index, an absent key); `_KEYS` still lists the entry and `_LEN` still counts it. In `env`, a `none` writes no line. A reader writes `${N-default}`, `${N+set}`, and
`${N-}` under `set -u`.

**SH-11. Collections (`bash` only).** For a collection at `N`:

| Type | Names written, in order |
|---|---|
| `[S]`, `S` a scalar (`S?` allowed) | `N_LEN`: the element count, a scalar; `N`: an indexed array, element `i` at index `i` |
| `{K: S}`, and `{e in t: D(e)}` whose type function's branches are scalars | `N_KEYS`: an indexed array of the keys, in insertion order; `N`: an associative array, key → value (a dependent value's selected branch, SH-09; a `Never` branch is `none`, an absent key) |
| `table R`, `stable table R` | `N_KEYS`: an indexed array of the entry keys, in entry order, retired entries included; one associative array per leaf of `R` at `N_<LEAF>`, keyed by entry key; `N_RETIRED`: an associative array, retired key → `true` |
| `[R] keyed by f`, `{K: R}`, `{e in t: R(e)}` | `N_KEYS`; one associative array per leaf of `R`, keyed by the entry's key |
| `[R]` | `N_LEN`: the element count, a scalar; one indexed array per leaf of `R` at `N_<LEAF>`, element `i` at index `i` |

- A key is written as a string (SH-19) in `_KEYS` and in every subscript: a table's or define table's entry key; a
  keyed list's key field read as SH-09 reads a value; a map key by its key type, as SH-09 writes a value of that type
  (`String` verbatim, an integer in decimal, an enum's wire value and never its code, `@json(codes)` included, a
  `ref`'s key, a literal union's literal or base, a dependent key's branch).
- Every plain list, `[S]` as `[R]`, its elements optional or not, writes `N_LEN`: one rule, and an array may be
  sparse (SH-10), so `[1, none]` and `[1]` differ only there. A keyed list `[R] keyed by f` is keyed, not indexed: it
  writes `N_KEYS` and no `_LEN`. `_KEYS` arrays are dense and get no `_LEN` (`${#N_KEYS[@]}` counts them).
- An index is written in decimal, bare.
- An empty collection declares its arrays empty; `N_LEN=0`.
- `R` may nest records: a leaf `a.b` of `R` is at `N_A_B` (SH-14).

**SH-12. Retired entries** (LOCK.md §7). A table's retired entries are written like live ones, in `N_KEYS` and in every
leaf array, and `N_RETIRED` holds `true` under each retired key. A table always writes `N_RETIRED`, empty when no entry
is retired: names depend on types, never on data (SH-18). `for k in "${N_KEYS[@]}"; do [ -n "${N_RETIRED[$k]-}" ] &&
continue; …; done` reads the live entries.

**SH-13. No shell form.** A selected declaration whose type has a part below is refused at the type level in stage E,
at the declaration, naming the part and the way out; `canon check` reports it without evaluating.

| Part | `bash` | `env` | Finding | Way out |
|---|---|---|---|---|
| a variant, anywhere | none | none | `E8019` `bash` / `env` | a record with an enum field and optional fields; or leave the declaration out of `values` |
| a `Case` type (`V.c`, TYPES.md §2): a variant's value, written with its tag (WIRE.md §5.6) | none | none | `E8019` `bash` / `env`, as a variant | a record holding the case's fields; or leave it out of `values` |
| a collection inside an element of a collection (`[[T]]`, `{K: [T]}`, a list field in a table's record, a table field in a list's element) | none | none | `E8019` `bash` / `env` | a `let` that projects what the script needs into one level (`let itemNames: {ItemId: String} = …`); or leave it out of `values` |
| any list, map, keyed list or table | SH-11 | none | `E8019` `env` | `emit bash`; a `String` `let` built with `join`; or leave it out of `values` |
| `Range`, a function type, `Pair`, a variant kind, the `Define` record of `load.defines` or a define table | none | none | `E8151` `shell` (new variant), as WIRE.md §5.9 refuses them in JSON | leave it out of `values` |

A `ref` into a define table is a key and is written. Why: a variant's names would depend on its active case, and the
static form that avoids it (the tag at `N_KIND` and the union of every case's leaves) is new surface for a point
release (out of 0.5.1, with its trigger); bash has one array level; an `env` value is one string, and writing a
collection into it needs a separator and an escaping that Canon would choose silently. The walk of a declaration's type
stops at the outermost part that has no form: a `Range` inside a list under `env` is the list's `E8019` `env`, and
nothing below it is judged.

## 5. Names

**SH-14. Derivation.** `U(x)` is WIRE.md §5.5.2's `upper_snake` conversion of the text `x`: its steps 1-3 split `x`
into words (`_` dropped, boundaries by letter case and digits), and the words, their ASCII letters upper-cased, are
joined with `_`. `maxQuestsPerStyle` gives `MAX_QUESTS_PER_STYLE`, `HTTPServer` `HTTP_SERVER`, `_private` `PRIVATE`,
`JWT_CLOCK_SKEW` itself.

- A selected declaration `d` is at `N = prefix + U(d's name)`. A declaration has no wire name; its Canon name is used.
- A record field is at `N + "_" + U(w)`, `w` the field's wire name (WIRE.md §5.5.2: its `@json("…")`, else its Canon
  name under the nearest `@json(case:)`, else its Canon name): `heal: Int @json("nHeal")` under `POTION` is
  `POTION_N_HEAL`. A leaf of a collection's element record is named the same way below the collection's `N`.
- The collection names add `_KEYS`, `_LEN` and `_RETIRED` to `N` (SH-11).

**SH-15. A name is an identifier.** Every name matches `^[A-Za-z_][A-Za-z0-9_]*$`:
- a name that starts with a digit or is empty comes from the declaration segment (`_1x` gives `1X`) [`E8011`
  `shellName`, a new variant because its way out is a `prefix`, or another declaration name];
- a name holding another character comes from a wire name (`@json("max-hp")` gives `MAX-HP`; under
  `@json(case: kebab)` every field of two words or more does) [`E8011` `derived`, the existing variant, whose message
  and arguments fit]. The way out is `values` without the declaration, or a `let` that projects it: another wire name
  would change the JSON.

**SH-16. Collisions.** Every name one file writes is distinct, byte for byte [`E8005` `shell`, at the later of the two
in SH-07's order, naming both Canon origins; a variant of its own because `derived`'s message offers
`@{target}(name:)`, which these targets do not have]: `fooBar` and `foo_bar` (`FOO_BAR`); a `let aB` with a field `c` and a
`let a` with a field `bC` (`A_B_C`); a table `n` whose record has a field `keys` (`N_KEYS`). The way out: rename one
declaration, give one field another wire name, or leave one out of `values`. Names depend on the selection, the
declarations, their types and the prefix only, so `canon check` finds every collision without evaluating.

**SH-17. Reserved names.** The two targets refuse different names [`E8011` `shellReserved`, a new variant because
its way out names `prefix`], each for the harm its file can do:
- **`bash`**: the file is sourced into a running shell, so a name the shell, POSIX or the dynamic loader gives a
  meaning is refused (the way out is `prefix`): assigning `IFS`, `PATH` or `PS4` changes how the reading script runs,
  and the readonly ones abort the `source`. The list is data, sorted:

`BASH BASHOPTS BASHPID BASH_ALIASES BASH_ARGC BASH_ARGV BASH_ARGV0 BASH_CMDS BASH_COMMAND BASH_COMPAT BASH_ENV
BASH_EXECUTION_STRING BASH_LINENO BASH_LOADABLES_PATH BASH_MONOSECONDS BASH_REMATCH BASH_SOURCE BASH_SUBSHELL
BASH_TRAPSIG BASH_VERSINFO BASH_VERSION BASH_XTRACEFD CDPATH CHILD_MAX COLUMNS COMPREPLY COMP_CWORD COMP_KEY COMP_LINE
COMP_POINT COMP_TYPE COMP_WORDBREAKS COMP_WORDS COPROC DIRSTACK EMACS ENV EPOCHREALTIME EPOCHSECONDS EUID EXECIGNORE
FCEDIT FIGNORE FUNCNAME FUNCNEST GLOBIGNORE GLOBSORT GROUPS HISTCMD HISTCONTROL HISTFILE HISTFILESIZE HISTIGNORE
HISTSIZE HISTTIMEFORMAT HOME HOSTFILE HOSTNAME HOSTTYPE IFS IGNOREEOF INPUTRC INSIDE_EMACS LANG LANGUAGE LC_ALL
LC_COLLATE LC_CTYPE LC_MESSAGES LC_MONETARY LC_NUMERIC LC_TIME LINENO LINES LOGNAME MACHTYPE MAIL MAILCHECK MAILPATH
MAPFILE NLSPATH OLDPWD OPTARG OPTERR OPTIND OSTYPE PATH PIPESTATUS POSIXLY_CORRECT PPID PROMPT_COMMAND PROMPT_DIRTRIM
PS0 PS1 PS2 PS3 PS4 PWD RANDOM READLINE_ARGUMENT READLINE_LINE READLINE_MARK READLINE_POINT REPLY SECONDS SHELL
SHELLOPTS SHLVL SRANDOM TERM TIMEFORMAT TMOUT TMPDIR TZ UID USER`

and every name starting with `BASH_`, `COMP_`, `DYLD_`, `LC_`, `LD_` or `READLINE_`. Sources: bash 5.3's `compgen -v`
under `env -i` and its manual's "Shell Variables"; the variables dash and busybox sh set; POSIX's environment
variables (XBD 8); the dynamic loaders' `LD_` (glibc) and `DYLD_` (macOS). A test compares the list with `compgen -v`
of the bash on `PATH` under `env -i`: every name it prints that `U` can produce is in the list or under a prefix.
- **`env`**: the file sets the environment of a process, not a shell's variables, so only the names that change what
  that process executes are refused: `PATH`, and every name starting with `LD_` or `DYLD_` (`LD_PRELOAD`,
  `LD_LIBRARY_PATH`, `DYLD_INSERT_LIBRARIES`). The way out is `prefix`, or `values` without the declaration. `TZ`,
  `LANG`, `HOME`, `USER`, `TMPDIR` and the rest of `bash`'s list are names an env file legitimately sets (`TZ=UTC` for
  a container).

**SH-18. Stability.** A file's names are a function of its selection, the declarations, their types and the prefix,
never of values. A field renamed by `canon edit` keeps its wire name (API.md E34), so its names; a declaration renamed
changes its names at the next build, as file names do (API.md E36). A field with `@json(path:)` or `@json(pairs:)`
gets no positional wire name from E34 (a positional name beside `path:` is a GRAMMAR.md error), so its shell names
follow a rename: a known limit, stated in the guide. Canon judges each file alone: two files one script
sources may collide, and a `prefix` keeps them apart.

## 6. `bash`: quoting and arrays

**SH-19. Quoting.** A string `s` is written

```
quote(s) = "'" + s with each "'" replaced by "'\''" + "'"        ("" is written '')
```

- Every string is quoted, always, even when it needs nothing: strings, enum wire values, `ref` keys, asset paths,
  map and table keys. Integers, floats, durations and booleans are bare: their texts are made of `-0-9.e+` or are
  `true` and `false`, which no shell reads specially.
- Inside `'…'` neither POSIX sh nor bash gives any character a meaning; `'\''` closes the quote, writes an escaped
  quote and reopens. No `$'…'` (bash and ksh only), no `"…"` (where `$`, `` ` ``, `\` and `!` act).
- A line break and a CR are written as they are, inside the quotes.
- Legacy multibyte locales: the quote byte 0x27 is below every trail-byte range of GBK (0x40-0xFE), BIG5 (0x40-0x7E,
  0xA1-0xFE) and Shift_JIS (0x40-0xFC), so no byte before a quote can swallow it, and every `\` written follows a
  quote.
- A string holding U+0000 is refused (SH-25): a shell variable cannot hold it.

**SH-20. Arrays element by element.** An array at `N` is written

```
unset N
declare -ga N=()
N[0]='…'
```

(`declare -gA` for an associative array, its elements `N['key']=…`), and never by a compound assignment `N=( … )` or
`declare -gA N=( [k]=v … )`: bash 5.1.16 (Ubuntu 22.04, RHEL 9) drops a byte 0x01 that precedes 0x01 or 0x7F inside a
compound assignment, in values and keys alike. `declare -g` keeps the array global when the file is sourced inside a
function. `unset N` first lets a value whose array kind changed between two builds (a list that became a map) be
sourced over the old one, and drops stale elements; SH-10 says what a change from an array to a scalar leaves.

**SH-21. The POSIX subset.** A `bash` file none of whose selected declarations has a collection in its shell form holds
only SH-05's comments and lines `N='…'`, `N=<number or Bool>` and `unset N`. It is POSIX sh: dash and busybox ash
source it unchanged (§9). A later change that writes any other construct in such a file breaks this promise.

**SH-22. Nothing else runs.** Outside single quotes a `bash` file holds only names, `=`, `[` and `]` around a quoted key
or a decimal index, number and Bool texts, the words `unset`, `declare -ga` and `declare -gA`, `()`, and SH-05's
comments. It writes no `readonly` or `declare -r` (a second `source` would fail, and abort under `set -e`), no
`export` (the reader exports what it wants; arrays cannot be exported), no `eval`, no expansion, no command
substitution and no version guard (the shell's own error names the line).

## 7. `env`: values

**SH-23. Values (rule B).** Each variable is one line `N=<text>`, its text unquoted. A string is written only when it
holds none of the characters below; otherwise it is refused (SH-25). **Rule B is the strictest option** (DECISIONS
25), not the least set the readers force. Of P1's probes of the seven non-shell readers of §9
(`envprobe-chars.txt`): read otherwise by at least one of them are a value starting with `"` or `'`, a backtick pair
at its start (`` `x` ``), white space or U+FEFF at either end, and `$`, `\` or `#` anywhere (the table below); read
alike by all seven, and refused all the same so that one rule holds whatever a character's position, are a tab, `"`,
`'` or U+0085 inside, a trailing `"` or `'`, and a lone backtick at the start, inside or at the end (lines 7, 9, 22,
24, 85-87, 100, 106); not probed, and refused, are the other C0 controls (LF and CR end the line by the file's
format), DEL and the C1 controls other than U+0085:

- no C0 control (U+0000-U+001F, tab and line breaks included), no U+007F, no C1 control (U+0080-U+009F)
  [`envChar`];
- none of `"`, `'`, `` ` ``, `$`, `\`, `#`, anywhere [`envChar`];
- no character of Unicode's White_Space property, and no U+FEFF, as its first or last character [`envEnd`].

Every other character is written as it is: letters and digits of any script, interior spaces and other interior white
space, and `! % & ( ) * + , - . / : ; < = > ? @ [ ] ^ _ { | } ~`. The empty string is the line `N=`. Numbers and
Bools always pass. Why each class is refused, by the reader that reads it otherwise:

| Character(s) | Read otherwise by |
|---|---|
| space or tab at either end | compose, systemd, node dotenv, godotenv and gotenv trim it (only Docker keeps it) |
| U+00A0, U+0085, U+2028, U+3000 at an end | trimmed by some of compose, node dotenv, godotenv, gotenv |
| U+FEFF at an end | node dotenv (JavaScript's `trim()`) |
| a tab, U+0085 at an end | trimmed by compose, systemd, node dotenv, godotenv or gotenv |
| LF, CR | end the line (the format) |
| a tab, `"`, `'`, U+0085 inside; a trailing `"` or `'`; a lone backtick anywhere; other C0, DEL, C1 | read alike (probed), or not probed: refused by the strictest option (DECISIONS 25) |
| `"`, `'` at the start | compose, godotenv and gotenv refuse the file; systemd parses a leading quote (`"a` reads `a` and a line break) |
| a backtick pair at the start (`` `x` ``) | node dotenv 16 and 17 parse it as a quoted value (line 134) |
| `$` | compose expands `$x` and `${x}` (and reads `a$` as `a$$`); gotenv expands `$HOME` |
| `\` | systemd drops it (`a\nb` reads `anb`) |
| `#` | node dotenv 16 and 17 and gotenv cut the value there (`a#b` reads `a`) |
| a line of 65,536 bytes or more | Docker refuses the file; gotenv drops the variable (SH-24) |

**SH-24. Line length.** A line `N=<text>`, without its `\n`, is at most 65,535 bytes [`envLine`].

## 8. Values refused, and size

**SH-25.** Stage E walks the evaluated value of every selected declaration (EVALUATION.md §1), so `canon check`
reports these as `canon build` does, at the declaration, naming the part by its value path. Rule B is implemented
once, in that walk; the generator only writes what it passed.

- **One finding per field**, at its first place in walk order (SH-07's order), as `E8102` is reported (WIRE.md §5.1,
  DECISIONS 511): `items.itemTexts` holds 3,665 strings rule B refuses across its five string fields (`envstat.txt`);
  in a shape `env` could write, they would give at most five findings, one per field, each at its first row. A
  scalar declaration is its own field.
- **One finding per value**: when several apply to one string, `nul` wins, then `envChar`, then `envEnd`, then
  `envLine` (a U+0000 is also a C0 control; a leading tab or a trailing U+0085 is both a control and white space at an
  end; a refused string on an over-long line is refused for its character).
- **Types first**: a field whose type SH-13 refuses (`E8019`, `E8151`) is reported there, and its values are not
  walked.

| Finding | Target | When |
|---|---|---|
| `E8xxx` `nul` (new, numbered at S2) | both | a string, a key or an asset path holds U+0000 |
| `E8xxx` `emptyKey` | `bash` | a map or keyed-list key is the empty string: bash refuses an empty subscript (`bad array subscript`), and the rest of the line does not run |
| `E8xxx` `envChar` | `env` | a string holds a character SH-23 refuses; the message names it |
| `E8xxx` `envEnd` | `env` | a string starts or ends with white space or U+FEFF |
| `E8xxx` `envLine` | `env` | a line passes SH-24's 65,535 bytes; the message gives its length |
| `W8xxx` (new, numbered at S2) | `bash` | the file writes more than 100,000 element assignments; the message gives the count and the measured cost, about 3 µs and 150 bytes per element each time the file is sourced. Never an error: the size is the reader's choice, and `emit bin` is the form for large data |

## 9. Readers and shells

**SH-26.** The floor of a `bash` file that holds an array is **bash 4.2** (`declare -g`; `declare -A` is 4.0), from the
documented constructs; it was run on bash 5.1, 5.2 and 5.3 only. A file that holds no array is POSIX sh (SH-21).

| Reader | Target | Status |
|---|---|---|
| bash 5.3.9 (`C`, `C.UTF-8`, `en_US.UTF-8`, `zh_CN.GBK`, `zh_TW.BIG5`, `ja_JP.SJIS`, `--posix`; the `en_US.UTF-8` run sourced twice inside a function) | `bash` | verified by fuzzing |
| bash 5.1.16 (sourced twice inside a function), bash 5.2.37 | `bash` | verified by fuzzing |
| bash 4.2 to 5.0; bash 5.2.21 | `bash` | not run |
| bash 3.2 (macOS's `/bin/bash`) | `bash` | a file with an array fails at `declare -g`; a file without one is POSIX sh; not run |
| dash 0.5.12 and the host's dash, busybox sh | `bash`, files without arrays | verified by fuzzing |
| zsh, ksh, fish, csh, PowerShell | — | not supported |
| Docker `--env-file` (Docker 29.6.2), docker compose `env_file` (v5.3.1), systemd `EnvironmentFile=` | `env` | verified on the character table of SH-23; systemd's line limit not tested |
| node dotenv 16.6.1 and 17.3.1, godotenv v1.5.1, gotenv v1.4.1 | `env` | verified on the same table |
| node's `util.parseEnv` | `env` | not measured by P1; the tests' reader only once it reads rule B's 310 probe values alike (D-SHTESTS) |
| python-dotenv, Podman's `--env-file`, Kubernetes and kustomize env files | `env` | not run; python-dotenv's documented `${VAR}` interpolation, ` #` comments and trimming are covered by refusing `$`, `#` and white space at an end |
| sh, bash (`. ./x.env`, `set -a; . ./x.env`) | — | **not a reader**: never source an env file |

## 10. For the script that reads the file (informative)

- Source with a `/`: `. ./config.sh`. dash and `bash --posix` look a bare name up in `PATH`.
- Iterate with `for id in "${ITEMS_KEYS[@]}"; do printf '%s\n' "${ITEMS_LABEL[$id]-}"; done`.
- `${A[$k]-}` and `${A[$k]+set}` are safe with any key; `[[ -v A[$k] ]]`, `(( A[$k] ))` and `unset A[$k]` expand a key
  again, so never use them with a key read from data.
- Export scalars with `set -a; . ./config.sh; set +a`.
- Sourcing a newer file over an older one is exact for every name that kept its shape. A name that was an array and
  is now a scalar keeps the old elements above index 0 (SH-10): start a fresh shell, or `unset` the names first.
- Cost: sourcing takes about 3 µs and 150 bytes per array element, every time; a 7,696-row table of 90 fields
  (35.8 MB) sources in 2.1 s and 120 MB. A lookup costs 0-2 µs.

## 11. Diagnostics

Messages are in [ERRORS.md](ERRORS.md). Stage E and `check` find every code below but the build's, so `canon check`
reports them as `canon build` does. The build's need the disk or the build's own selection (CODEGEN.md §2.4,
DECISIONS 356): `E8001`, `E8023`, `W8024`, `E8027`, `E8028`, `E8029` and `W8030`.

| Code | Variant | Package | When |
|---|---|---|---|
| `E8002` | `once` | check | a second `emit bash` or `emit env` in one package (SH-01) |
| `E8003` | `target`, `option` | check | the target list gains `bash` and `env`; an option other than `out`, `values`, `prefix` (SH-01) |
| `E8009` | `shOut`, `envOut` | check | SH-02 |
| `E8009` | `shellEmpty` | check | SH-04: an emit whose name plan is empty |
| `E8009` | `prefix` | check | SH-03 |
| `E8009` | `shellValues` | check | a `values` name that is no public `let` or `const` (SH-04) |
| `E1019` | `sh`, `env` | project | an `out_templates` template of `bash` or `env` whose last segment SH-02 refuses |
| `E8019` | `bash`, `env` | ir | SH-13's variant and nested-collection rows, and `env`'s collection row |
| `E8151` | `shell` | ir | SH-13's last row |
| `E8005` | `shell` | ir | SH-16 |
| `E8011` | `shellName`, `shellReserved` | ir | SH-15 (a leading digit), SH-17 |
| `E8011` | `derived` | ir | SH-15 (a wire name's character) |
| `E8xxx` (new, numbered at S2) | `nul`, `emptyKey`, `envChar`, `envEnd`, `envLine` | ir | SH-25 |
| `W8xxx` (new, numbered at S2) | — | ir | SH-25 |
| `E8001`, `E8026`, `E8027`, `E8028`, `E8029`, `W8030`, `E8023`, `W8024`, `E8152`, `W8031` | unchanged | build, ir | apply to both targets' files as to any output |

## 12. Samples

Byte-exact. The service example `examples/service/resourcestudio`, with `emit bash { out: "rs.sh" }` and
`emit env { out: "rs.env", prefix: "RS_" }` added beside its `emit go`. Its `config` is `{}` (every default);
`paths.iconDir` is `none`; `gen.apiKey` is an `input`, so `gen` writes nothing.

`rs.sh`:

```sh
# GENERATED by canon from service/resourcestudio/. DO NOT EDIT.
# shellcheck shell=bash disable=all
CONFIG_PATHS_RESOURCE_ROOT='../../Resource'
CONFIG_PATHS_CLIENT_ROOT='../../Client'
unset CONFIG_PATHS_ICON_DIR
CONFIG_PATHS_CACHE_DIR='.cache'
CONFIG_SERVER_HOST='127.0.0.1'
CONFIG_SERVER_PORT=8765
CONFIG_SERVER_OPEN_BROWSER=true
CONFIG_SERVER_READ_ONLY=false
```

`rs.env`:

```sh
# GENERATED by canon from service/resourcestudio/. DO NOT EDIT.
RS_CONFIG_PATHS_RESOURCE_ROOT=../../Resource
RS_CONFIG_PATHS_CLIENT_ROOT=../../Client
RS_CONFIG_PATHS_CACHE_DIR=.cache
RS_CONFIG_SERVER_HOST=127.0.0.1
RS_CONFIG_SERVER_PORT=8765
RS_CONFIG_SERVER_OPEN_BROWSER=true
RS_CONFIG_SERVER_READ_ONLY=false
```

A table with a retired entry: WIRE.md §8.3's `flow.statuses` (`open`, `closed`, `retired stale`), its record reduced to
`label: String` (its `next: [ref Status]` is a list inside a table's record, which has no shell form, SH-13), under
`emit bash { out: "flow.sh" }`:

```sh
# GENERATED by canon from flow/. DO NOT EDIT.
# shellcheck shell=bash disable=all
unset STATUSES_KEYS
declare -ga STATUSES_KEYS=()
STATUSES_KEYS[0]='open'
STATUSES_KEYS[1]='closed'
STATUSES_KEYS[2]='stale'
unset STATUSES_LABEL
declare -gA STATUSES_LABEL=()
STATUSES_LABEL['open']='Open'
STATUSES_LABEL['closed']='Closed'
STATUSES_LABEL['stale']='Stale'
unset STATUSES_RETIRED
declare -gA STATUSES_RETIRED=()
STATUSES_RETIRED['stale']=true
```

Constants: a package of scalar `const`s with `Duration`s (`const JWT_CLOCK_SKEW: Duration = 30s`, `const
BEARER_PREFIX = "Bearer "`, …) writes, under `emit bash`, `JWT_CLOCK_SKEW=30000` and `BEARER_PREFIX='Bearer '`; under
`emit env` the trailing space of `BEARER_PREFIX` is `envEnd`, and the way out is a `values` list without it.
````

### 3.3 Where the samples come from

The three byte-exact samples are P1's (`/var/tmp/canon-05x-plan/P1/sample/resourcestudio.sh`,
`resourcestudio.env` and `table.sh`), produced by the prototype emitter and sourced by bash and dash. Their fields
carry no `@json` annotation, so their wire names are their Canon names and ruling B6 changes none of their bytes. The
constants line is from `sample/auth.sh` (the real `services.common.auth`, 26 `const`s), cut to the two names P1's
report quotes. EX-SHELL's goldens, written by the compiler, are the samples' proof: GEN-SH's tests compare §12's three
blocks byte for byte (D-SHTESTS).

### 3.4 DECISIONS text (S1 appends, numbers replacing tags)

```
D-SHEMIT. **`emit bash` writes one file a bash script sources (SHELL.md SH-01-SH-07, SH-19-SH-22,
     SH-25; CODEGEN.md §2.1; extends 229).** Options `out` (a file ending in `.sh`, or a list of
     copies), `values` and `prefix`; one per package. It writes every public `const`, then every
     public `let`, each in declaration order, or `values`' order, `values` naming `const`s as well as
     `let`s for this target and `env` alone; never a type, a function or `$fns`. An emit whose name
     plan is empty, judged on types and never on values, is refused (`E8009` `shellEmpty`), as
     `textEmpty` and `definesEmpty` refuse theirs; an `env` emit whose values are all `none` still
     writes its header. Line 1 is the
     marker `# GENERATED by canon from <dir>/. DO NOT EDIT.`, line 2 `# shellcheck shell=bash
     disable=all`. A file writing more than 100,000 array elements gets a warning naming the
     sourcing cost, never an error. The floor is bash 4.2, from the documented constructs, run on
     5.1, 5.2 and 5.3. Reason: Louis, 2026-12-14 ("having some config in bash would be a decent help
     i guess for people"); a service's configuration is often only constants.
D-ENVEMIT. **`emit env` writes one `.env` file for Docker, compose, systemd and dotenv readers,
     never for a shell (SHELL.md SH-01-SH-07, SH-23, SH-24).** The same options and selection as
     `emit bash`; `out` is `.env`, `.env.<word>` or ends in `.env`. Scalars and records of
     scalars only, one line `NAME=<text>` each, unquoted; a string is written only when it holds
     none of rule B's characters, the strictest set (25) the probes of Docker `--env-file`, compose
     `env_file`, systemd `EnvironmentFile=`, node dotenv 16 and 17, godotenv and gotenv support,
     each of which read every accepted value as the same bytes: no control character, none of
     `"`, `'`, the backtick, `$`, `\`, `#`, no white space or U+FEFF at either end, a line of at
     most 65,535 bytes. `none` writes
     no line. Reason: rule A, also safe to source, refuses 81.8% of the real label strings
     (95,245 strings of `items.itemTexts`); sourcing a rule-B file ran redirections in sh (32 files
     created by the probe), so SHELL.md opens with "never source an env file".
D-SHNAMES. **A shell name is `prefix` + the upper-snake of the declaration's name and of each
     field's wire name (SHELL.md SH-14-SH-18; WIRE.md §5.5.2; follows 202).** Collections add
     `_KEYS`, `_LEN` and `_RETIRED`. Every name is an identifier (`E8011` `shellName`, or `derived` for a wire name), distinct in
     its file (`E8005` `shell`), and not reserved (`E8011` `shellReserved`): in `bash`, the list
     of names bash, POSIX and the dynamic loaders give a meaning, since the file is sourced into a
     shell; in `env`, only `PATH` and the `LD_` and `DYLD_` names, which change what the reading
     process executes; way out `prefix`, or `values`. All are found in stage E without evaluating.
     Names depend on types, never on values. Reason: a field renamed by `canon edit` keeps its wire
     name (API.md E34), so a script's names survive the rename; `prefix` reaches every name a
     reader fixes (`POSTGRES_DB`) without an override annotation.
D-SHFORMS. **Scalars and records of scalars have a shell form in both targets; `bash` adds one
     array level; the rest is refused with its way out (SHELL.md SH-08-SH-13; follows 305, 308,
     320).** `Bool` is `true`/`false`, integers decimal, floats WIRE.md §7.2's text, `Duration`
     integer milliseconds, an enum its wire value, a `ref` its key; `none` is `unset` in bash and
     no line in env; every list writes `_LEN` beside its array or arrays; a table writes `_KEYS`,
     one associative array per leaf and `_RETIRED`. Variants and case types, a collection inside a
     collection's element, and any collection in `env` are `E8019` at the type level; `Range`,
     functions, `Pair`, kinds and define records are `E8151`. A value refusal is reported once per
     field, at its first place, and not at all under a type refusal.
     Reason: bash has one array level, and a ban names its way out (305).
D-SHQUOTE. **A bash string is `'…'` with each `'` written `'\''`, and arrays are assigned element
     by element (SHELL.md SH-19-SH-22).** Numbers and booleans are bare; a string holding U+0000
     is refused; nothing outside quotes can expand or run; no `readonly`, `export` or `eval`. A
     file without a collection is POSIX sh, promised and tested in dash and busybox ash. Reason:
     1,008,000 hostile strings in 45,300 runs of bash 5.1-5.3, dash and busybox gave 0 mismatches
     and ran 0 commands; bash 5.1.16 drops a 0x01 byte before 0x01 or 0x7F in compound array
     assignments (24 of 258 exhaustive strings), element-wise assignment in none.
```

(The texts follow DECISIONS.md's layout: `NNN. **…**`, five-space hanging indent. D-SHOWN is in §4.8, D-SHTESTS in
§5.7, D-TARGETLANG and D-POINTREL in §7.3.)

### 3.5 ERRORS.md (S2; by meaning, S2 writes the templates)

S2 writes these rows in ERRORS.md's E80xx-E83xx section, each message naming its way out (DECISIONS 305), and runs
diaggen; DIAG-SH regenerates `internal/diag/codes.go` and its tests. No number is invented here: an existing code
gains variants wherever its meaning fits (ruling B7), and the two new codes are numbered by S2 from the free numbers
(E8032-E8100, E8105, E8110-E8149 and E8156 and up are unused; E8016 and E8018 are retired and never reused,
ERRORS.md's header; the warning takes a free W80xx or W81xx number). An existing variant is reused where its message
and arguments fit (`E8011` `derived`); a new variant is added only where the way out must name what the existing one
cannot (`prefix`, `values`, a missing annotation).

| Code | Variant (name S2 may adjust) | Args (sketch) | Meaning and way out |
|---|---|---|---|
| `E8002` | `once` (existing) | — | the codes table's meaning gains `bash` and `env` |
| `E8003` | `target` (template) | — | the expected list becomes `go, cpp, ts, json, bin, bash, env, view or text` |
| `E8009` | `shOut` | value | a `bash` `out` whose file name is not `<name>.sh`: name the file so |
| `E8009` | `envOut` | value | an `env` `out` whose file name is not `.env`, `.env.<word>` or `<name>.env` |
| `E8009` | `prefix` | value | a `prefix` that is not `""` or `[A-Z][A-Z0-9_]*` |
| `E8009` | `shellValues` | name, target | a `values` name that is no public `let` or `const` (the existing `values` says "public let") |
| `E8009` | `shellEmpty` | target | an emit whose name plan is empty (SH-04): remove the emit, as `textEmpty` and `definesEmpty` say |
| `E1019` | `sh`, `env` | root | a `bash` template not ending in `.sh`, an `env` template whose last segment SH-02 refuses (as `ts`) |
| `E1019` | `target` (template) | — | the expected list gains `bash` and `env` |
| `E8019` | `bash`, `env` | what, way (Kinds) | "emit bash cannot generate {what}; {way}", as the `json` and `bin` variants; new §1.4 kinds: a variant / "hold it as a record with an enum field and optional fields, or leave it out of values"; a collection inside a collection's element / "add a let that projects it into one level, or leave it out of values"; (env) a list, map or table / "write it with emit bash, join it into a String let, or leave it out of values" |
| `E8151` | `shell` | value, typ, target | a `Range`, function, `Pair`, kind or define record in a selected declaration: leave it out of values (the existing `type` and `define` name no way out); the codes table's meaning gains "or to a bash or env file" |
| `E8005` | `shell` | target, name, a, b | two Canon origins give one shell name: rename one declaration, give one field another wire name, or leave one out of values (the existing `both` names `@{target}(name:)`, which does not exist here) |
| `E8011` | `shellName` | name, origin, target | a name starting with a digit, or empty, from the declaration: give the emit a prefix, or rename the declaration |
| `E8011` | `derived` (existing) | name, origin, target | a wire name with a character outside `A-Za-z0-9_`: its message fits as it stands; the codes table's meaning already covers a derived name |
| `E8011` | `shellReserved` | name, origin, target | a reserved name (SH-17, per target): give the emit a prefix, or leave the declaration out of values |
| `E8xxx` (new, numbered at S2; owner SHELL.md §8; package ir) | `nul`, `emptyKey`, `envChar`, `envEnd`, `envLine` | path, and the character or the length | a value a shell or env file cannot hold (SH-25), each naming its way out (`values` without it; for `envChar`/`envEnd`, `emit bash`) |
| `W8xxx` (new, numbered at S2; owner SHELL.md §8; package ir) | — | file, count | a bash file past 100,000 element assignments, with the measured cost; `emit bin` for large data |

Why the value-level refusal is a new code (ruling B7's condition, checked against ERRORS.md on `17c66806`): `E8102`
belongs to `wire` and fires on every evaluated value whatever the emits (WIRE.md §5.1: "for every evaluated value, not
only when writing"), while these fire only for a declaration a `bash` or `env` emit selects; `E8101` means "outside the
TypeScript safe range". Neither meaning fits (ruled, §13.2 O7).

## 4. The surface and the pipeline (DECISIONS D-SHOWN; extends 356; the marker is 326's form)

What each package does for the two targets, in pipeline order. Every rule cited is SHELL.md's (§3.2) unless named.

### 4.1 Grammar, `project` and `check` (PROJECT-SHTPL, CHECK-SHEMIT)

- **Grammar.** `emit` targets are words (`spec/GRAMMAR.md:630`); the list gains `bash` and `env`. `env` is the contextual
  keyword `wordEnv` of `input … from env "…"` (`internal/syntax/constants.go:405`), never reserved in an `emit`'s
  target position [reading]: CHECK-SHEMIT's first test parses `emit env { out: "app.env" }`; if the parser refuses it,
  the unit stops and the orchestrator decides.
- **`project`** (PROJECT-SHTPL). `out_templates`' targets and their required endings are `emitTargets`
  (`internal/project/constants.go:139`), whose `ts` entry carries the suffix `.ts`. `bash` gains `.sh`; `env`'s rule is
  SH-02's three forms, not a suffix, so the check becomes a function per target rather than a suffix table. A template
  is judged on its last segment's fixed text, each placeholder standing for one or more characters (SH-02): `E1019`
  `sh` or `env` when no expansion could pass; the expansion itself is left to `check`'s `E8009` `shOut` and `envOut`.
  `E1019` gains `sh` and `env` (§3.5), and `E1019` `target`'s list gains both (`internal/diag/codes.go`, generated).
- **`check`** (CHECK-SHEMIT).
  - Words: `TargetBash = "bash"`, `TargetEnv = "env"` and `OptPrefix = "prefix"` beside the targets and options of
    `internal/check/constants.go:289-309`; `oneEmitTargets` (`:312`) gains both (`E8002` `once`, SH-01).
  - `emitSpecs` (`internal/check/tables.go:193-201`) gains the rows `{options: OptOut, OptValues, OptPrefix}` for both,
    no modes, so `mode` is `E8003` `option`.
  - Out forms beside `tsOut` and `binFile` (`internal/check/emitout.go`): `E8009` `shOut` and `envOut` (SH-02), judged on
    each copy once expanded, templates included.
  - `prefix`: a constant string (`E1132`, `E8009` `kind`), `""` or `^[A-Z][A-Z0-9_]*$` (`E8009` `prefix`, SH-03).
  - An emit that writes nothing (`E8009` `shellEmpty`, SH-04): judged from the selected declarations' types, at the
    target word.
  - `values` names public `let`s and `const`s for these two targets (`E8009` `shellValues`, SH-04); the name index
    records the use of a `const` as it records a `let`'s, since `canon edit` reads it (`internal/edit/renamewire.go:294`
    reads `s.info.Uses[id]`).
  - `TestTemplateTargetsMatchEmitTargets` (`internal/check/emittemplate_test.go:123`) keeps `project`'s and `check`'s
    target sets equal: PROJECT-SHTPL and CHECK-SHEMIT land together, with IR-SHPLAN (§8.4).

### 4.2 Stage E (IR-SHPLAN)

- **The IR** (frozen, §1). `ir.Target` gains `TargetBash` and `TargetEnv` after `TargetBin`
  (`internal/ir/constants.go:6-15`), `targetWords` two rows (`internal/ir/tables.go:135-139`), `ir.Emit` the field
  `Prefix string` (`internal/ir/ir.go:179-192`). `readOptions` (`internal/ir/emits.go:118`) reads `prefix` and a
  `values` list that names `const`s; `targetMode` gives both `ModeNone`. The out of both is a file: `resolveOut` sets
  `Dir` and `FileName` as it does for `ts` (`internal/ir/emits.go:224`).
- **The rules.** `emitRules[TargetBash]` and `emitRules[TargetEnv]` beside `checkWireForms` (`internal/ir/rules_emit.go:18-24`):
  1. the selection (SH-04): `ir.Const` already holds every public constant with its value and declaration order
     (`V`, `Order`, `internal/ir/ir.go:155-163`), and `ir.EmitValues` the `let`s (`internal/ir/emitvalues.go:6`, which
     refuses a name that is no value, so the shell selection is its own function);
  2. the shapes (SH-08-SH-13): type level, on each selected declaration's type, `E8019` `bash`/`env` and `E8151`
     `shell`, the outermost part first;
  3. the name plan (SH-14-SH-17): `U` is `check.ConvertCase(name, "upper_snake")` (`internal/check/wire.go:339`), the
     field's wire name as WIRE §5.5.2 computes it; `E8011` `shellName`, `derived` and `shellReserved` (the reserved
     set per target), `E8005` `shell`; the `bash` list is a sorted table in `ir`'s data, and a test compares it with
     `compgen -v` of the bash `testkit/shell` finds (skipped without one, failed under `CANON_REQUIRE_SHELL`);
  4. the value walk (SH-23-SH-25) over the evaluated values of the selection: `nul`, `emptyKey`, `envChar`, `envEnd`,
     `envLine`, one per field at its first place, with SH-25's precedence, skipped under a type refusal; and the
     element count of the warning. **Rule B lives here alone** (SH-25): `gen/sh` writes an `env` string as it is and
     keeps only a defect sentinel for a string the walk should have refused. `FuzzEnvQuote` (§5.3) is `ir`'s.
  `isCode` (`internal/ir/rules_emit.go:63`) stays as it is: neither target is a code target.
- **The plan reaches the generator** through an exported function of `ir`, in the style of `PlanCppNames` and
  `PlanGoNames` (`internal/ir/cppplan.go:42`, `:59`; `internal/ir/goplan.go:79`, `:116`), whose problems are
  `GoNameProblem`s as theirs are. IR-SHPLAN writes this into IMPLEMENTATION-PLAN §4.5, under its review rule:

  ```go
  // PlanShellNames is the plan of p's bash or env emit e (SHELL.md SH-04, SH-07-SH-18): the selection and every name
  // its file writes, in file order, with every problem of its names; stage E reports E8005 shell and E8011 shellName,
  // derived and shellReserved from it, and gen/sh writes every line from it, never deriving a name.
  func PlanShellNames(p *Package, e *Emit) *ShellPlan
  type ShellPlan struct {
      Decls []ShellDecl // the selection: every public const, then every public let, each by declaration order, or values' order
      // unexported: p, e, problems
  }
  func (pl *ShellPlan) Problems() []GoNameProblem // in file order, as CppNamePlan.Problems
  type ShellDecl struct {
      Const *Const     // a selected const, or nil
      Value *Value     // a selected let, or nil
      Vars  []ShellVar // its names in file order (SH-07); empty when its form writes nothing
  }
  type ShellVar struct {
      Name   string       // the full name, prefix included (SH-14)
      Origin string       // the Canon origin E8005 and E8011 name: "<decl>" or "<decl>.<field>…"
      Outer  []int        // field positions (value.Record.Fields, declaration order) from the declaration's value to the
                          // collection, for ShellIndexed, ShellAssoc, ShellKeys, ShellLen and ShellRetired; to the leaf, for
                          // ShellScalar; empty when that is the declaration's value itself
      Inner  []int        // field positions from the collection's element record to the leaf, for ShellIndexed and
                          // ShellAssoc of a collection of records; empty otherwise
      Kind   ShellVarKind // ShellScalar, ShellIndexed, ShellAssoc, ShellKeys, ShellLen, ShellRetired (SH-09, SH-11)
      Key    ShellKeyForm // ShellAssoc and ShellKeys: ShellKeyEntry (a table's key), ShellKeyField (a keyed list's key
                          // field), ShellKeyMap (a map's key, by its key type); ShellKeyNone otherwise
  }
  // GoProblemKind gains, additively: ShellCollision (E8005 shell), ShellNameStart (E8011 shellName: a name that
  // starts with a digit or is empty), ShellNameChar (E8011 derived: a wire name's character outside A-Za-z0-9_) and
  // ShellReservedName (E8011 shellReserved, per target). GoNameProblem's Reserved and Derived keep their Go and C++
  // meanings; a shell problem sets neither.
  ```

  Every line form follows from the plan alone. For a value, `gen/sh` walks `Decls` in order and, for each var, follows
  `Outer` over `Const.V` or the value: a `none` met on that path (an optional record or an optional collection, at any
  prefix of `Outer`) writes `unset` of that var in `bash` and nothing in `env` (SH-10); otherwise a `ShellScalar`
  writes `N=<form>`, a `ShellLen` `N=<count>`, and a `ShellIndexed`, `ShellAssoc`, `ShellKeys` or `ShellRetired`
  writes `unset N`, `declare -ga N=()` or `declare -gA N=()`, then one element line per element of the collection, the
  element's value read through `Inner` (a `none` on that path leaves the element out), its index or its key by `Key`.
  A worked case, `let cfg: Cfg` with `record Cfg { port: Int; hosts: [Host]? }`, `record Host { name: String;
  tls: Tls? }`, `record Tls { cert: String }`, gives four vars in file order:

  | Name | Kind | Outer | Inner |
  |---|---|---|---|
  | `CFG_PORT` | `ShellScalar` | `[0]` (`port`) | — |
  | `CFG_HOSTS_LEN` | `ShellLen` | `[1]` (`hosts`) | — |
  | `CFG_HOSTS_NAME` | `ShellIndexed` | `[1]` | `[0]` (`name`) |
  | `CFG_HOSTS_TLS_CERT` | `ShellIndexed` | `[1]` | `[1, 0]` (`tls.cert`) |

  With `hosts: [{name: "a"}, {name: "b", tls: {cert: "c"}}]` the file writes `CFG_PORT=…`, `CFG_HOSTS_LEN=2`, then
  `unset CFG_HOSTS_NAME`, `declare -ga CFG_HOSTS_NAME=()`, `CFG_HOSTS_NAME[0]='a'`, `CFG_HOSTS_NAME[1]='b'`, then
  `unset CFG_HOSTS_TLS_CERT`, `declare -ga CFG_HOSTS_TLS_CERT=()`, `CFG_HOSTS_TLS_CERT[1]='c'` (element 0's `tls` is
  `none`: no line). With `hosts: none`, the three vars whose `Outer` starts with `[1]` give `unset CFG_HOSTS_LEN`,
  `unset CFG_HOSTS_NAME` and `unset CFG_HOSTS_TLS_CERT`. The value walk (point 4) and the element count read the same
  plan. The selection is exposed by `Decls` alone: `EmitValues` stays the `json` and `bin` selection.
- **Precompute and `W8031`** (ruling on finding F27). `hasDataEmit` (`internal/ir/precompute.go:150-157`) gates two
  walks: precompute (`precompute.go:14`), which computes stored `$` results, and the entry-position walk of `W8031`
  (`internal/ir/positions.go:13`). A `bash` or `env` emit writes no `$` key, so a package whose only data emits are
  `bash` or `env` does not trigger precompute; the `W8031` walk keeps them, and walks the `const`s they select beside
  the `let`s (`positions.go:11-24` walks `let`s only), or a test shows that a `const` cannot hold an entry position.
  IR-SHPLAN splits the predicate in two, failing test first.
- **Per-target predicates** (P4 §1.1 row 15: `positions.go:79`, `precompute.go:129,153`, `rules_values.go:27,58`,
  `finish.go:35` and the others listed there) are read one by one: a `bash` or `env` emit is neither a code emit nor a
  data-wire emit, and `FnsValue` stays the first value of `emit json`, else of `emit bin` (`internal/ir/finish.go:17`).
- **Stage E judges the new words**: a new test, failing first, asserts that every `ir.Target` with a word has its
  `emitRules` row, and that `canon check` and `canon build` through `api` on a package with a valid `emit bash` and
  `emit env` report no finding and do not panic. (`TestEveryEmitJudged`, `internal/ir/everyemit_test.go:89-90`, is
  about several emits of one code target, DECISIONS 612; it proves nothing about a new word.) One
  `internal/ir/testdata/findings/<CODE>_<n>.txtar` per new code and variant.
- **`build`'s tables, in the landing group** (finding F3). Once `ir.TargetBash` exists, `build` indexes its per-target
  arrays with it without a bounds check: `pathNamers[e.Target]` (`internal/build/collide.go:113`) and
  `generators[e.Target]` (`internal/build/emit.go:264`), whose lengths end at `TargetBin`
  (`internal/build/constants.go:149-158`), so `canon check` of a valid `emit bash` would panic. IR-SHPLAN therefore
  holds a **grant on `internal/build/constants.go`** for two rows each of `generators` and `pathNamers`, both `nil`
  (a target with no generator writes no file, `emit.go:262-268`; a `nil` namer falls back to the generator,
  `collide.go:113-116`), and the two words of `targetWords`; the grant covers `api/build.go:153-155`'s `targetNames`
  too if the test above needs it. BUILD-SH replaces the `nil` rows with `gen/sh`'s functions.

### 4.3 The generator (GEN-SH)

`internal/gen/sh` (package `shgen`, ruling B2), one package for both targets (one flattening, one name plan; `env` is
the scalar subset with its own string rule), as P1 §8.1 plans it:

| File | What |
|---|---|
| `doc.go` | the package comment (SHELL.md) |
| `gen.go` | `Generate(p *ir.Package, e *ir.Emit) ([]ir.File, error)` and `Paths(p *ir.Package, e *ir.Emit) ([]string, error)`, the signatures of `gen/json` and `gen/bin` (`internal/gen/json/gen.go:11,37`); the header lines (SH-05) |
| `flatten.go` | the shell form of SH-08-SH-12 over `ir.TypeRef` and `value.Value` |
| `quote.go` | SH-19's quoting; `FuzzShQuote` beside it |
| `constants.go`, `errors.go` | constants; sentinels for a refusal stage E should have made, a U+0000 or a string rule B refuses among them (a defect, as `gen/json`'s `ErrValues`, `internal/gen/json/layout.go:11-15`); rule B itself is `ir`'s (§4.2) |
| `example_test.go` | a running Example |

Imports `ir`, `value`, `types`. Float text is WIRE §7.2's encoder, `types.FloatText(x, bits)`
(`internal/types/format.go:10`, which `internal/wire/encode.go:73` uses). Names come from `ir.PlanShellNames`, never
derived here. Size: about 400-500 lines plus tests (P1 §8.1, from the prototype `cmd/emitsh`, about 380).
IMPLEMENTATION-PLAN §3 gains its row (consumes `ir`, `value`, `types`), §5.1's IR row gains it, and §12.4 its file
list, in GEN-SH's commit (§6).

### 4.4 `build` (BUILD-SH)

- `generators` and `pathNamers` (`internal/build/constants.go:149-151`): the `nil` rows IR-SHPLAN's grant added
  (§4.2) become `shgen.Generate` and `shgen.Paths`. Neither target writes a runtime file (`runtimeFiles`, `:147`,
  unchanged).
- **Overwrite** (SH-05). `marked` (`internal/build/place.go:118-129`) reads JSON, view and `.cbin` markers by target or
  extension and every other output by `codeMarker` (`internal/build/constants.go:142`, `//` lines only). A `bash` or
  `env` output is marked when its first line matches `^# GENERATED by canon\b.* DO NOT EDIT\.$`: the pattern of
  `textMarker` (`:145`), which `canon.outputs` uses today.
- **Strays** (SH-05). `markerOf` (`internal/build/strays.go:151-176`) reads `markerDir` and `markerRuntime`
  (`internal/build/constants.go:200-201`), which match `//` lines only. It gains the `#` form, read only on a file
  whose name has one of SH-02's forms, so that a `canon.outputs` in a directory an emit writes into is never a stray.
- **`.env` names** (ruling B5, checked on `17c66806`). The sweep takes a name for a staging file only when it starts with
  `.` **and** ends in `.canon-tmp` (`stageName`, `internal/build/stage.go:115-117`), so `.env` is never swept. `hidden`
  (`stage.go:120`) keeps a dot-named file out of the stray report (`strays.go:120`); that is the documented limit of
  SH-02.
- **Tests, failing first**: `E8001` on a hand-written `config.sh` and `.env`; `E8029`/`W8030` on a stray `old.sh` and
  `old.env`; a `.env` written, overwritten, staged and swept; `E8152` for two outputs `app.env` and `App.env` (both
  valid names: `.ENV` would be `E8009` `envOut` first, SH-02); a `.env` no emit writes any more is not reported; a
  `canon.outputs` beside a `bash` output is not reported; a hand-written `old.sh` carrying the marker line is reported
  as a stray and never deleted (SH-05).

### 4.5 `api`, `cli` and `edit` (API-SH, CLI-SH, EDIT-SHEMIT)

- **`api`** (frozen, §1). `TargetBash Target = "bash"` and `TargetEnv Target = "env"` (`api/constants.go:146-155`);
  `targetNames` two entries (`api/build.go:153-155`; IR-SHPLAN's grant may have added them already, §4.2);
  `expectedTargets` (`api/constants.go:280`, `"go, cpp, ts, json, bin, view or text"`, the `Expected` of B1b's
  refusal); B1b's list and `Expected` (`spec/API.md:2017-2018`) and the `Targets` comment (`:1993`). API-SH is
  sonnet under an exception (§8.3).
- **`cli`.** `buildTargets` (`internal/cli/constants.go:129`) is both the `--target` set and the order of the build
  report's groups (`internal/cli/build.go:103`); its comment (`internal/cli/constants.go:128`) names SPEC §14's
  order. The order becomes `go, cpp, ts, json, bin, bash, env, view, text` (P4 §1.1 row 29, ruled: the data targets
  together, before `view`). The same list is written out in `errBadTarget` (`internal/cli/errors.go:23`, "want go,
  cpp, ts, json, bin, view or text") and `usageTarget` (`internal/cli/constants.go:83`); all three follow, with
  `CLI.md:253` (the synopsis) and `:303` (the group order). (`CLI.md:267`'s `--target` row names no target.)
- **`edit`** (EDIT-SHEMIT, after BUILD-SH: `edit` re-checks a rename through `build`, API.md E35). API.md E34 gives a renamed field its old wire name when an emit writing data reaches its record;
  `emitsData` (`internal/edit/renamewire.go:274-286`) lists those emits and `emitted` (`:288-308`) the declared types they
  write, every public `let` by default. Both gain `bash` and `env`; for them `emitted` includes the public `const`s
  (SH-04's default) and a `const` that `values` names. API.md W0004's list (L5) follows, since `lint` reads the same
  reach (`internal/lint/authoring.go:12-23`). EDIT-SHEMIT's test: renaming a field of a record that a `bash`-selected
  `const` reaches adds `@json("<old>")`, and the shell names of the next build are unchanged (SH-18).

### 4.6 What 0.5.1 touches, place by place

P4 §1.1's rows marked for 0.5.1, re-read on `17c66806` (corrected references in **bold**; §13.1 lists the differences):

| P4 row | Place | Change | Unit |
|---|---|---|---|
| 1 | `internal/ir/constants.go:6-15` [F §4.5] | `TargetBash`, `TargetEnv` before `targetCount` | IR-SHPLAN |
| 3 | `internal/ir/tables.go:135-139` | `targetWords` | IR-SHPLAN |
| 5 | `internal/ir/emits.go:118` | `readOptions`: `prefix`, `values` with `const`s | IR-SHPLAN |
| 6 | `internal/ir/emits.go:**224**` | the file form of `out` | IR-SHPLAN |
| 7 | `internal/ir/rules_emit.go:18-24`, `:63` | `emitRules`; `isCode` unchanged | IR-SHPLAN |
| 11, 12 | `internal/ir/rules_names.go`, a new name-plan file | the shell name plan (`E8005` `shell`, `E8011`) | IR-SHPLAN |
| 15 | `positions.go`, `precompute.go`, `rules_values.go`, `finish.go` and P4's list | each per-target predicate read; `W8031`'s walk | IR-SHPLAN |
| 17 | `internal/check/constants.go:289-312` | words, `OptPrefix`, `oneEmitTargets` | CHECK-SHEMIT |
| 18 | `internal/check/tables.go:193-201` | `emitSpecs` rows | CHECK-SHEMIT |
| 20 | `internal/check/emit.go:62`, `emitout.go` | out forms, `prefix`, `values` | CHECK-SHEMIT |
| 21 | `internal/project/constants.go:139` | `emitTargets` | PROJECT-SHTPL |
| 23 | `internal/build/constants.go:149-158` | `nil` rows of `generators` and `pathNamers`, the two words of `targetWords` (the grant of §4.2; without them `collide.go:113` and `emit.go:264` index past the end) | IR-SHPLAN (LG-SHTARGET) |
| 23 | `internal/build/constants.go:142-151`, `200-201` | `shgen.Generate`, `shgen.Paths`; `#` markers | BUILD-SH |
| 24 | `internal/build/place.go:**118-129**` | `marked` | BUILD-SH |
| 25 | `internal/build/strays.go:120`, `151-176`; `stage.go:115-120` | the `#` stray marker; `.env` | BUILD-SH |
| 26 | `collide.go`, `emit.go` and the others of P4's row | tests only | BUILD-SH |
| 27, 28 | `api/constants.go:146-155`, `:280`; `api/build.go:153-155` | constants, `expectedTargets`, the map | API-SH |
| 29 | `internal/cli/constants.go:83`, `:128-129`, `build.go:103`, `errors.go:23` | `--target`, its usage and error texts, report order | CLI-SH |
| 30 | `internal/edit/tables.go:63`, `renamewire.go:274-308` | `emitsData`, `emitted` | EDIT-SHEMIT |
| 31 | `internal/diag/codes.go` (generated) | regenerated | DIAG-SH |
| 33 | `internal/testkit/golden/targets_test.go:13-37` | a row for `features.shell` | EX-SHELL |
| 34 | `internal/testkit/progen/grammar/constants.go:152` | optional (the list already lacks `bin` and `text`) | PROGEN-SH |
| 37 | `internal/testkit/cxx`, `internal/testkit/tsc` (the pattern) | new `internal/testkit/shell` with its `config` subpackage | TESTKIT-SHELL |
| 38 | `internal/testkit/deps_test.go:37` (`TestDependencyRule`) | `gen/sh` needs its §3 row (a package in no row fails); `testkit/shell` is under `testkit`'s row, as `testkit/cxx` is | GEN-SH |
| 40 | `tools/audit/internal/lanes/determinism/constants.go:12-15` | none: `internal/gen` covers `gen/sh` | none |
| 42 | `Makefile:31-33` | `check: export CANON_REQUIRE_SHELL=1` | GATE-SH |
| 43 | `tools/realdata-compile.sh` | the `bash` and `env` kinds | REALDATA-SH |
| 44 | `.github/workflows/check.yml:28-53` | install dash and busybox; the switch (CI is down: not run) | GATE-SH |
| 45 | the documented target lists, `spec/WIRE.md:1263` (the build manifest's `target` line) included | §6 | S1, held blocks |

Not touched (P4 §1.1, confirmed): `internal/lsp`, `internal/format`, `internal/views`, `internal/gen/view`, `api/vm`,
`canon graph`, `lock` and `canon.lock`, `editors/vscode`, `canon.outputs`, every existing generator.

### 4.7 Sovereign impact (for the reply)

Nothing changes at the upgrade: no source edit, no output moves (D-POINTREL). A package adds `emit bash { out: … }` or
`emit env { out: … }` to get its constants and values as shell or env variables; `services.common.auth` (26 scalar
`const`s) is the natural `emit env` package, with a `values` list that leaves out `BEARER_PREFIX` (its trailing space is
`envEnd`). A Sovereign script on macOS's `/bin/bash` 3.2 can source a file without arrays and cannot source one with
them.

### 4.8 DECISIONS text

```
D-SHOWN. **A shell or env output is owned by its `#` marker; `.env` is a valid name (SHELL.md SH-02,
     SH-05; CODEGEN.md §2.4; extends 356).** `canon build` overwrites a `bash` or `env` output only
     when its first line matches `^# GENERATED by canon\b.* DO NOT EDIT\.$` (`E8001`), never adopts
     one, and reads the marker `# GENERATED by canon from <dir>/. DO NOT EDIT.` in the stray scan
     only on a file named as those emits name theirs, so `canon.outputs` is never a stray. An `env`
     out may be `.env` or `.env.<word>`: the staging sweep never takes it, and the stray scan, which
     skips hidden files, never reports a `.env` no emit writes any more (documented). Reason: `.env`
     is the name the target exists for; `#` is the only comment every shell and env reader accepts.
```

## 5. Trust and tests (DECISIONS D-SHTESTS; extends 394; follows 200)

Real shells are the oracle (ruling B4). Every test cites the SHELL.md rule it proves; every new code and variant has a
txtar case.

### 5.1 The harness (TESTKIT-SHELL)

`internal/testkit/shell`, with `internal/testkit/shell/config` holding `RequireShell()`, which reads
`CANON_REQUIRE_SHELL` (ruling B2), as `internal/testkit/cxx/config` and `internal/testkit/tsc/config` hold theirs:

- **First acceptance: does node's `util.parseEnv` read rule B as the measured readers do?** (Ruling E4: P1 measured
  node's dotenv library, not `util.parseEnv`.) **The source is `meta/handoff/2026-12-14-v05x-inputs/ruleb-values.txt`**,
  regenerated while applying the review from P1's generator (`proto/cmd/envprobe/main.go`, `-accepted 300 -loose`:
  seed 3, `shq.LooseReason`, its loop copied verbatim into a scratch program importing P1's module, P1's files
  untouched), because `envprobe-loose.txt` truncates four of the values (`…(23)`, `…(29)`, `…(24)`, `…(65000)`).
  **Format**: the 310 values in P1's order, one per line, raw UTF-8, each line ending in one `\n`, the empty string an
  empty line (no value holds a line break: rule B refuses C0 controls). **67,871 bytes**, SHA-256
  `ba069e928f303695038276c2c0c2a630016afeaf2df1366540f694c57ffd4270`. Every value, printed as P1's log prints it
  (`%-24q` of its first 20 bytes and its length), equals the log's line, 310 of 310. Every value is synthetic, drawn
  300 from a seeded pseudo-random generator and ten fixed ones (the empty string, a URL, a Postgres URL, base64, `a=b`, `x*y?[z]`, `{a,b}`, `!x`, `%s`, 65,000 `z`s): no
  Sovereign data (DECISIONS 29). TESTKIT-SHELL copies it to `internal/testkit/shell/testdata/ruleb-values.txt`,
  within DOCTRINE §4's ≤ 300 KB for a committed fixture. Each is written as a line `P1V=<value>` after the marker line and read by `util.parseEnv`, which must return
  the same bytes for all 310. The unit records the result in its report and the status file:
  - **all 310 alike**: node with `util.parseEnv` is a required tool, and `ParseEnv` an oracle beside the Go reader;
  - **any difference**: the env oracle is the Go reference reader of rule B alone (§5.3), node leaves the required
    tools, `ParseEnv` is not written, and every use of `util.parseEnv` in §5 and D-SHTESTS falls away. The differing
    values are listed; they decide nothing else (rule B stands on the seven measured readers).
- **Finds** `bash` (its `BASH_VERSINFO` at least 4.2), `dash`, `busybox` and, on the first branch, `node` on `PATH`, and
  logs each version.
- **Skip or require**, as `internal/testkit/cxx/cxx.go:58-64`: a missing required tool skips the test, or fails it
  when `CANON_REQUIRE_SHELL` is set. Required: bash and dash, and node on the first branch (P4 §3.1, ShellCheck
  removed by ruling B4). busybox is an optional row: absent, that row alone skips, under the switch too.
- **The Go reference reader of rule B** lives here: an exported function of `internal/testkit/shell` that reads an env
  file as SH-23's lines say (the marker line skipped, each line split at its first `=`, the value the rest of the line
  up to its `\n`), standard library only. `ir`'s `FuzzEnvQuote` imports it: `ir`'s external tests already import
  `testkit` packages (`internal/ir/cpprun_test.go:15` imports `internal/testkit/cxx`), and `testkit` may import
  anything while `testkit/shell` itself imports nothing of the compiler, so no cycle arises. A command
  `internal/testkit/cmd/envread` (beside `benchgen`, `fixturegen`, `vectorgen`) wraps it for `tools/realdata-compile.sh`,
  which builds it as it builds `canon` (`tools/realdata-compile.sh:168`) and runs it on each `env` file, printing every
  name and value NUL-delimited.
- **`Source`** runs a file under `env -i` with `set -eu`, sourced twice inside a function, and returns every variable
  the file defined, NUL-delimited (an associative array as key and value pairs), and the set of names it defined, so a
  test compares both the bytes and the names (SH-07, SH-22). **`ParseEnv`** (first branch only) reads an env file with
  `util.parseEnv`. Neither writes outside the test's temporary directory.
- `doc.go` and an `example_test.go`, as every package.

### 5.2 The run test (GEN-SH-RUN)

In `internal/gen/sh`, tests only. Small fixtures of every shape of SH-09-SH-12 (scalars, records, `none` at each level,
each collection with its `_LEN` or `_KEYS`, retired entries, empty collections) and P1's hostile fragment pool as a
table (`'`, `'\''`, `"`, `\`, `$HOME`, `${IFS}`, `$(touch …)`, backticks, `<(…)`, `; touch …`, `&&`, `|`, `$'\x41'`,
`!`, `!!`, `^a^b`, globs, `~`, braces, `#`, `%s%n`, every C0 control, DEL, CR LF, U+2028, U+2029, U+00A0, U+FEFF,
U+202E, U+0085, CJK, U+10FFFF, ANSI escapes, `-e`, `--`, `declare -A x`, `unset PATH`, `IFS=x`, `exit 1`, long
strings), as P1's `fuzzq` drew them.

- Each generated file is sourced by `Source` in bash; a fixture without a collection also in dash and busybox (SH-21).
- **The oracle** is the IR's values mapped by a reference of SHELL.md §4 written in the test, not imported from
  `gen/sh`: every name's bytes, and the set of names, must be equal. This is where `const`s are proven (`emit json`
  writes none).
- A sentinel directory catches any command a value runs; a file in it fails the test (SH-22).
- The bash version is logged with the result.

### 5.3 The fuzz targets (GEN-SH, IR-SHPLAN)

IMPLEMENTATION-PLAN §7.7 and `.claude/rules/go.md` §5 ask a fuzz target of every printer added:

- **`FuzzShQuote`** (`internal/gen/sh`, GEN-SH): any string without U+0000 is quoted by SH-19; a Go reader of POSIX
  single-quoted words reads it back as the same bytes; a sample of the inputs is also sourced by bash and dash when
  `testkit/shell` finds them.
- **`FuzzEnvQuote`** (`internal/ir`, IR-SHPLAN, beside rule B's one implementation, §4.2): any string is judged by
  SH-23 and SH-24; an accepted one, written as a line, is read back as the same bytes by the Go reference reader of
  rule B (the name up to the first `=`, the rest up to the `\n`) and, for a sample, by `util.parseEnv` on §5.1's first
  branch; a refused one names the class and the first character SH-23 gives, with SH-25's precedence.
- **The mutant check** (P1 §4.2): the run test's oracle and `FuzzShQuote`'s, fed P1's two mutant quotings (`"…"` with
  `\"` escapes; `'…'` without escaping) over the hostile table, must report mismatches; a test asserts it, so a
  weakened oracle fails `make check`. For `env`, a table test holds one row per class of SH-23's table, each citing the
  reader that disagrees or "strictest option" (SH-23), so a rule that admits `$`, `#` or a quote fails a named row.
- Both run 3 minutes clean at `-parallel 4` in their units' acceptance, 10 minutes each in S4 (§8.2), and 3 minutes in
  the release's phase A (§9); `make check` runs their seed corpora.

### 5.4 Goldens and the round trip against `emit json` (GOLDEN-SHRUN, EX-SHELL)

- `examples/features/shell` (EX-SHELL) declares `emit bash`, `emit env` and `emit json` of its `let`s, so every `let`
  a shell file writes has its JSON golden. Its goldens are written by `-update` and their diff is read (DOCTRINE §4).
- **`TestShellRoundTrip`** (`internal/testkit/golden`): for every example whose MANIFEST lists a `bash` or `env`
  output, the file is sourced (bash; dash and busybox when it holds no collection) or parsed (the Go reference reader
  of rule B, and `util.parseEnv` on §5.1's first branch), and every name's bytes equal those the test-side reference
  of SHELL.md §4 gives for the example's `emit json` golden of the same `let`. The reference decodes the JSON golden
  with the value's type, so that the JSON-only annotations SH-09 ignores are undone first: an enum under
  `@json(codes)` is read back to its member (its wire value in the shell file), a `Duration` under `@json(unit:)` to
  milliseconds, a `Bool` under `@json(int)` to `true`/`false`. `const`s, which `emit json` does not write, are covered
  by §5.2.
- Determinism: the example's goldens are compared under `GOMAXPROCS=1` and `8` (IMPLEMENTATION-PLAN §7.5), as every
  output's.
- P4's `TestShellGoldensLint` (ShellCheck at a pinned level) is dropped: ShellCheck is in no gate (ruling B4).

### 5.5 Generated programs and real data (PROGEN-SH, REALDATA-SH)

- **progen.** `TestCoverage` (`internal/testkit/progen/coverage_test.go:38-60`) works per code: every code the
  compiler can report has a mutation operator or a line in `testdata/gaps.txt`. The new variants of existing codes
  change nothing there; the two new codes, `E8xxx` (SH-25's value refusals) and `W8xxx` (the large-file warning),
  each need an operator or a `gaps.txt` line from the moment compiler code names them, and the test fails a `gaps.txt`
  line whose code is not yet reachable. IR-SHPLAN names both, so **IR-SHPLAN adds the two `gaps.txt` lines** in its
  own commit, as ADR-0028's BUILD-BINOWN added `E8154`'s and `E8155`'s (the unit that makes a code reachable holds its
  lines); PROGEN-SH later replaces them with operators, or keeps a line with its reason. No other unit before
  PROGEN-SH makes a new code reachable: CHECK-SHEMIT, PROJECT-SHTPL and BUILD-SH add variants of existing codes, which
  neither `TestCoverage` nor the audit's `diag-code-untested` counts (both work per code; a newly reported code needs
  its `<CODE>_<n>.txtar` in the same landing, which IR-SHPLAN's txtars give), and no runtime text is added, so
  `diag-check` is untouched. `W8xxx` and `E8xxx` are catalogued from DIAG-SH (wave 1) until IR-SHPLAN without being
  reported, which only the audit's `observe` census counts.
- **Real data** (DECISIONS 394). Sovereign has no shell emit, so, as `BIN_PATCH` does for binary (643), the release
  applies a patch the orchestrator writes against the day's Resource and never commits (DECISIONS 29): **`SH_PATCH`**,
  a new input of `tools/realdata-compile.sh` (REALDATA-SH) beside `RD_PATCH` (`tools/realdata-compile.sh:22-23`),
  applied to the scratch copy of Resource **after** `RD_PATCH` (`:181-183`) by the same `apply_patch`, and, like it,
  exit 2 when it does not apply. It adds `emit bash` to `items` (`values: [items, itemTexts]`) and to
  `services.admin` (its three values), each beside an `emit json` of the same `let`s, and `emit env` to
  `services.common.auth` with a `values` list of its rule-B-safe constants, as P1 measured them (§2). The script gains
  two unit kinds: `bash`, each file sourced by bash under the script's memory cap and timeout (1.5 GB and 60 s per
  unit), every name compared with the `emit json` file of its `let` through the reference of §5.4, and `dash -n` on a
  file without arrays; `env`, each file parsed by the Go reference reader through `envread` (and `util.parseEnv` on
  §5.1's first branch), every line read back as the bytes written. Constants are compared with their values by §5.2's tests, not
  here. The real `items` file sources in 2.1 s and 120 MB (§2), inside the limits.

### 5.6 What `make check` gains, and its cost

`CANON_REQUIRE_SHELL=1` beside `CANON_REQUIRE_CXX` and `CANON_REQUIRE_TS` (`Makefile:31-33`); the run test, the
round trip, the fuzz seed corpora, the reserved-list comparison, the `util.parseEnv` probe of §5.1 and the new txtar
cases. P4 estimated the whole under 30 s, ShellCheck included (a shell run 3-10 ms); without ShellCheck it is less.
GATE-SH logs the stamps of the first gate against v0.5.0's last, and a growth over 60 s of `make check`'s wall is
reported in the status file.

### 5.7 DECISIONS text

```
D-SHTESTS. **Shell and env files are proven by the readers that read them (SHELL.md SH-19-SH-26;
     IMPLEMENTATION-PLAN §7.1, §7.7, §7.8; extends 394).** `make check` sources every generated
     test file and golden in bash (twice, inside a function, under `set -eu` and `env -i`), and a
     file without arrays in dash and busybox ash; parses every env file with a Go reference
     reader of rule B, and with node's `util.parseEnv` only if it reads rule B's 310 probe values
     as the measured readers do (otherwise node is not required); and compares every name's
     bytes, and the set of names, with the IR's values and with `emit json`'s goldens of the same
     values, decoded with their types. `FuzzShQuote` and `FuzzEnvQuote` hold the quoting and rule B
     to the same readers, and a mutant quoting must fail them. `CANON_REQUIRE_SHELL` turns a
     missing bash or dash (and node, when it qualifies) into a failure. ShellCheck is in no gate.
     `make realdata-compile`, given `SH_PATCH`, sources and parses the real project's shell and
     env files. Reason: a quoting proven by the compiler's own reader proves nothing; 1,008,000
     hostile strings read by real shells did, and two mutant quotings failed every batch.
```

## 6. Other spec documents (S1, and the units that hold blocks back)

S1 writes SHELL.md (§3.2) and these edits, verbatim in substance and in the documents' style; a block naming a
package, a test, a Make target or an identifier that does not exist yet waits for the unit that makes it true
(ADR-0028 §15.2's "Held back from S1"), written by the orchestrator in that unit's commit and checked by its
reviewer.

| Document | Edit | When |
|---|---|---|
| `spec/CODEGEN.md` §2.1 | two table rows, `bash` (`out`: a file, SHELL.md SH-02; no modes; options `values`, `prefix`) and `env` (the same); the first bullet's one-emit list becomes `json`, `bin`, `bash`, `env`, `view` or `text`; the `values` bullet and the typing bullet: "a public top-level `let` (for `bash` and `env`, a `let` or a `const`, SHELL.md SH-04)"; a `prefix` sentence pointing to SH-03 | S1 |
| `spec/CODEGEN.md` §2.3 | rows `bash` and `env`: `<out>`, one file per copy (SHELL.md) | S1 |
| `spec/CODEGEN.md` §2.4 | marker table row: `bash` and `env` files, `# GENERATED by canon from <dir>/. DO NOT EDIT.` (SHELL.md SH-05); the overwrite sentence gains "or, for a file of a `bash` or `env` emit, if its first line matches `^# GENERATED by canon\b.* DO NOT EDIT\.$`"; the stray paragraph gains SH-05's `#` marker and SH-02's hidden `.env` | S1 |
| `spec/CODEGEN.md` §9, §12 | §9 a row `bash`: bash 4.2 (SHELL.md SH-26); §12 `E8002`'s trigger names `bash` and `env` | S1 |
| `spec/WIRE.md` | the Related documents row of SHELL.md ("the same values written as shell and env files; wire names name their variables"); one sentence at the end of §8.1: "`emit bash` and `emit env` write the same values, and the package's constants, as shell and env files: SHELL.md" (ruling B3: pointers only) | S1 |
| `spec/GRAMMAR.md` | `:630`'s target list gains `bash`, `env`; `:1134`'s `out_templates` row gains both and "a `bash` template ends in `.sh` (`sh`), an `env` template's last segment has one of SHELL.md SH-02's forms (`env`), judged on its fixed text, a placeholder standing for one or more characters" | S1 |
| `spec/WIRE.md` §10 | `:1263`, the build manifest's `target <go\|cpp\|ts\|json\|bin\|view\|text>` line, gains `bash` and `env` | S1 |
| `spec/ERRORS.md` | §3.5's rows | S2 |
| `CLI.md` | `:253` `--target go\|cpp\|ts\|json\|bin\|bash\|env\|view\|text`; `:303` the group order `go`, `cpp`, `ts`, `json`, `bin`, `bash`, `env`, `view`, `text` (adding D-SHEMIT's number to its DECISIONS list) | S1 |
| `spec/API.md` | `:1993`'s comment and B1b's list and `Expected` (`:2017-2018`) gain `bash` and `env`, as `api/constants.go:280` does | API-SH |
| `spec/API.md` | E34's and L5's lists of emits gain `emit bash` and `emit env`, whose written types include their `const`s | EDIT-SHEMIT |
| `SPEC.md` | the document table gains SHELL.md's row; the glossary's `target` (`:119`, stale today: `go, cpp, ts, json, view`) becomes `go`, `cpp`, `ts`, `json`, `bin`, `bash`, `env`, `view`, `text`; §14's option table: `values` and `prefix` rows for `bash` and `env`, `out` "bash: a file ending in `.sh`; env: a `.env` file"; the one-emit sentence; a paragraph beside `emit bin`'s (`:1561`): "`emit bash` writes a package's public constants and values as a file a bash script sources; `emit env` writes them as an env file for Docker, compose, systemd and dotenv readers, never to be sourced. Details: SHELL.md." | S1 |
| `spec/LOCK.md` §7 | a row: shell files, "written in `<N>_KEYS` and every leaf array, flagged in `<N>_RETIRED` (SHELL.md SH-12); an env file holds no table" | S1 |
| `spec/IMPLEMENTATION-PLAN.md` §4.5 | the contract lines of §1: `Target gains TargetBash, TargetEnv; Emit gains Prefix string`, and §4.2's `PlanShellNames`, `ShellPlan`, `ShellDecl`, `ShellVar`, `ShellVarKind`, `ShellKeyForm` sketch, each "(§4 review rule)" | IR-SHPLAN (it names identifiers that do not exist before it) |
| `spec/IMPLEMENTATION-PLAN.md` §5.1 | the IR row gains `gen/sh` and SHELL.md | GEN-SH (it names the package) |
| `spec/IMPLEMENTATION-PLAN.md` §11 | a row "shells and env readers (tests only) \| bash ≥ 4.2, dash, busybox sh; node's `util.parseEnv` only on TESTKIT-SHELL's first branch (§5.1) \| test toolchains like `g++` and `typescript`, never imported (DECISIONS 277)"; flagged for Louis (§11, call 8) | S1, node's clause by TESTKIT-SHELL's result |
| `spec/IMPLEMENTATION-PLAN.md` §3, §12.4 | `gen/sh`'s package row and file list | GEN-SH |
| `spec/IMPLEMENTATION-PLAN.md` §7.7 | `FuzzShQuote` and its mutant check (GEN-SH); `FuzzEnvQuote` (IR-SHPLAN) | GEN-SH, IR-SHPLAN |
| `spec/IMPLEMENTATION-PLAN.md` §7.8 | the shells, `CANON_REQUIRE_SHELL` and its required tools | GATE-SH |
| `spec/IMPLEMENTATION-PLAN.md` §7.1 | a "Shell goldens" bullet: `TestShellRoundTrip` | GOLDEN-SHRUN |
| `README.md` | the document map gains SHELL.md's row | S1 |
| `CLAUDE.md` | "What this project is": "…into typed Go, C++17 and TypeScript, JSON data files, bash and env files and a studio view model." (≤ 80 lines kept) | S1 |
| `spec/BINARY.md`, `internal/binwire` | none in the spec; the `binwire` fix if ruling D6 applies (§8.3) | BIN-FNSROWLEN |
| `DECISIONS.md` | the nine items of §1, the note on 201 | S1 |
| `internal/cli/guide/` | `emit.md`, `index.md`, `errors.md`, `changes.md` | GUIDE-SH |

## 7. Versions (DECISIONS D-TARGETLANG, D-POINTREL)

### 7.1 The language stays `canon: "0.2"` (D-TARGETLANG; applies 422, 452, 617)

- **Rule.** DECISIONS 422: "The language version (`canon: "MAJOR.MINOR"`) moves only when existing source changes
  meaning"; 452 applies it again ("422's rule, applied again"); 617 (D-BINLANG) applies it to v0.5: "`emit bin` and
  several code emits per target are additive (they were `E8003` and `E8002`)".
- **What 0.5.1 changes.** `emit bash` and `emit env` were `E8003` `target`; they become valid. No accepted source
  changes meaning, no existing output changes a byte, and no refusal is added to a source 0.5.0 accepts.
- **Decision.** Compiler 0.5.1 reads language 0.2 only; `canon version` prints `language 0.2` and v0.5.0's formats line
  unchanged (`bash` and `env` files carry no format version: their form is SHELL.md's, and changing it for an unchanged
  value would be a break under D-POINTREL). The rule serves 0.5.2 and 0.5.3 too: a new target is additive.

### 7.2 What a point release may change and must pass (D-POINTREL)

The texts it rests on, quoted:
- IMPLEMENTATION-PLAN §9, the compiler row: "semver `0.x.y` | Printed by `canon version`. A new language minor is a new
  compiler minor."
- API.md §1.2: "Until compiler 1.0 the API may change in any minor release."
- DECISIONS 344, how the promise was read once: a break "ships in 0.1.6 although API.md §1.2 promises breaks in minor
  releases only", with its reason and a release note naming it.
- The precedent: v0.1.11, v0.1.12 and v0.1.13 were point releases that added features (`meta/releases.md`: "optimisable
  emits … the `make realdata-compile` release gate"; "retired members in the enum API"; "`canon graph` /
  `Project.Graph`").

No text forbids a feature in a point release (P4 §3.5). The rule:
1. A point release breaks no language rule, no format and no API: additions only.
2. **Every existing output is byte-identical**: the Resource dry run against the previous release expects 0 changed
   lines in every output the previous release wrote; a fix that moves one is named in the reply with its reason.
   A target a point release adds is held to this from the release that ships it (ruling J14): the outputs of
   0.5.1's `bash` and `env`, and the outputs and runtime files of 0.5.2's `c`, are frozen for the point releases
   after them. No Sovereign package declares these emits, so the dry run cannot prove it: the proof is the
   examples' goldens unchanged, and `realdata-compile`'s patched outputs (`SH_PATCH`, and 0.5.2's patch for C)
   compared with those the previous release writes from the same patch.
3. **Every gate written as "every release" applies**, none lighter (ruling A4): `make check` with every
   `CANON_REQUIRE_*` switch of the day; phase A; phase B (`progen-nightly`, `fuzz-formulas` on three seeds, 546;
   `fuzz-reader`; `fuzz-binary`, 638; `fma-scan`); phase C (the bench A/B, `bench-conform`, `bench-binary`, 642);
   phase X; `realdata-compile` (394) and `realdata-binary` (643); then tag, dist and reply.
4. Ruled out: a lighter list for point releases. It would contradict 546, 638, 642 and 643, and the strictest option of
   DECISIONS 25 and 26.

### 7.3 DECISIONS text

```
D-TARGETLANG. **A new emit target changes no existing source's meaning: the language stays
     `canon: "0.2"` (SPEC §3.1; applies 422, 452, 617).** `emit bash` and `emit env` (0.5.1) and the
     C target (0.5.2, 0.5.3) were `E8003` `target`; they become valid, and nothing accepted
     before changes meaning or output. Compiler 0.5.x reads language 0.2 only; `canon version`'s
     formats line moves only with a format. Reason: 422's rule, as 617 applied it to `emit bin`.
D-POINTREL. **A point release adds, breaks nothing, and passes every release gate
     (IMPLEMENTATION-PLAN §9; API.md §1.2; follows 25, 344, 394, 546, 638, 642, 643).** A `0.x.y`
     release with y > 0 adds targets, options or codes but changes no language rule, format or
     API; every output the previous release writes stays byte-identical, proven by the Resource
     dry run (0 changed lines, a deliberate fix named in the reply); a target added by a point
     release, and any runtime file it writes, is frozen the same way from the release that ships it,
     proven by its examples' goldens and the real-data gate's patched outputs; and it passes every gate
     written for every release, phases A, B, C and X, `realdata-compile` and `realdata-binary`
     included. Reason: nothing forbids a feature in a point release (v0.1.11-v0.1.13 added
     some), and a lighter list would let a point release skip what 546, 638, 642 and 643 require.
```

## 8. The run

0.5.1's run builds 20 units (§8.3): P4's 17 merged with P1's 12 (ruling B10), and BIN-FNSROWLEN (ruling D6,
conditional), after S0, S1 and S2, with a light S4 after BUILD-SH. 5 are built by opus and 15 by sonnet, after
ADR-0028 §0 addition 6 and the one exception of §8.3. The critical path is 10 units and S4 in sequence (§8.5).

### 8.1 Rules

ADR-0028 §15.1 binds (read first, base, caps of 5 builders and 3 reviewers, one builder per package, the machine,
worktrees, gates and landings through `gate.sh` and `land.sh`, the owed list, the status file), with these
differences:
- **Read first**: CLAUDE.md, `meta/state.md`, this ADR's §0 and §8 whole, §9, then ADR-0028 §0 and §15.1; each unit's
  section when it is delegated; for every unit, SHELL.md (§3.2).
- **Base**: `main` at or after the v0.5.0 tag and this ADR's commit, after §0 point 6's re-checks.
- **Package queues**: `internal/ir` (ROOM-IR-051, then IR-SHPLAN); `internal/gen/sh` (GEN-SH, then GEN-SH-RUN);
  `internal/build` (IR-SHPLAN's grant, then BUILD-SH); `internal/testkit/golden` (GOLDEN-SHRUN, then EX-SHELL's
  `targets_test.go` row); `internal/cli` and its guide (CLI-SH, then GUIDE-SH). Every other unit owns its package
  alone.
- **Grants**: IR-SHPLAN holds `internal/build/constants.go` (the `nil` rows of `generators` and `pathNamers` and the
  two words of `targetWords`, §4.2) and, if its `api` test needs them, the two entries of `api/build.go`'s
  `targetNames`; BUILD-SH and API-SH then own those lines. EX-SHELL holds `internal/testkit/golden/targets_test.go`
  (its row) in that package's queue. IR-SHPLAN holds `internal/testkit/progen/testdata/gaps.txt` for the two new
  codes' lines (§5.5), and PROGEN-SH holds them after it.
  REALDATA-SH and GATE-SH share `Makefile`, so they never run at once (a conflict there is a ≤ 20-line orchestrator
  fixup, ADR-0028 §15.3).
- **Every VERIFY line** comes from `/var/tmp/canon-v051/common.txt`, which carries `CANON_REQUIRE_CXX=1
  CANON_REQUIRE_TS=1 CANON_REQUIRE_SHELL=1`, the memory cap and `TMPDIR` under `/var/tmp`.

### 8.2 Steps S0, S1, S2, S4

**S0, preflight.** The orchestrator, before S1; each item logged.
- `git status` clean; `main` holds the v0.5.0 tag and this ADR's commit; §0 point 6's re-checks done and logged,
  `decode_chunk.go:37` among them (BIN-FNSROWLEN kept or dropped).
- `mkdir -p /var/tmp/canon-v051/{rel,gate-tmp,s4}`; copy and adapt the scripts (§0 point 4); write `s4.sh` (below);
  write `/var/tmp/canon-v051/units.tsv` from §8.3's table by script (wave, unit, tier; 20 lines, or 19 without
  BIN-FNSROWLEN).
- **Prove `land.sh` refuses** a log without a `head:` line and one ending `exit=2`, `main` unmoved (as ADR-0028 §15.2).
- Worktrees: CLAUDE.md's sweep (merged and clean ones removed, symlinks first).
- Toolchains logged: `go version`, g++, clang++, node and the two TypeScript compilers, and now `bash --version`,
  `dash` (its package version), `busybox`, and whether `node -e 'require("util").parseEnv'` exists.
- The research trees `/var/tmp/canon-05x-plan/P1/`, `/P4/` and `/P5/repro/`: presence logged; a missing one changes
  nothing.
- A heartbeat (`CronCreate`) before the first long command; the baseline gate b00 on `main` (its wall time and
  per-target stamps are §5.6's reference).
- The status file and `meta/owed-v051.md` (empty, with its pointer line in `meta/state.md`).

**S1, spec sync.** The orchestrator; one commit, `docs(spec): v0.5.1 decisions <first>-<last> (ADR-0029)`: SHELL.md
(§3.2) verbatim, its placeholders kept for S2; §6's rows marked S1; the nine DECISIONS items of §1, numbered (§0
point 1), from §3.4, §4.8, §5.7 and §7.3, and the note on 201; this ADR's status line after Louis's go. The held-back
blocks of §6 go into their units' commits.

**S2, diagnostics.** The orchestrator writes §3.5's ERRORS.md rows, numbers the two new codes, replaces SHELL.md's
"(new, numbered at S2)" placeholders with those numbers in the same commit, and runs diaggen; DIAG-SH regenerates the
registry in wave 1. A conflict in ERRORS.md or diaggen's outputs is resolved as ADR-0028 §15.3 says (rerun diaggen and
`go test ./internal/diag -update` on the merged tree).

**S4, a light mid-run gate after BUILD-SH** (ruling on finding F21; ADR-0028 §0's list warns against skipping the
mid-run long gates, and its addition 5 makes S4 a hard barrier). Once BUILD-SH has landed, no new unit starts until
S4's steps have ended and their findings are units; builders already running finish. `/var/tmp/canon-v051/s4.sh`
runs, chained in the background, each step logging its own `exit=` line:
1. `make progen-nightly` (about 50 minutes: v0.4's 32 plus v0.5's binary suites, ADR-0028 §16.1);
2. `FuzzShQuote` and `FuzzEnvQuote`, 10 minutes each at `-parallel 4` under 3G;
3. a light Resource dry run (ADR-0028 §16.1 step 5's gate steps `check` and `build` only, candidate against the
   pinned 0.5.0, no `SH_PATCH`): every existing output byte-identical (D-POINTREL point 2), 0 new findings.
About 2 hours. A finding is a unit, failing test first, gated, before S4's barrier lifts.

### 8.3 Units

Tier "opus" follows ADR-0028 §0 addition 6: a unit of `check`, `edit` or `ir` lowering, one that changes what a
generated file holds, or one that reads hostile bytes. Sizes: the larger of P1's and P4's where both sized a unit.

| Wave | Unit | Package or document | Tier, and why | After | Size | Acceptance (rules cited) |
|---|---|---|---|---|---|---|
| 1 | BIN-FNSROWLEN (conditional, ruling D6) | `internal/binwire` | **opus**: a reader of hostile bytes | S0 | XS | only if `internal/binwire/decode_chunk.go:37` still passes the untyped `0` at the tag. Failing test first (CLAUDE.md, "reproduce with a failing test first"): `canon decode` of `/var/tmp/canon-05x-plan/P5/repro/flow.statuses.309.cbin` (a functions row with trailing bytes) exits 3 with an internal compiler error today, because `refuseAt`'s third argument fills `rowLength`'s `row:Int`; the fix passes `int64(0)`, so the file is refused with `E8154` `rowLength`'s text as any refused file is; the file joins the hostile set; started first, landed in the run's first gate |
| 1 | DIAG-SH | `internal/diag` | sonnet: a regenerated registry and its counts | S2 | XS | `codes.go` regenerated from §3.5's rows; `internal/diag` tests green; `diag-check` green |
| 1 | ROOM-IR-051 | `internal/ir` | sonnet: behaviour-neutral moves under D-CONSTROOM's rules (678) | S2 | S | room for about 15 lines in `constants.go`; no golden moves; dropped if §0 point 6's recount shows room |
| 1 | TESTKIT-SHELL | `internal/testkit/shell` and `…/shell/config` (new) | sonnet: a harness | S1 | S | **first**, §5.1's `util.parseEnv` probe over the 310 rule-B values copied from `meta/handoff/2026-12-14-v05x-inputs/ruleb-values.txt` (its SHA-256 checked), its branch recorded; the Go reference reader of rule B and `internal/testkit/cmd/envread`; then finds bash ≥ 4.2, dash, busybox (and node on the first branch); skips, or fails under `CANON_REQUIRE_SHELL`, busybox optional; `Source` (and `ParseEnv` on the first branch); versions logged; `doc.go` and a running Example |
| 2 | PROJECT-SHTPL | `internal/project` | sonnet: a table and its check | DIAG-SH | XS | `out_templates` takes `bash` and `env`; SH-02's forms on a template's fixed text; `E1019` `sh`, `env`, `target`: a txtar each; LG-SHTARGET |
| 2 | GATE-SH | `Makefile`, `.github/workflows/check.yml` | sonnet: gate wiring | TESTKIT-SHELL | XS | `check: export CANON_REQUIRE_SHELL=1`; CI installs dash and busybox and sets the switch (CI is down: the YAML is reviewed, not run); IMPLEMENTATION-PLAN §7.8's block, node's clause by TESTKIT-SHELL's branch; a gate's stamps logged (§5.6) |
| 3 | CHECK-SHEMIT | `internal/check` | **opus**: check semantics | PROJECT-SHTPL | M | §4.1: SH-01-SH-04 (`E8002` `once`, `E8003`, `E8009` `shOut`, `envOut`, `prefix`, `shellValues`, `shellEmpty`, `optionTwice`), `emit env` parses, `values` records `const` uses; `TestTemplateTargetsMatchEmitTargets`; a txtar per variant citing its SH rule; LG-SHTARGET |
| 4 | IR-SHPLAN | `internal/ir` (queue E), with its grant on `internal/build/constants.go` | **opus**: stage E, a frozen contract | CHECK-SHEMIT, ROOM-IR-051, TESTKIT-SHELL | L | §4.2: `TargetBash`, `TargetEnv`, `Emit.Prefix`, `PlanShellNames` and its types, IMPLEMENTATION-PLAN §4.5 (held block; reviewed by the IR, GO, CPP, TS, VM and API owners); SH-04's selection; SH-08-SH-13 (`E8019` `bash`/`env`, `E8151` `shell`); SH-14-SH-17 (`E8005` `shell`, `E8011` `shellName`, `derived`, `shellReserved`, per target); SH-23-SH-25 (rule B's one implementation, the new code's five variants with SH-25's multiplicity and precedence, the warning); `FuzzEnvQuote` clean 3 minutes; precompute and `W8031` split (§4.2); the two new codes' `gaps.txt` lines, so `TestCoverage` stays green (§5.5); `build`'s `nil` rows (§4.2), so a new test that every target with a word is judged and that `check` and `build` of a valid `emit bash` and `emit env` pass without a panic fails first and then passes; the `bash` reserved list against `compgen -v` (gated); a txtar per code and variant; LG-SHTARGET |
| 5 | GEN-SH | `internal/gen/sh` (new) | **opus**: the quoting is what the shell reads | IR-SHPLAN, TESTKIT-SHELL | M | §4.3: `Generate` and `Paths` for both targets from `PlanShellNames`; SHELL.md §12's three samples byte for byte; tests citing SH-05-SH-07, SH-09-SH-12, SH-19-SH-22; the defect sentinel for a string rule B refuses; `FuzzShQuote` clean for 3 minutes at `-parallel 4`, and its mutant check (§5.3); IMPLEMENTATION-PLAN §3, §5.1, §7.7 and §12.4 (held blocks) |
| 5 | API-SH | `api` | sonnet, **opus review**: the exception (below) | IR-SHPLAN | XS | `TargetBash`, `TargetEnv`, `targetNames` (unless IR-SHPLAN's grant wrote them), `expectedTargets` (`api/constants.go:280`); B1b's test refuses an unknown target and accepts both; API.md B1b and `:1993` (held block) |
| 6 | GEN-SH-RUN | `internal/gen/sh` (test files only) | sonnet: tests only | GEN-SH | S | §5.2: every fixture sourced in bash (twice, in a function), and in dash and busybox without arrays (SH-21); bytes and names equal the reference's; `_LEN` on every list; the hostile table; no sentinel file; the bash version logged |
| 6 | BUILD-SH | `internal/build` | sonnet, opus review (as v0.5's BUILD-BINOWN) | GEN-SH | M | §4.4: `shgen.Generate` and `shgen.Paths` in place of the `nil` rows; SH-05's ownership (`E8001`, `E8029`, `W8030`, `canon.outputs` never a stray, a forged marker reported); ruling B5's two proofs for `.env`; `E8152` on `app.env` and `App.env`; a txtar each |
| S4 | S4 | the orchestrator | — | BUILD-SH | — | §8.2: `progen-nightly`, the two fuzz targets 10 minutes each, a light dry run; a hard barrier |
| 7 | EDIT-SHEMIT | `internal/edit` | **opus**: edit semantics | BUILD-SH, S4 | XS | §4.5: `emitsData` and `emitted` cover `bash` and `env`, `const`s included; the rename test (SH-18), which re-checks through `build`; API.md E34 and L5 (held block) |
| 7 | CLI-SH | `internal/cli` | sonnet: wiring | API-SH, BUILD-SH, S4 | S | `--target bash\|env`, the report order, `usageTarget` and `errBadTarget` (§4.5), help text, goldens regenerated and read |
| 7 | GOLDEN-SHRUN | `internal/testkit/golden` | sonnet: tests only | GEN-SH, BUILD-SH, S4 | M | §5.4: `TestShellRoundTrip` over a fixture example first, then every example with a shell output, its reference decoding each JSON golden with the value's type; IMPLEMENTATION-PLAN §7.1 (held block) |
| 7 | PROGEN-SH | `internal/testkit/progen` | sonnet: generators of tests | IR-SHPLAN, BUILD-SH, S4 | S | §5.5: an operator for each of the two new codes in place of IR-SHPLAN's `gaps.txt` lines, or a line kept with its reason; `TestCoverage` green |
| 8 | EX-SHELL | `examples/features/shell` (new); the `targets_test.go` row | sonnet: an example | GOLDEN-SHRUN, CLI-SH | S | P1 §8.5's package: scalar `const`s (a quote, a `$`, a line break, a `Duration`, a `Float`), a service record with a `none` optional and an `input` field, a small table with a retired entry, a map of scalars, a list of scalars and a list of records; `emit bash`, `emit env { prefix: "APP_", values: [<its rule-B-safe scalars>] }` (the `$` and the line break are `envChar` and stay out of it), `emit json` of its `let`s; goldens by `-update`, diff read; MANIFEST; the refusals as txtar cases, never dirty fixtures (DOCTRINE §4); `TestShellRoundTrip` passes on it |
| 8 | REALDATA-SH | `tools/realdata-compile.sh`, `Makefile` | sonnet: a tool | GOLDEN-SHRUN | S | §5.5: the `SH_PATCH` input, applied after `RD_PATCH`, exit 2 when it does not apply (a test with a patch that does not apply); the `bash` and `env` kinds; PASS on the day's Resource with `SH_PATCH`, run once by the orchestrator, logged |
| 9 | GUIDE-SH | `internal/cli/guide` | sonnet: guide text | EX-SHELL | S | `emit.md`'s section "Shell and env files" (what each target writes, the name rule, `none` as `unset`, `_LEN`, bash ≥ 4.2, `. ./config.sh`, "never source an env file", SHELL.md §10's pitfalls and cost, the array-to-scalar limit of SH-10, the reserved names per target); `index.md`'s row; `errors.md` rows for every new code and variant; `changes.md` "What 0.5.1 changes"; every recipe passes `canon check`; guide tests green |
| 10 | CLEANUP-051 | as found | sonnet, opus review | every other unit | S | helpers written twice (`make audit`, `dup-in-repo`) and dead code; no golden moves (a golden diff is a bug) |

**Counts.** 20 units: 5 opus (BIN-FNSROWLEN, CHECK-SHEMIT, IR-SHPLAN, EDIT-SHEMIT, GEN-SH), 15 sonnet. By size: 6 XS,
9 S, 4 M, 1 L. BIN-FNSROWLEN and ROOM-IR-051 are conditional. S0-S2, S4 and the release are outside the count, as in
ADR-0028 §15.6.

**The tier exception** (finding F22). API-SH changes a frozen contract (§1) yet is built by sonnet: it adds two
constants and a list entry and changes no behaviour of an existing target, as v0.5's API-OUTSHA added `TargetBin`,
`Output.SHA256` and `VersionInfo.Binary` (sonnet: "additive API, golden-checked", ADR-0028 §4). Its review is opus, and a sonnet build that fails review twice moves to opus.

**Merged from the passes** (ruling B10): P1's 12 units are kept with P1's names (P4's TESTKIT-SH, PROJECT-SHTARGET,
IR-SHEMIT, GEN-SHELL, BUILD-SHOWN, API-SHTARGET, CLI-SHTARGET and GUIDE-SHELL are the same units under P1's names
TESTKIT-SHELL, PROJECT-SHTPL, IR-SHPLAN, GEN-SH, BUILD-SH, API-SH, CLI-SH and GUIDE-SH); P4's ROOM-IR-051, GATE-SH,
EDIT-SHEMIT, GOLDEN-SHRUN, PROGEN-SH, REALDATA-SH and CLEANUP-051 are added; BIN-FNSROWLEN comes from ruling D6. Where
the passes sized or tiered one unit differently, the larger size and ADR-0028 §0 addition 6's tier are taken:
CHECK-SHEMIT is opus (P1: sonnet), IR-SHPLAN is L (P1: M). EDIT-SHEMIT waits for BUILD-SH (P4: after CHECK), since
`edit` re-checks through `build`.

### 8.4 Landing groups

| Group | Units | Why together |
|---|---|---|
| LG-SHTARGET | PROJECT-SHTPL, CHECK-SHEMIT, IR-SHPLAN (with its grant on `internal/build/constants.go`) | a target word `project` and `check` accept must be judged by stage E in the same gate (`TestTemplateTargetsMatchEmitTargets`, IR-SHPLAN's new test), and `build` must not index past its per-target arrays on that word (§4.2: `collide.go:113`, `emit.go:264`); PROJECT-SHTPL and CHECK-SHEMIT wait parked (ADR-0028 §0 addition 8: at most 3) while IR-SHPLAN builds |

Every other unit lands alone or two or three to a gate, as ADR-0028 §15.3 batches them; BIN-FNSROWLEN lands alone, in
the first gate after b00.

### 8.5 The critical path

S0, S1, S2, then DIAG-SH → PROJECT-SHTPL → CHECK-SHEMIT → IR-SHPLAN → GEN-SH → BUILD-SH → S4 → GOLDEN-SHRUN →
EX-SHELL → GUIDE-SH → CLEANUP-051, then the release: 10 units and S4 in sequence, three of the units opus M or L. Off
the path: BIN-FNSROWLEN, ROOM-IR-051 and TESTKIT-SHELL (wave 1), GATE-SH, API-SH, GEN-SH-RUN, EDIT-SHEMIT, CLI-SH (it
gates EX-SHELL but finishes beside GOLDEN-SHRUN), PROGEN-SH, REALDATA-SH.

### 8.6 Estimate

- **Units run.** 20 planned; expect about +35-45% added by reviews, fuzzers and integration (P4 §4.4): about 27-29
  units run.
- **Hours**, the larger of two methods (P4 §4.4's method):
  - by pace, 27-29 run units at 1.4-2.0 units an active hour: 14-21 h;
  - by the critical path, at P4's unit costs (S about 2 h, M opus 3-5 h, L opus 6-10 h; XS taken as 1-2 h; M sonnet
    taken as M opus): DIAG-SH 1-2, PROJECT-SHTPL 1-2, CHECK-SHEMIT 3-5, IR-SHPLAN 6-10, GEN-SH 3-5, BUILD-SH 3-5,
    GOLDEN-SHRUN 3-5, EX-SHELL 2, GUIDE-SH 2, CLEANUP-051 2: **26-40 h**;
  - S4, about 2 h of machine time on the path (§8.2);
  - the release, about 10 h 40 (§9);
  - S0-S2: not estimated by the passes.

  So **about 39-53 active hours** with S4 and the release, S0-S2 apart. P4 estimated 35-40 h
  for its 17 units; the difference is DIAG-SH and PROJECT-SHTPL on the path, IR-SHPLAN sized L, and S4.
- **Calibration, quoted from P4 §4.4:** v0.4 (ADR-0028 §15.6) "planned 105 units … took 16 calendar days and about 103
  active hours, with 149 units"; "median unit 2.7 h"; "L opus units 6-10 h"; "10 of about 13 sonnet
  generator-semantics units failed twice". v0.5 so far: "92 of 104, 28 added" (+30%), about 60 active hours from commit
  timestamps (a lower bound), about 2 run units an active hour (v0.4: 1.45). The TypeScript target's first commit took
  seven review rounds, then 17, 5 and 28 follow-up `gen/ts` commits over three releases: a new target's generator
  draws reviews.

## 9. Release (D-POINTREL)

Release only when every unit of §8.3 has landed, CLEANUP-051 last; `meta/owed-v051.md` has no unruled line; the spec,
DECISIONS and `meta/` are in sync. There is no language-version unit (§7.1). ADR-0028 §16 binds (no agent during the
long steps, `run_in_background`, a heartbeat, a finding pauses the release, a fix lands through a gate and the failed
phase restarts), with paths under `/var/tmp/canon-v051/` and the compiler version 0.5.1.

1. **`make check`** through `gate.sh` on a clean `main`, with `CANON_REQUIRE_WATCH=1` and `common.txt`'s switches
   (`CANON_REQUIRE_SHELL` included). Its last line is `exit=0`, or the release stops.
2. **`rel.sh`**, phases A, B, C and X in order, as v0.5.0's release ran them (ADR-0028 §16.1 step 2 and §16.3):
   - phase A: `make stress`, `make fuzz-edit`, every fuzz target of the module 3 minutes at `-parallel 4` under 3G
     (`FuzzShQuote` and `FuzzEnvQuote` join the loop: about +6 minutes), `make fuzz-open-binary`;
   - phase B: `make progen-nightly`, `make fuzz-formulas` on three seeds (546), `make fuzz-reader`, `make fuzz-binary`
     (638), `make fma-scan`;
   - phase C: the bench A/B with tree A `git archive v0.5.0` (a B/A regression over 10% is a bug), `make bench-scale`,
     `make bench-conform`, `make bench-binary` (642);
   - phase X: `GOOS=windows` and `GOOS=darwin` vet; `go test -race` over v0.5.0's list plus `internal/gen/sh` and
     `internal/testkit/shell`; then, after phase X and alone, the UBSan run as v0.5.0 ran it.
3. **The candidate**, `CompilerVersion=0.5.1`, from a clean checkout; `canon version` reads `canon 0.5.1 (<sha>)`,
   `language 0.2` and v0.5.0's formats line.
4. **Resource dry run** against the pinned 0.5.0: every output 0.5.0 writes is byte-identical (D-POINTREL point 2):
   0 changed lines, classified by script, a moved line a bug unless a fix of this run names it. Expected new findings:
   none (no Sovereign package declares `emit bash` or `emit env`). `RD_PATCH` expected empty. Costs (`check`, `build`
   user CPU and peak RSS) are logged beside 0.5.0's, interleaved, at the same load.
5. **`make realdata-compile`** with `RD_PATCH` (expected empty) and `SH_PATCH` (§5.5), the script applying
   `SH_PATCH` to the scratch copy after `RD_PATCH` and exiting 2 if it does not apply, must PASS (394, D-SHTESTS):
   every C++, Go, TypeScript, bash and env unit. `SH_PATCH` is logged in full in the acceptance entry and attached to
   the reply as the adoption recipe; it is never committed (DECISIONS 29). Its table goes into the reply.
6. **`make realdata-binary`** with v0.5.0's `BIN_PATCH` rewritten against the day's Resource must PASS (643).
7. **Tag and dist**: `make tag VERSION=v0.5.1`, `make dist VERSION=v0.5.1`, `sha256sum -c`; the extracted `linux_amd64`
   reads `canon 0.5.1`. Nothing is pushed and nothing installed unless Louis says so in this run; an install keeps the
   previous binary as `~/.local/bin/canon-0.5.0`.
8. **The reply**, `meta/handoff/<date>-canon-reply-v051.md`, for the Sovereign sessions:
   - **What changed**: the two targets (D-SHEMIT, D-ENVEMIT and the others by number); nothing else.
   - **Upgrade notes**: none required; every output identical (step 4's count).
   - **New**: §4.7's "Sovereign impact"; how to adopt (`emit bash { out: "<x>.sh" }`, `emit env { out: ".env" }`,
     `prefix`, `values`); **an env file is never sourced**; bash 4.2 or later for a file with arrays (macOS's
     `/bin/bash` 3.2 sources only a file without them); the sourcing cost (SHELL.md §10).
   - **Numbers**: step 1's stamps, phases A-C, the A/B, the dry run's costs, `realdata-compile`'s bash and env rows, the
     checksums.
   - **Recorded misses**: every stall, red gate, timeout and reversed ruling of the run, from the logs.
   - **What stays owed**: `meta/owed-v051.md` and §10, each with its trigger; the opt-in nine-reader probe first.
   - **Not verified**: §12.
   - **Reported to the v0.5.0 run**: BIN-FNSROWLEN's fix, if ruling D6 applied (§8.3).
9. **Release notes** at `/var/tmp/canon-v051/notes-v0.5.1.md`, copied to `meta/handoff/<date>-release-notes-v051.md`,
   in v0.5.0's GitHub layout (downloads and `checksums.txt`, What changed, Upgrade notes, Verification; no
   service-internal path: the repository is public). They say: two new emit targets, `bash` and `env`; the language is
   unchanged (`canon: "0.2"`); no existing output changes; an env file is for Docker, compose, systemd and dotenv
   readers and is never sourced; the bash floor (4.2, run on 5.1-5.3); what was not verified. Publishing is Louis's
   (ADR-0028 §16.1 step 14).

**Forecast.** About 10 h 40 on the clean path: ADR-0028 §16's 10 h 35 plus the two fuzz targets of phase A; the
consumer compile of v0.5's step 8 is not repeated (no output moves).

## 10. What stays out, each with its trigger or reason

| Out of 0.5.1 | Reason | Trigger to revisit |
|---|---|---|
| Variants in either target | new surface for a point release (P1 §2.3). The design is recorded: the tag at `N_KIND` and the union of every case's leaves, unset outside the active case, names still static | a consumer asks for a variant in a shell file |
| A collection inside a collection's element | bash has one array level; the way out is a projecting `let` | none planned |
| Collections in `env` (a separator-joined value) | the separator and its escaping would be a convention Canon picks silently; a `String` `let` with `join` makes it visible | none planned |
| A `@bash(name:)` / `@env(name:)` override | `prefix` and naming the declaration reach every name a reader fixes; an override adds an annotation family to four documents (P1 open point 5) | a reader's name that no declaration name and prefix can give |
| A bash version guard in the file | a guard needs `return`/`exit` logic in a data file; the shell's own error names the line (P1 open point 6) | none |
| zsh, ksh, fish, csh, PowerShell | not requested; each its own quoting and arrays | a consumer's request |
| A POSIX-arrays form (keys mangled into names) | names would depend on the data; dash sources it quadratically (23.04 s against 0.34 s), bash's RSS doubles (§2) | none |
| An `emit sh` target, or a `dialect:` option | two rules behind one word; a collection-free `bash` file is already POSIX sh (SH-21, ruling B1) | none |
| A `sourceable: true` env option (rule A) | two rules behind one target; rule A refuses 81.8% of the real label strings (§2) | none |
| `readonly`, `export` in the file | a second `source` fails under `readonly`; the reader exports what it wants (SH-22) | none |
| `Duration` as Canon text or seconds; honouring `@json(unit:)` | text cannot be computed with in a shell; seconds lose precision; `@json` annotations are the JSON wire's (P1 open point 2) | none |
| A default prefix from the package path | 41-character names, useless for Docker without `prefix: ""` (P1 §3.1) | none |
| A directory mode, one file per value | a script sources one file; names carry the value's name (P1 §2.3) | none |
| An error past 1,000,000 array elements | arbitrary: nothing breaks there, it is slow (P1 §6) | none |
| ShellCheck in any gate | 292.6 s and 11.9 GB on the real `items` file; the directive disables it (ruling B4) | none |
| The nine-reader env probe in `make check` (Docker, compose, systemd and npm packages are machine facts) | not in `make check` (P1 §8.4) | **owed after 0.5.1**: an opt-in `env-readers` target running P1's probe where those readers exist (P1 open point 9) |
| Reading a shell or env file back; encoders writing data from the consumer's program | v0.6's (roadmap §6; ruling A5) | v0.6 |

## 11. Calls flagged for Louis

None blocks the run; each default is the design as written. The status file states them until he answers; an answer
that changes one stops only the units it names.

1. **"parse/write"** (ruling A5). Louis asked, for C, for a way "to parse/write config from canon". These releases
   write files and generate readers; writing data from the consumer's program (encoders) stays v0.6's. For 0.5.1: a
   shell or env file is written by `canon build` only, and nothing reads one back. Default: as written.
2. **A frozen contract outside `api/canon.go`** (ruling A6). `api` gains `TargetBash` and `TargetEnv` and `ir` gains
   two targets, a field and an exported plan, all additive under IMPLEMENTATION-PLAN §4's review rule, as `TargetBin`
   was; `api/canon.go` is not edited. CLAUDE.md lists a frozen-contract change outside §4's rule as Louis's. Default:
   §4's rule applies.
3. **The target words `bash` and `env`** (ruling B1). `sh` would promise POSIX for files that hold arrays; `dotenv`
   names one library. A collection-free `bash` file is promised POSIX (SH-21). Default: `bash`, `env`.
4. **An env file must never be sourced** (ruling B8). Rule B lets a value hold spaces and `; & | < > ( ) ~`, which
   Docker, compose, systemd and dotenv read as written and a shell runs. The alternative, rule A, refuses 81.8% of the
   real label strings. Default: rule B, and SHELL.md opens with the warning.
5. **Shell names follow JSON wire names** (ruling B6). A field `heal: Int @json("nHeal")` gives `…_N_HEAL`, not
   `…_HEAL`, so a legacy wire name shapes the script's names; in exchange a rename by `canon edit` keeps them. Default:
   wire names.
6. **`const`s are written by default** (P1 open point 3). Without `values`, a `bash` emit writes every public `const`
   and `let`; a package with a constant of a shape the target refuses needs a `values` list (194 of the real project's
   5,550 public constants are collections or records). Default: as written.
7. **bash 4.2 is the floor**, macOS's `/bin/bash` 3.2 included only for files without arrays (ruling B9). Default: as
   written; no guard in the file.
8. **New test toolchains in IMPLEMENTATION-PLAN §11** (finding F8). CLAUDE.md lists "a new third-party dependency (it
   also needs a row in IMPLEMENTATION-PLAN §11)" among what is forbidden without asking Louis. bash, dash and busybox
   sh, and node's `util.parseEnv` if TESTKIT-SHELL's probe qualifies it (§5.1; node itself is already required by
   `CANON_REQUIRE_TS`), are test toolchains, never imported by the compiler, as Louis ruled for the TypeScript
   compiler in DECISIONS 277 ("a test toolchain, like `g++` for C++, never as a dependency of the compiler", Louis,
   2026-10-02). Default: §6's §11 row as written, no Go dependency added. **Ruled** (Louis, 2026-12-15: "Yes its fine
   test tools you dont need to ask me if you feel its relevant"): the rows stand, and a test toolchain the compiler
   never imports is from now on the orchestrator's call, its §11 row included (CLAUDE.md).

## 12. What could not be verified

From P1 §10, P4's "Could not verify", the review, and this assembly:
- **Reported by P1, result files not kept**: the 24 of 258 strings bash 5.1.16 corrupts in compound assignments (the
  count is from P1's terminal; `ctlesc/` keeps the generator, readers and inputs, so a builder can rerun it in the
  `mssql/server:2022` image), and the 168 of 168 failing mutant runs with 5 and 4 sentinel files (`fuzzmut/` keeps the
  failing files and 4 sentinel files, no summary). `fuzzq-seed7.txt` is itself transcribed from the terminal.
- Only the `en_US.UTF-8` run on bash 5.3.9, and bash 5.1.16 in docker, were sourced twice inside a function.
- bash 3.2 and 4.2-5.0 (no binary on this machine): the 4.2 floor comes from the documented constructs; bash 5.2.21 is
  present and was not fuzzed. macOS's `/bin/bash` 3.2 failing at `declare -g` is from its documentation, not a run.
- python-dotenv, Podman's `--env-file`, Kubernetes and kustomize env files, Docker Desktop on other systems, `docker run`
  itself (it shares `docker create`'s parser), systemd's line limit (1 MiB per its source, untested).
- node's `util.parseEnv`: P1 did not measure it; P4 proposed it. TESTKIT-SHELL's first acceptance decides whether it
  reads rule B's 310 probe values as the seven measured readers do (§5.1); whether the Node 20 that CI pins has it (it
  appeared in Node 20.12) is not checked.
- SH-23's refusals of a tab, `"`, `'`, the backtick and U+0085 inside a value are a strictest-option choice: the seven
  readers read them alike there. The other C0 controls, DEL and the C1 controls other than U+0085 were not probed.
- The prototype read `emit json` files, not the IR: number texts are identical bytes there (WIRE §7.2), but the enum,
  `ref` and `Duration` mapping, `input` skipping, the `const` selection and the type-level shape rule are specified,
  not exercised. Its names used the JSON wire names of `items` (`dwItemKind1`), which ruling B6 now makes the rule, so
  its byte counts stand for wire-named fields.
- No count of collisions or reserved names on the real project (it needs the IR's names).
- CPU figures at a load of 9-11 (P1) and about 15 (P4): ±20%; RSS is stable.
- The hour estimates extrapolate (P4: v0.5's active hours come from commit timestamps).
- The gate cost of §5.6 is P4's estimate, made with ShellCheck in; it is measured by GATE-SH.
- Windows and macOS shells, and every CI image: CI is down.
- The `TestShellRoundTrip` design for `const`s: `emit json` does not write constants, so constants are compared with the
  IR's values only (§5.2), never with a JSON golden.

## 13. Open for the orchestrator

### 13.1 Discrepancies between the inputs and the repository

Each was found re-reading `17c66806` while assembling; the text above follows the repository. All are accepted as
resolved here (ruling E1), and the review confirmed them.

- **D1.** P1 §2.2 and §8.3 refuse a `UInt64` above 2^63−1 (`int64`). It cannot exist: TYPES.md §7.2 limits `UInt64` to
  `0..=9223372036854775807`, every integer is a signed 64-bit `Int` in expressions, and `value.Int` holds an `int64`
  (`internal/value/scalar.go:27-31`). The variant is dropped; the new value-level code has five variants, not six.
- **D2.** P1 §8.1 names `wire.NumberText` (`internal/wire/number.go:13`) as WIRE §7.2's encoder. It is the canonical
  text of a number token a decoder read, given its token. The encoder is `types.FloatText(x, bits)`
  (`internal/types/format.go:10`), as `internal/wire/encode.go:73` uses it; integers are `strconv.AppendInt`
  (`encode.go:30`). §4.3 cites the encoder.
- **D3.** P1 cites `check.ConvertCase` at `internal/check/wire.go:338`; the function is at `:339`.
- **D4.** P4 §2 lists `E8016` and `E8018` among the free codes. ERRORS.md's header retires both, never to be reused
  (`E8016` merged into `E8153`; `E8018` removed by DECISIONS 323). `E8006` and `E8024` are unused as errors, but their
  numbers are `W8006`'s and `W8024`'s; ERRORS.md has such pairs elsewhere (`E1001` and `W1001`), none in E80xx. §3.5
  points S2 at numbers no code uses.
- **D5.** P4 §1.1's references, corrected in §4.6: row 6 (`emits.go:225-235`) is decided at `:224`; row 24
  (`place.go:107-128`) is `adoptable` at `:108-110` and `marked` at `:118-129`; row 29's loop (`build.go:99-104`) is at
  `:103`; row 30's `emitsData` is `renamewire.go:274-286` and `emitted` `:288-308`.
- **D6.** P4 §1.1 row 38 and §2.1 give `testkit/sh` a row in IMPLEMENTATION-PLAN §3. `TestDependencyRule` counts a
  package under `testkit`'s row (`internal/testkit/deps_test.go`; `testkit/cxx` and `testkit/tsc` have no row of their
  own); only `gen/sh` needs one.
- **D7.** P1 §0 says element-wise arrays are "also faster … and smaller in memory". Faster on both real tables, yes;
  smaller only on `itemTexts` (26,564 against 36,120-36,440 KB). On `items`, element-wise is 119,904 KB against
  111,336-112,836 KB compound (`measure-elements.txt`, P1 §6). P1 §3.2's "1.6× smaller in RSS on items" (associative
  against flat) is 1.8× by its own table (215,492 / 119,904). §2 quotes the measured figures.
- **D8.** A stray scan that reads `#` markers would read a package's `canon.outputs`, whose first line is the same
  marker (DECISIONS 326; `internal/build/constants.go:87`), as a stray wherever an emit writes into the package's
  directory. Neither pass noted it. SH-05 reads the `#` marker only on file names SH-02 allows (O12).
- **D9.** P1 §2.2 maps a map key "by the key's wire text (WIRE §5.8)", which, for an enum under `@json(codes)`, is its
  code, while P1's scalar row writes an enum "never the code, even under `@json(codes)`" (O3).
- **D10.** `SPEC.md:119`'s target list (`go, cpp, ts, json, view`) is stale today (P4 noted it); S1 fixes it (§6).
- **D11.** P4's `CANON_REQUIRE_SH` required ShellCheck (P4 §3.1) and P4 planned a ShellCheck golden lint; ruling B4
  removes both. P1's harness required bash and dash; P4's adds node. §5.1 follows P4 less ShellCheck (O9).

### 13.2 Rulings on the first draft's open points (one line each; the body states the rule)

- **O1** (`path:` and `pairs:` field names, ruling E2): the default; documented in SH-18.
- **O2** (a wire name that is no identifier, E2): refused; `E8011` `derived` (SH-15, after finding F24).
- **O3** (an enum key under `@json(codes)`, E2): its wire value (SH-11).
- **O4** (`.env.<word>`, E2): `<word>` is one or more of `A-Z a-z 0-9 _ -` (SH-02).
- **O5** (a `bash` `out` starting with `.`, E2): refused, with its reason (SH-02).
- **O6** (a selection that writes nothing, E3, overruling the default): refused, `E8009` `shellEmpty`, judged on types
  (SH-04, §3.5, D-SHEMIT).
- **O7** (the value-level code, E2): a new code (§3.5).
- **O8** (the plan's handoff, E2): `PlanShellNames` and its types (§4.2).
- **O9** (`util.parseEnv`, E4): required only if it reads rule B's 310 probe values alike, else the Go reference reader
  alone (§5.1, D-SHTESTS).
- **O10** (the report order, E2): `go, cpp, ts, json, bin, bash, env, view, text` (§4.5).
- **O11** (a `none` record element, E2): absent from every leaf array (SH-10).
- **O12** (the `#` stray marker, E2): read only on SH-02's names (SH-05).
- **O13** (the real-data patch, E2): `SH_PATCH`, applied after `RD_PATCH`, exit 2 when it does not apply (§5.5, §9).
- **Rulings on the review**: every list writes `_LEN` (SH-11, F4); `env` reserves only `PATH`, `LD_` and `DYLD_`
  (SH-17, F5); one value finding per field, precedence `nul`, `envChar`, `envEnd`, none under a type refusal (SH-25,
  F6); a `Case` type is refused as a variant (SH-13, F11); a light S4 after BUILD-SH (§8.2, F21); API-SH sonnet with an
  opus review (§8.3, F22); `E8011` `derived` reused, `E8005` `shell` and the other new variants kept with their
  reasons (§3.5, F24); precompute skips `bash` and `env`, `W8031`'s walk keeps them (§4.2, F27); rule B implemented
  once, in `ir` (§4.2, F28); BIN-FNSROWLEN first if `decode_chunk.go:37` is unfixed at the tag (§0, §8.3, ruling D6).

### 13.3 Readings taken while applying the rulings, for the orchestrator to confirm

- **"Every indexed array gets `<N>_LEN`"** (F4) is read as every list, `[S]` and `[R]`. The `_KEYS` arrays, dense by
  construction, get none (`${#N_KEYS[@]}` counts them); writing `N_KEYS_LEN` too would be the other reading.
- **Two type-level refusals on one path** (F6 rules value against type, not type against type): the walk stops at the
  outermost part with no form, so a `Range` inside a list under `env` is the list's `E8019` `env` alone (SH-13).
- **A `Case` type** (F11) is refused as a variant because its value is a variant's, written with its tag
  (WIRE.md §5.6); the existing `CaseField` kind's way out ("type it as the variant") would lead to the variant ban, so
  the shell variants' own way out (a record holding the case's fields) is named instead.
- **SH-10's re-sourcing claim** (F20): fixed in the claim, not by an `unset` before every scalar, which would change
  P1's byte-exact samples and double the file's lines; bash 5.3.9 shows the array-to-scalar residue (§2).
