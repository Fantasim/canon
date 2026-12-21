# Owed list, v0.5.2 run (ADR-0030 §0; ADR-0028 §0 addition 4)

One line per item a builder, reviewer or recon reports as owed, written the same hour, with a unit name or
"out: <reason>". The status file and the reply are generated from this list. The release starts only when no line is
unruled.

| # | Date | From | Item | Ruling |
|---|---|---|---|---|
| 1 | 2026-12-21 | S2 (held back) | ERRORS.md `E8003` `target` list gains `c` | CHECK-CEMIT: **done** in its branch (`a75e1f49`) |
| 2 | 2026-12-21 | S1 review 9, S2 (held back) | ERRORS.md `E1019` `target` list gains `c` | PROJECT-CTARGET: **done** (parked, `3ef52458`) |
| 3 | 2026-12-21 | S2 (held back) | ERRORS.md §1.4 kinds `CTranslatedFn`, `WayCTranslatedFn`, `CInputField`, `WayCInputField` | IR-CEMIT (with `wayOf` rows) |
| 4 | 2026-12-21 | S2 (held back) | ERRORS.md §1.6: `canon_c.h` joins the runtime helper texts, with `E3201` and `E3204`'s pairs | CRT / DIAG-CRT |
| 5 | 2026-12-21 | S2 review round 2 | ERRORS.md §1.4 kind `HeaderName` (a `header` value that is no bare word, `E8009` `kind`, DECISIONS 734) | CHECK-CEMIT: **done** in its branch (`a75e1f49`) |
| 6 | 2026-12-21 | S1 | CODEGEN §8a.2 CL-02 (walk order) and CL-16 (string length) placeholders | measured 12-21 (log): CL-16 (b), CL-02 field-major; LAYOUT-FORMS builds field-major; the orchestrator writes the spec text before GEN-C-TYPES |
| 7 | 2026-12-21 | S1 | CODEGEN §8a.10 sample | GEN-C-BAKED regenerates it from ADR-0030 §4.9's source |
| 8 | 2026-12-21 | SYNTAX-CANN | `internal/ir/rules_cppdefines.go` `targetAnnotations = {AnnGo, AnnTS, AnnCpp}` lacks `c` (and `annC` is unexported in `syntax`) | IR-CEMIT: `c` in `targetAnnotations`, E1118 for `@c` with its txtar, granted `annC` → `AnnC` in `internal/syntax` (log 12-21) |
