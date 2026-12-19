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
