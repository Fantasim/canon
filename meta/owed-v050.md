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
