import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""   detection, at most four bytes per file byte plus 4,096. A non-recursive value's stack is bounded
   by its type and stated per value. Reason:""",
"""   detection, at most four bytes per file byte plus 4,096. A non-recursive value's stack is bounded
   by its type and stated per value; after Open, an accessor of a recursive position steps over a
   recursive value on a fixed explicit stack of 512 levels, about 4 KB, the same for every file.
   Reason:""")
r("""- **Existing outputs are byte-identical** (D-POINTREL item 2): 0.5.3 adds files only for C `data` emits, which 0.5.2
  refused; the release's dry run expects 0 changed lines for every other emit. This holds because rulings F2-F5 put the
  shared surface (the cursor, the view's optionals and refs, source compatibility) into ADR-0030 before 0.5.2 ships; a
  change "Open for the orchestrator" item 2 would make to 0.5.2's view must likewise land in 0.5.2, or the reply names
  the moved outputs.""",
"""- **Existing outputs are byte-identical** (D-POINTREL item 2; rulings J14: every C output of 0.5.2 is frozen, not only
  `canon_c.h`): 0.5.3 adds files and declarations only to C `data` emits, which 0.5.2 refused; the release's dry run
  expects 0 changed lines for every other emit, C `baked` and `types` included. Checked against this plan: the shared
  surface (the cursor, the view's optionals, refs and define values, `canon_rec`, per-position rows, source
  compatibility; rulings F2-F5, J1, J12) is ADR-0030's and ships in 0.5.2; `canon_c.h` and its stamp do not move
  (CBR-12); the define tables, `Open`, `ScratchSize`, the snapshot, the root `Read` and the context are written into a
  `data` emit's own `.gen.h` and `.gen.c`; a `types` emit's views, which a `data` emit of another package reads (CS-16),
  are not touched; IR-CBIN's changes are findings, not outputs.""")
r("""| A context shrunk to the pointer alone (every offset re-derived from the head per call) | not measured; saves at most 32 B per value against CBR-03 | a target holding hundreds of open values |""",
"""| A context shrunk to the pointer alone (every offset re-derived from the head per call) | not measured; saves at most 32 B per value against CBR-03 | a target holding hundreds of open values |
| A smaller stack for stepping over recursive values after `Open` (CBR-07's fixed 512 levels, about 4 KB) | a scratch argument on `Read`, `ReadRec`, `ReadAt` and `Next` would change CS-22 and CS-14 in both modes (the orchestrator's ruling of 2026-12-14) | a consumer with a recursive `data` value on a target that cannot spare 4 KB of stack, or a real recursive value in Sovereign's project |""")
r("""2. **CONFORMANCE.md §9 does not exist at `17c66806`** (§0 item 5); §7.4's edit waits for it.
3. **ADR-0030's view has no define-value member** ("Open for the orchestrator" item 2).""",
"""2. **CONFORMANCE.md §9 does not exist at `17c66806`** (§0 item 5); §7.4's edit waits for it.

(The first version's gap 3, ADR-0030's view without a define-value member, is closed: CS-20 now holds `int64_t
<f>Value`.)""")
r("""## 14. The first review, applied""", """## 14. The reviews and the second alignment, applied""")
r("""  `E8004` `noEmit`: IR-CBIN, §4.10. F35 the `String` key column's guard: CBR-02 step 12.""",
"""  `E8004` `noEmit`: IR-CBIN, §4.10. F35 the `String` key column's guard: CBR-02 step 12.
- **The second alignment** (ADR-0030 after its review; rulings J1, J12-J14) and the orchestrator's rulings on the three
  points left open (2026-12-14):
  - row types per position, `pfx_<P>Row` (J12): CBR-04, §4.1, §4.3 (a `data` emit declares the root position's row and
    `Read`), §4.8 (`shop_PotionsRow`; `wrongpos.c` refused), §7.2's §8a;
  - `pfx_<P>_Read(v, pfx_<P>Row, view)`: §4.1, §4.3, §7.2;
  - recursive records (J1): `canon_rec` filled from file bytes (`p_` the record's first byte, `at_` its length) and
    `pfx_<H>_ReadRec`, §4.1, §4.3, §4.4, CBR-04's trap, §4.8, D-CBINREAD, D-CBINSURFACE; reconciled with rulings I1:
    `Open` validates over the scratch (CBR-07), and after `Open` the accessors of a recursive position step over the
    value on the fixed 512-level stack (open point 1 as ruled), stated in the header and §4.9's embedded rows, with a
    trigger in §11;
  - define values (open point 2 as ruled; CS-20's `int64_t <f>Value`): CBS-07, CBR-02, §4.3, §4.4 (`AtValue`), §5.1
    (`HeldOf` adds C), §7.1 (BINARY.md §6.3 names C), §7.2;
  - new accessors `At<Branch>`, `AtValue`, `ReadValueAt` of dependent map values, a `table` field's `Key(v, l, i)` and
    `Retired(v, l, i)`: §4.1, §4.3, §4.4, §7.2;
  - `canon_cursor` 32 B on LP64 and CS-32's two meanings of `at_` (J13): CBR-07, §4.4;
  - the include guard `CANON_C_GEN_<package path>_H`: §4.8; the pool as `unsigned char` and `canon_c_str`'s argument
    concern `baked` columns only (a `data` string is a `canon_str` built over the file's bytes, cast to `const char *`);
    kind- and branch-enum helpers and `canon_c_signal` are not used by the reader;
  - D-POINTREL over every C output of 0.5.2 (J14): §0 item 8, §8;
  - D7 stays as ruled ("Open for the orchestrator").
  - `codeTargets` is declared at `internal/edit/tables.go:63` (re-read: lines 61-65 hold the `var` block, 62
    `kindWords`, 63 `codeTargets`, 64 `dataModes`); §6 cites 63.""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
# Open section: replace from header to end
i = s.index("## Open for the orchestrator")
s = s[:i] + """## Open for the orchestrator

Every point of both versions is ruled (rulings F2-F6; the orchestrator's rulings of 2026-12-14: a fixed 512-level
stack for stepping over recursive values after `Open`, CBR-07; the view's define values filled from the emit's define
tables, CBS-07). No shape of ADR-0030 was found that `data` mode cannot fill from file bytes without allocation
(§4.3, §4.4: `canon_str`, `canon_list`, `canon_map`, `canon_rec`, `canon_cursor`, the view's members and `has_`, the
define values). One point stays open:

1. **D7: `noEntry` against `unknownValue`** (§5.1, quoting DECISIONS 688, BINARY.md §6.3 and P5's case; rulings D7,
   F6). Options: (a) state in BINARY.md §6 that a reader that checks a ref across values gives `noEntry` where `canon
   decode`, holding every table of the checked packages, gives `unknownValue` (the clause §7.1 drafts); (b) make the
   snapshot readers give `unknownValue` there (changes Go's and C++'s texts); (c) make `canon decode` give `noEntry` for
   a table of the checked package that is a value the file's package also holds. **Recommendation: (a)**, after
   BIN-HELDCHAIN (689) lands; the C reader follows C++ meanwhile.
"""
open(p, 'w').write(s)
print("ok", len(R))
