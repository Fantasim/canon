import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b):
    R.append((a, b))

r("""`canon_c.h` with `canon_str`, `canon_list`, `canon_map` and
`canon_cursor` (CS-32), the container and the row handle (CS-04, CS-06),""",
"""`canon_c.h` with `canon_str`, `canon_list`, `canon_map`, `canon_rec`
and `canon_cursor` (CS-32), the container and the row handles per position (CS-04, CS-06), recursive records (CL-02,
CS-17),""")
r("""`pfx_<V>_Read` decodes that row's checked bytes""", """`pfx_<V>_Read` decodes that row's checked bytes""")
r("""example. A first review (spec-reviewer, opus) failed the text with 1 CRITICAL, 10 MAJOR and 24 MINOR findings; this
version applies them and the orchestrator's rulings on them (§14 lists each).""",
"""example. A first review (spec-reviewer, opus) failed the text with 1 CRITICAL, 10 MAJOR and 24 MINOR findings; this
version applies them and the orchestrator's rulings on them (rulings I1-I5), and follows ADR-0030 as revised after its
own review (rulings J1, J12-J14); §14 lists each.""")
r("""numbered by its S1 (rulings A2). The open points of the first version are ruled (F2-F6); "Open for the orchestrator" at
the end lists what stays open: D7, and two points this version found.""",
"""numbered by its S1 (rulings A2). Every open point is ruled (F2-F6, and the orchestrator's rulings of 2026-12-14 on
stepping over recursive collections and on define values); "Open for the orchestrator" at the end keeps D7 alone.""")
r("""   bytes stops GEN-C-BINREAD and goes to the orchestrator, as "Open for the orchestrator" item 2 does now.""",
"""   bytes stops GEN-C-BINREAD and goes to the orchestrator. D-POINTREL (rulings J14) freezes every C output of 0.5.2,
   not only `canon_c.h`: nothing in this plan writes into a `baked` or `types` emit (§8).""")
# held set / defines in CBR-02
r("""`unknownValue` (through that id's `FromWire`, ADR-0030 CS-08 and C9's sorted index); a ref into a `load.defines`
     table follows ADR-0030 (rulings F6; "Open for the orchestrator" item 2); any other ref is a key and is not looked
     up;""",
"""`unknownValue` (through that id's `FromWire`, ADR-0030 CS-08 and C9's sorted index); a ref into a `load.defines`
     table names a define of the emit's define table (CODEGEN §5.8's sorted `(name, value)` table, which a C `data`
     emit carries), else `unknownValue` (ADR-0030 CS-20 gives the view the define's value, CBS-07); any other ref is a
     key and is not looked up;""")
# CBR-07 recursive bullet
r("""  the level is entered; level 513 is still `depth` (BINARY.md §7), checked first. Stepping over a recursive collection
  outside `Open` (in `ScratchSize`, `Read`, `ReadAt` and `Next`) is "Open for the orchestrator" item 1.""",
"""  the level is entered; level 513 is still `depth` (BINARY.md §7), checked first.
- **After `Open`, and in `ScratchSize`** (the orchestrator's ruling of 2026-12-14; ADR-0030 CS-14 notes it). An
  accessor of a **recursive position** (one whose read must step over a value of a recursive type: `ScratchSize`, the
  `Read` or `ReadRec` of a position whose row holds such a value before later fields, and `ReadAt` and `Next` over a
  collection of such values) walks it on a fixed explicit stack of 512 levels in its own frame: about 4,096 B of C
  stack at 8 B a level, the same for every file, since BINARY.md §7 caps the nesting at 512 and `Open` (or, in
  `ScratchSize`, its own pass) has refused anything deeper. No signature changes, no scratch is taken, and no other
  accessor carries the array. The figure is stated in the generated header beside each such accessor and in the guide's
  embedded rows (§4.9); its trigger to revisit is §11's.""")
r("""- `Read` uses 8 B plus the caller's view for a non-recursive type (P5 §4.2); cursors (`canon_cursor`) and handles
  (`canon_list`, `canon_map`) are caller structs of 32 B and 16 B on LP64.""",
"""- `Read` uses 8 B plus the caller's view at a position that is not recursive (P5 §4.2); cursors (`canon_cursor`) and
  handles (`canon_list`, `canon_map`, `canon_rec`) are caller structs of 32 B and 16 B on LP64 (20 B and 12 or 8 B on
  ILP32; CS-32, rulings J13).""")
# CBR-04 traps row handle
r("""- a row handle whose index is not below `Len` in any accessor that takes one (`Read`, `Key`, `Retired`, `GetId`), and
  `At(v, i)` with `i ≥ Len`;""",
"""- a row handle whose index is not below `Len` in any accessor that takes one (`Read`, `Key`, `Retired`, `GetId`), and
  `At(v, i)` with `i ≥ Len` (a handle of another position does not compile: row types are per position, CS-06, J12);
- a `canon_rec` whose `p_`, or `p_ + at_`, lies outside the container's file (`ReadRec`, CS-17);""")
# 4.1 row handle text
r("""context `Open` filled. Every accessor takes the container first, then a row handle (`pfx_<T>Row`, one per record type,
declared by the type's owner in every mode, CS-06).""",
"""context `Open` filled. Every accessor takes the container first, then a row handle of its position (`pfx_<P>Row`, one
type per position, declared in the value's block: a handle of another position does not compile, CS-06, rulings J12).""")
r("""| `pfx_<V>_At(v, i)` → `pfx_<T>Row` | `{i}`, traps past `Len` | the same | O(1) |""",
"""| `pfx_<V>_At(v, i)` → `pfx_<V>Row` | `{i}`, traps past `Len` | the same | O(1) |""")
r("""| `pfx_<P>_Read(v, row, &view)` | from the columns (P2: 106 ns for 95 fields) | decodes the row (D2) | 24-27 ns for 90 fields; linear in the row's bytes |""",
"""| `pfx_<P>_Read(v, pfx_<P>Row, &view)` | every position a `baked` accessor reaches (CS-22) | the root position `V`, the only one a `data` accessor gives a row of (CBS-02) | 24-27 ns for 90 fields; linear in the row's bytes |
| `pfx_<H>_ReadRec(v, canon_rec, &view)` | the home row in `at_` | the record's bytes at `p_` (CBS-05) | linear in the record's bytes; a recursive position (CBR-07) |""")
r("""| `pfx_<P>_<F>_At(v, l, i)` (scalar element; `[T?]`: `bool` + out) | O(1) | O(1) for `[Bool]`, a `[T?]`'s presence, `Float`, `Float32` and a bits list's mask; else O(i) (rulings F2) | not measured |""",
"""| `pfx_<P>_<F>_At(v, l, i)` (scalar element; `[T?]`: `bool` + out); `At<Branch>`, `AtValue` | O(1) | O(1) for `[Bool]`, a `[T?]`'s presence, `Float`, `Float32` and a bits list's mask; else O(i) (rulings F2); `AtValue` adds a define-table search | not measured |""")
r("""| map `KeyAt`, `ValueAt`, `ReadValueAt` | O(1) | O(i) | not measured |""",
"""| map `KeyAt`, `ValueAt`, `ReadValueAt` (record and dependent-map values); a `table` field's `Key(v, l, i)`, `Retired(v, l, i)` | O(1) | O(i); `Retired` O(1) | not measured |""")
# 4.3 Read signature
r("""`void pfx_<P>_Read(v, pfx_<T>Row row, pfx_<T>View *out)` (CS-22) fills the caller's view of record type `T`, the same
`pfx_<T>View` 0.5.2 declares (CS-20: "declared by its owner in every mode"), so code written against a `baked` view
compiles against a `data` one.""",
"""`void pfx_<P>_Read(v, pfx_<P>Row row, pfx_<T>View *out)` (CS-22) fills the caller's view of record type `T`, the same
`pfx_<T>View` 0.5.2 declares (CS-20: "declared by its owner in every mode"), so code written against a `baked` view
compiles against a `data` one. A `data` emit declares the root position's row type `pfx_<V>Row` and `pfx_<V>_Read`: no
`data` accessor gives a row of a nested position (those are `baked`'s field getters and row-handle `At`, CS-23), so a
nested position's row type and `Read` are `baked`'s alone, and a nested record is read through its view (by value,
`ReadAt`, `ReadValueAt` or `ReadRec`). This writes nothing into a `baked` or `types` emit (rulings J14).""")
open(p, 'w').write(s) if False else None
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
