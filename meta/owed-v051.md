# Owed list, v0.5.1 run (ADR-0029 §0 point 4; ADR-0028 §0 addition 4)

One line per item a builder, reviewer or recon reports as owed, written the same hour, with a unit name or
"out: <reason>". The status file and the reply are generated from this list. The release starts only when no line is
unruled.

| # | Date | From | Item | Ruling |
|---|---|---|---|---|
| 1 | 2026-12-19 | ROOM-IR-051 review (NIT 4) | `internal/ir/constants.go` lines already over DECISIONS 678's three names a line before v0.5.1 (about :292-293, :347, :425 five unrelated names, :457 four) | CLEANUP-051 (if `ir`'s room allows; behaviour-neutral) |
| 2 | 2026-12-19 | PROJECT-SHTPL | `internal/testkit/progen/testdata/coverage.txt` is stale after the shell targets' new variants (informational; TestCoverage passes) | out: `coverage.txt` is git-ignored and absent (CHECK-SHEMIT's report, confirmed by its reviewer); TestCoverage only logs. Nothing to commit |
| 3 | 2026-12-19 | GATE-SH review (forward NIT) | A run whose oracle calls `shell.Find` must carry `CANON_REQUIRE_SHELL=1` or a missing tool reads as a pass: S4's and the release's FuzzShQuote / FuzzEnvQuote runs, and `make realdata-compile`'s shell kinds | GEN-SH and IR-SHPLAN (their fuzz targets and §7.7 lines); REALDATA-SH (fail, not skip); `s4.sh` exports it already |
| 4 | 2026-12-19 | IR-SHPLAN review (NIT) | `internal/ir/constants.go` at 499 of 500 lines after IR-SHPLAN | any later unit adding an `ir` constant runs a ROOM step first (DECISIONS 678); else CLEANUP-051 |
| 5 | 2026-12-19 | IR-SHPLAN re-review (NIT 1) | a package with a code emit and a shell emit reports one bad dependent branch twice (E8017 at the type for the code emit, at the selecting `let` for the shell emit; spans differ, the bag keeps both) | out: per the ruling ("once per type per emit"); message placement only, both findings true |
| 6 | 2026-12-19 | IR-SHPLAN re-review (NIT 2, 3) | E8151 `shell` on a collection's element names the collection with the element's type (`value spans of type Range`); `dependent()` reports only the first unwritable branch | out: wording (ADR-0028 §0: messages go to the owed list); recorded for v0.6 |
| 7 | 2026-12-19 | GEN-SH-RUN re-review (NIT) | the dependent-map shell rows are proved against hand-built types, not against IR built by check | EX-SHELL: its example holds `{e in t: D(e)}` with a Never branch and `{e in t: R(e)}`, sourced and compared by GOLDEN-SHRUN's round trip (§5.4); **12-20: done (b11b: `aims`, `aimsBare`, `slots`)** |
| 8 | 2026-12-19 | GEN-SH-RUN re-review (NITs) | the working-directory guard of the mutant tests sits in the callers, not in `mutantProblems`; the reference's "a none is an absent leaf" applies to every non-record leaf, not only dependent types | CLEANUP-051 (tests only) |
| 9 | 2026-12-19 | PROGEN-SH review (NITs) | `ops_shell_test.go` types `"bash"`/`"env"` where `harness_test.go` names targets (`kindGo`, ...); `TestShellOperators` is the third copy of the every-placement loop (`ops_emit_dirs_test.go`, `ops_paths_unit_test.go`); the E8156 operators are judged by code, not variant | CLEANUP-051 (tests only; the variant check if the harness grows one) |
