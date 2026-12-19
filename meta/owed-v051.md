# Owed list, v0.5.1 run (ADR-0029 §0 point 4; ADR-0028 §0 addition 4)

One line per item a builder, reviewer or recon reports as owed, written the same hour, with a unit name or
"out: <reason>". The status file and the reply are generated from this list. The release starts only when no line is
unruled.

| # | Date | From | Item | Ruling |
|---|---|---|---|---|
| 1 | 2026-12-19 | ROOM-IR-051 review (NIT 4) | `internal/ir/constants.go` lines already over DECISIONS 678's three names a line before v0.5.1 (about :292-293, :347, :425 five unrelated names, :457 four) | CLEANUP-051 (if `ir`'s room allows; behaviour-neutral) |
| 2 | 2026-12-19 | PROJECT-SHTPL | `internal/testkit/progen/testdata/coverage.txt` is stale after the shell targets' new variants (informational; TestCoverage passes) | IR-SHPLAN (holds progen's `gaps.txt` grant): `go test ./internal/testkit/progen -run TestCoverage -update` in LG-SHTARGET; else PROGEN-SH |
