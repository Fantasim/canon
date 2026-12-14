import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
# D-CBINSURFACE define + reflow
r("""   holds its key getter's type and is resolved by the target's Find or Get; a ref into a define
   table also holds the define's value, found in the table the emit carries; a recursive record is a
   canon_rec into the file; a collection is a canon_list or canon_map into the row with a
   canon_cursor, and an element, key or value found by position costs the elements before it, a
   map's Find a scan; Read, ReadRec, ReadAt, ReadValueAt and Next step over a value of a recursive
   type on a fixed explicit stack of 512 levels. Reason: a re-scanning getter costs 136-147 ns for field 84, the last, of Item
   and 9.6-13.3 KB of code per 90-field type,""",
"""   holds its key getter's type and is resolved by the target's Find or Get; a field's own ref into a
   define table, a list field's elements and a dependent arm's also hold the define's value, found
   in the table the emit carries, and a define ref anywhere else is a key only; a recursive record is
   a canon_rec into the file; a collection is a canon_list or canon_map into the row with a
   canon_cursor, and an element, key or value found by position costs the elements before it, a
   map's Find a scan; Read, ReadRec, ReadAt, ReadValueAt and Next step over a value of a recursive
   type on a fixed explicit stack of 512 levels. Reason: a re-scanning getter costs 136-147 ns for
   field 84, the last, of Item and 9.6-13.3 KB of code per 90-field type,""")
# §8a define
r("""a ref into a `load.defines` table gives its key and `<f>Value`, found in the define table the emit carries""",
"""a ref into a `load.defines` table gives its key and, as a field's own ref, a list field's elements or a dependent arm's, `<f>Value`, found in the define table the emit carries (elsewhere it is a key only)""")
r("""and refs into a `load.defines` table through the emit's define table (`unknownValue`)""",
"""and refs into a `load.defines` table, where BINARY.md §6.3 holds it (a field's own, a list field's elements, a dependent arm's), through the emit's define table (`unknownValue`)""")
# N11
r("""(`FromWire`, C9's sorted index) on ev""", """(`FromWire`, ADR-0030 CS-09, C9's sorted index) on ev""")
# N10
r("""   into a view whose strings, recursive records and collection handles point into the bytes; a handle that is not the
   container's, or any accessor of a refused container, traps.""",
"""   into a view whose strings, recursive records and collection handles point into the bytes; a row
   handle past Len, a collection or canon_rec handle outside the container's file, and any accessor
   of a refused container trap, while a forged handle within range is undefined, as a dangling
   pointer is.""")
# N7
r("""compiles against a `data` one. A `data` emit declares the root position's row type `pfx_<V>Row` and `pfx_<V>_Read`: no
`data` accessor gives a row of a nested position (those are `baked`'s field getters and row-handle `At`, CS-23), so a
nested position's row type and `Read` are `baked`'s alone, and a nested record is read through its view (by value,
`ReadAt`, `ReadValueAt` or `ReadRec`). This writes nothing into a `baked` or `types` emit (rulings J14). It decodes""",
"""compiles against a `data` one. In `data` mode only the root position has a row type and a `Read` (`pfx_<V>Row`,
`pfx_<V>_Read`), since no `data` accessor gives a row of a nested position: nested positions' rows come from `baked`'s
field getters and row-handle `At`, which CS-23 keeps `baked`'s, and a nested record is read through its view (by value,
`ReadAt`, `ReadValueAt` or `ReadRec`). ADR-0030's CS-23 is to say the same in the same words (review N7). This writes
nothing into a `baked` or `types` emit (rulings J14). It decodes""")
# N8 strings
r("""| `String`, asset | uvarint length + UTF-8 bytes | `canon_str` into the file, no terminator (C5); `canon_str_copy` gives a C string (CS-32) |""",
"""| `String`, asset | uvarint length + UTF-8 bytes | `canon_str` into the file, no terminator (C5); `canon_str_copy` gives a C string (CS-32). A `canon_str` of length 0 has a valid, non-null `ptr` (rulings L6; CS-32: "`ptr` never NULL"): a present empty string points at the byte after its length, and an absent one (an optional's zero, `has_` clear) is `{(const char *)v->b_, 0}`, the container's first byte |""")
# N15
r("""- a collection handle whose `p_` does not lie inside the container's file (`v->b_` to the directory's last end, which
  is `n`, read from the file, so the context needs no `n`), and""",
"""- a collection handle whose `p_` does not lie inside the container's file, from `v->b_` to the file's end, which the
  context does not store but reads from the file: for a table or keyed list with `C ≥ 1` chunks (`C = ⌈R/256⌉`), the
  `end` of directory entry `C − 1` (`le32(b + dir + 8(C − 1))`); for an empty table or keyed list (`C` = 0) the file is
  the head alone, so the end is `H`; for a record value (kind 0, whose context has no `dir`), the `end` of its one
  directory entry, which starts at `pad8(26 + L)`, `L` the u16 at byte 24. In each case the end equals `n`, checked at
  `Open` (`trailing`); and""")
# N14
r("""| B2 | open + every field of every row (`walk`) |""", """| B2 | open + every field of every row (`walk`; for a value that takes a scratch, timed twice: `Open` alone, and `ScratchSize` + `Open`) |""")
r("""| B3 | open of the file in memory + one row |""", """| B3 | open of the file in memory + one row (timed twice for a value that takes a scratch, as B2) |""")
# N13
r("""| FUZZ-C-READER | `internal/gen/c` (test files; queue after GEN-C-BINDRIVE); grant: the `Makefile`'s `fuzz-c-reader` and `fuzz-binary` lines | sonnet, opus review | GEN-C-BINDRIVE (W6) |""",
"""| FUZZ-C-READER | `internal/gen/c` (test files; queue after GEN-C-BINDRIVE); grant: the `Makefile`'s `fuzz-c-reader` and `fuzz-binary` lines | sonnet, opus review | GEN-C-BINDRIVE, BINDIFF-C (W7) |""")
r("""| W6 | FUZZ-C-READER, BINDIFF-C, GOLDEN-CBINVERDICT, PROGEN-CBIN, BENCH-CBIN, BENCH-CMEM-DATA |
| W7 | EX-CBIN |""",
"""| W6 | BINDIFF-C, GOLDEN-CBINVERDICT, PROGEN-CBIN, BENCH-CBIN, BENCH-CMEM-DATA |
| W7 | EX-CBIN, FUZZ-C-READER (its corpus replays through BINDIFF-C's five-way runner) |""")
r("""  CLEANUP-053 (S). FUZZ-C-READER, BINDIFF-C, the bench units and PROGEN-CBIN run beside it in W6.""",
"""  CLEANUP-053 (S). BINDIFF-C, the bench units and PROGEN-CBIN run beside it in W6, FUZZ-C-READER in W7 after
  BINDIFF-C (review N13).""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
