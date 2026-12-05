# Owed list, v0.5 run (ADR-0028 §0 addition 4)

One line per item a builder, reviewer or recon reports as owed, written the same hour, with a unit name or
"out: <reason>". The status file and the reply are generated from this list. The release starts only when no line is
unruled (ADR-0028 §16).

| # | Date | From | Item | Ruling |
|---|---|---|---|---|
| 1 | 2026-12-05 | Gametop handoff 12-03 §1 | An encoder for runtime values in `types` mode (Go, TS) | out: v0.6, runtime values and messages (roadmap §6; ADR-0028 §1 "Not in v0.5"); answered in the v0.5 reply |
| 2 | 2026-12-05 | Gametop handoff 12-03 §2 | `@json(inline)` for a record field | out: not in ADR-0028; answered in the v0.5 reply with its version or "not planned" |
| 3 | 2026-12-05 | Gametop handoff 12-03 §3 | A switch that refuses an unknown key in a decoder | out: not in ADR-0028; answered in the v0.5 reply |
| 4 | 2026-12-05 | Gametop handoff 12-03 §4 | Running a record's `check`s in generated decoders | out: not in ADR-0028; answered in the v0.5 reply |
| 5 | 2026-12-05 | Gametop handoff 12-03 §5 | Typed constants `const NAME: Type = value` | out: a language change; v0.5 keeps `canon: "0.2"` (D-BINLANG, 617); answered in the v0.5 reply |
| 6 | 2026-12-05 | Gametop handoff 12-03 §6 | One-target constants; a pattern from a refinement; TS strict flags (`noUncheckedIndexedAccess`, `noImplicitOverride`); the conformance test's module path | out: not in ADR-0028; the TS strict flags are checked against D-TSCCLEAN (663) when the reply is written; answered in the v0.5 reply |
| 7 | 2026-12-05 | S1 grep rule | BINARY.md §6.1 step 1's parenthetical naming `rt.ReadBinFile`, held from S1 | GO-BIN-RT (orchestrator restores it in that commit) |
| 8 | 2026-12-05 | S1 | SPEC.md §14.4, §4's block, held with §5's | IR-FPV2 |
| 9 | 2026-12-05 | S1 | CLI.md §3.14's "on three lines" sentence, held with the formats line | BIN-ENCODE |
| 10 | 2026-12-05 | S1 (§12.14) | DECISIONS 660 (D-OPTTWICEEACH), held | IR-OPTFIRST (orchestrator writes it in that commit) |
| 11 | 2026-12-05 | S1 (§12.14) | DECISIONS 675's last ruling sentence (`go.mod` per conformance output directory), held | EX-GOMOD |
| 12 | 2026-12-05 | S1 (§12.14 S-8) | API.md N1: NB1's `format` refusal's Detail, anchor not placeable without the code | out: S-8's Detail would be false for NB1 (its file parses) and break API.md W5 / DECISIONS 305; not applied, empty Detail pinned (log-2026-12-05) |
| 13 | 2026-12-05 | S2 | `internal/check/emit.go:225` comment keeps E8009 `cName`'s old wording | TIDY-V05 (check) |
| 14 | 2026-12-05 | S1 review | CODEGEN.md names `canonFromCode`/`canonLive` before §8.2 defines them (held) | GEN-TS-CODED (its reviewer confirms the references) |
| 15 | 2026-12-05 | S1 review | BINARY.md l.17 cites CONFORMANCE.md §9 before it exists (held) | GOLDEN-BINVERDICT (its reviewer confirms) |
| 16 | 2026-12-05 | SYNTAX-DEFINESLET | an `internal/ir` E1118 txtar: `@cpp(defines:)` on a `local let` | IR-CODED |
| 17 | 2026-12-05 | TYPES-CODEFIELD review | IMPLEMENTATION-PLAN §4.2's `CodeField` comment could state the two-fields ruling (the first in field order, log-2026-12-05) | out: the code's comment and test carry it; §4.2's comment already says "the @stable integer field"; spec text unchanged (no DECISIONS item: a recovery after E6003, not a rule) |
| 18 | 2026-12-05 | BIN-TEXTS | `diag.ErrVariant` is unexported (`errVariant`) until a package outside `diag` matches it; ERRORS.md §2.2 names `diag.ErrVariant` | BIN-DECODE or BUILD-DECODE (exports it when it first uses it) |
| 19 | 2026-12-05 | BIN-TEXTS audit | 81 literals (3 in `ir/constants.go`, 78 in tests) hold E8154 template runs: `diag-message-inline` | TEXTS-SOURCE (added; lands with BIN-TEXTS, LG-BINTEXTS) |
| 20 | 2026-12-05 | TEST-LIMITS-PIN review | `canon test`'s test-run error cut (`addErrors` add-back of truncated errors, project.go ~l.269) is not pinned | TIDY-V05 (build): a pin with 4+ phase-2 errors under MaxFindings 3 |
| 21 | 2026-12-05 | BIN-TEXTS review | `reCppBinDef` could also match `if (!Fail(...)) {` and misses a trailing return type; call regexes match in comments | CPP-BINRT (the first unit with a `namespace bin` text; its reviewer checks the definition recognised) |
| 22 | 2026-12-05 | CHECK-MULTIEMIT | `internal/cli/guide/emit.md:74` still says "One emit per target per package (`E8002`)" | CLI-DECODE (writes emit.md's §4 lines: several emits of one code target) |
| 23 | 2026-12-05 | CHECK-MULTIEMIT | two comments in `internal/ir/emits.go` describe the old one-emit E8002 | IR-MULTIEMIT |
| 24 | 2026-12-05 | BIN-IR-ENTRY | `Package.Entry` indexes no `@reload` let (refPath rejects them); the encoder may need entries for a discriminant path through one (DECISIONS 636: readers take the arm from the tag) | IR-BIN / GEN-BIN (decide when the encoder computes a member; failing test first if a path is unencodable) |
| 25 | 2026-12-05 | IR-ARMONCE | an expression arm covering every value with a non-leaf scrutinee is still written twice (an unread Let name C++/TS refuse); C++/TS print `!(!x.has_value()) && *x` / `!(x === null) && x!` where CODEGEN §5.10 writes `x && *x` / `x !== null && x` | ARMONCE-GEN (added; ir.Unread + gen/cpp + gen/ts, after their current queue units) |
| 26 | 2026-12-05 | BIN-IR-ENTRY review (G2) | refs through a let path, into define tables or field collections on a discriminant path are not in `Package.Entry` | IR-BIN / GEN-BIN (decide with the encoder; refuse at build time or index, failing test first) |
| 27 | 2026-12-05 | BIN-IR-ENTRY review (G3) | BINARY §4.7: a record with a stored function is never zero-size although its stored part can write no byte, so a list of it takes 0 bytes per element against DECISIONS 607's reader bound | IR-BIN (owner of E8151 `zeroSize`; rule with a failing test, a DECISIONS item if the spec changes) |
| 28 | 2026-12-05 | BIN-IR-ENTRY review | IMPLEMENTATION-PLAN §4.5 does not list `Package.Entry`, `ZeroSize`, `DataMethods`, `PackageFns`, `StoredError` | TIDY-V05 (orchestrator spec sync of the frozen contract, DECISIONS 207) |
| 29 | 2026-12-05 | EVAL-EXPECTNONFINITE | a non-finite float inside a composite expect operand still prints `[-+.Inf]` (`types.FloatText` renders an unrounded Float32 overflow; TYPES §7.3: never a value) | out: message wording only, the finding is already reported (ADR-0028 §0: wording goes to the owed list); recorded for v0.6 in the reply |
| 30 | 2026-12-05 | EVAL-EXPECTNONFINITE review | an overflow widened by `Float(...)` still prints `got: -1e+39` (the check is by width); no CLI txtar for an overflow outside the expect (only the eval golden pins it) | out: message wording, the finding is reported (§0); the CLI case to TIDY-V05 (cli) |
| 31 | 2026-12-05 | TS-ENUM-INDEX | tsc's type-check of a generated module grows quadratically with an enum's size (5.6 s at 5k members, 20 s at 10k; ~30 s per compiler for Sovereign's 12,316-member text.client) | out: TypeScript's own checker cost on the union and member arrays; recorded in the reply for consumers |
| 32 | 2026-12-05 | TS-ENUM-INDEX review | NITs: enumindex_test.go's constants repeat literals bare in errors_test.go:44 and toolchain_test.go:53; decCodeMaps' doc lacks "a codes table is always paired with its own enum's members" (runtime text: 20 goldens move); -0 and a prototype-named key untested on the coded side | TIDY-V05 (gen/ts), with the next decode runtime change |
| 33 | 2026-12-05 | CPP-STDSCAN review | ADR §13.2 test 4 runs FuzzStdIncludesMatchesRegexps "in the release loop", but no Makefile target runs native Go fuzz targets in a loop (only fuzz-edit, fuzz-reader, fuzz-formulas) | §16 release acceptance: run every native fuzz target the v0.5 units add, 3 minutes each, logged |
