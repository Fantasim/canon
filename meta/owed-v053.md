# Owed, v0.5.3 run (ADR-0031)

One line per item, each ruled before the release. Carried in from [owed-v052.md](owed-v052.md): its rows ruled "after the release" or "v0.6".

| # | Item | From | Ruling |
|---|---|---|---|
| 1 | The test compile cache's cost: SPEED-CXX2 lands it | owed-v052 67 | gate b01 |
| 2 | A text-only batch runs six unrelated packages again | log 12-21, b23 | SPEED-TESTCACHE |
| 3 | macOS CI does not require the shells | owed-v052 27 | open |
| 4 | A `#define` named like a C view's member breaks a header included after it | FIX-C-EMPTY's review | 782 (4): accepted as in v0.5.2; GUIDE-CBIN writes the include order; 0.6.0 may reserve the names |
| 5 | The run's own Go cache (`/var/tmp/canon-v053/go-cache`, 40 GB on 12-23) | heartbeat 16:45Z | trimmed 12-24 of what was unused for 8 h (safe while tests run, as go trims itself); again at 80 GB; delete it at the end of the run |
| 6 | go's test cache does not see a changed `bash`, `dash` or TypeScript library (files outside the module) | SPEED-GATE's review | the Makefile passes the tools' identity in a variable the tests read; the speed pass's last unit |
| 7 | The shared TypeScript compile: a job whose file imports a library by path, holds `node_modules`, a link or a `package.json` with `types` goes alone (`importsStay` for Check too) | SPEED-GATE's second review | the speed pass's last unit |
| 8 | `TestCTraps` misses the removal of 2 of 7 trap sites (`constants.go:231`, `text/live_member.txt:12`); `expectTrap` accepts any signal | the same | the speed pass's last unit |
| 9 | The undo of a rename across packages loses a trailing blank line of a file (older than 0.5.3) | the small units' review | reproduce, then fix in `internal/edit` with the next edit unit; E37 promises the source back |
| 10 | `~/.cache/canon-audit-golangci-lint` holds 21 GB and nothing prunes it | SPEED-LAST | the audit tool trims its own cache (what no run used for 5 days), CLEANUP-053 |
| 11 | Race runs at three GOMAXPROCS values: at 2 and 4 only the tests that start goroutines (554 of `api`, 72 of `cli`, all of `lsp` and `workspace`, 23 elsewhere) | SPEED-LAST's proposal | S4-053 decides, on a list made by recording goroutine starts, not by a text search |
