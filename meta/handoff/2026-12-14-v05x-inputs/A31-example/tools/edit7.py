import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
# N3 bug bar
r("""  symbols (`malloc`, `calloc`, `realloc`, `free`, `aligned_alloc`), or any undefined symbol outside CBR-13's set; a read""",
"""  symbols (`malloc`, `calloc`, `realloc`, `free`, `aligned_alloc`), or any undefined symbol outside CBR-13's set
  (`abort` alone on a hosted row, none on a freestanding one, rulings L3); a read""")
# N1 + N11 CBR-02 ref bullet
r("""   - a ref: a coded ref as above; then a ref into the file's own key column names a key there, else `noEntry` (looked
     up by binary search over the head's order, CBR-15's search, no memory); a ref into a table whose closed id the
     emit holds (another package's table whose C emit is `baked`, CODEGEN §5.8) names one of its keys, else
     `unknownValue` (through that id's `FromWire`, ADR-0030 CS-08 and C9's sorted index); a ref into a `load.defines`
     table names a define of the emit's define table (CODEGEN §5.8's sorted `(name, value)` table, which a C `data`
     emit carries), else `unknownValue` (ADR-0030 CS-20 gives the view the define's value, CBS-07); any other ref is a
     key and is not looked up;""",
"""   - a ref, looked up exactly where `binwire` looks it up (`internal/binwire/decode_ref.go:13-31`, `:56-62`,
     `:109-112`, `:168-174`; BINARY.md §6.3), and nowhere else (rulings L1):
     - a coded ref as above, wherever it stands;
     - a ref into the file's own key column (`binwire`'s `selfRef`: a keyed list or table whose ref names this value of
       this package) names a key there, else `noEntry`, wherever it stands (looked up by binary search over the head's
       order, CBR-15's search, no memory);
     - a ref into a table whose closed id the emit holds (another package's table whose C emit is `baked`, CODEGEN
       §5.8) names one of its keys, else `unknownValue` (through that id's `FromWire`, ADR-0030 CS-09, and C9's sorted
       index), wherever it stands, a map key or value and a second list level included (CODEGEN §5.8: "its key is
       therefore parsed wherever it is held");
     - a ref into a `load.defines` table names a define of the emit's define table (CODEGEN §5.8's sorted `(name,
       value)` table, which a C `data` emit carries), else `unknownValue`, **only** where BINARY.md §6.3 holds the table:
       "a field's own, a list field's elements, a dependent arm's" (`binwire`'s `atDefine`, `decode_ref.go:168-174`,
       and `heldKeys`, `:58`). A define ref inside a map, a nested list, a literal union, a stored result or a lookup
       cell is a key only, and an unknown key there is accepted, as `binwire` accepts it;
     - a ref through a `let` path (`ref v.f.g`) is a key only and is never looked up (`decode_ref.go:58`, `len(r.Path)
       > 0`; CODEGEN §5.8);
     - across a snapshot's values, `noEntry` where Go's and C++'s snapshot readers check it (CBR-14, 688);
     - any other ref is a key and is not looked up;""")
# N4 CBR-07 recursive type definition and accessor list; N5 enum
r("""- **A recursive type** (a record reaching itself through a list, a map or a variant case) is validated iteratively,
  never by recursion: its levels live on an explicit stack held in the caller's scratch (CBR-08), about 8 bytes per
  level in the design (the remaining count and the resume state; GEN-C-BINCOLL measures it), so `Open`'s C stack stays
  the type's static figure whatever the file nests.""",
"""- **A recursive type** is ADR-0030 CL-02's, as rulings K1 and K3 extend it: every type that reaches itself, records,
  variants and their cases included, through any weak link C++ `baked` accepts (a list, a map, a dependent map, a keyed
  list, a `table` field, an optional); the cut is a rule of the type, so every field on a cycle of the type graph is a
  `canon_rec` member of the view in every value (CS-17, CS-20; ADR-0030 is being revised for K1-K3 and this text cites
  its rule by name). It is validated iteratively, never by recursion: its levels live on an explicit stack held in the
  caller's scratch (CBR-08), each level `Lv` bytes (the remaining count and the resume state: about 8 B in the design;
  GEN-C-BINCOLL measures `Lv` and writes it into the generated header and §8a's figure), so `Open`'s C stack stays the
  type's static figure whatever the file nests.""")
r("""- **After `Open`, and in `ScratchSize`** (the orchestrator's ruling of 2026-12-14; ADR-0030 CS-14 notes it). An
  accessor of a **recursive position** (one whose read must step over a value of a recursive type: `ScratchSize`, the
  `Read` or `ReadRec` of a position whose row holds such a value before later fields, and `ReadAt` and `Next` over a
  collection of such values) walks it on a fixed explicit stack of 512 levels in its own frame: about 4,096 B of C
  stack at 8 B a level, the same for every file,""",
"""- **After `Open`, and in `ScratchSize`** (the orchestrator's ruling of 2026-12-14; rulings L4; ADR-0030 CS-14 notes
  it). Every accessor that steps over, or measures, a value of a recursive type carries a fixed explicit stack of 512
  levels in its own frame: `Read`, `ReadRec`, `ReadAt`, `ReadValueAt`, `Next` and `ScratchSize`, at every position
  whose row or element holds such a value. `Read` steps over a recursive field even when it is the row's last, since it
  must learn the field's length for `canon_rec.at_`. The array is 512 × `Lv` bytes (about 4,096 B at 8 B a level), the
  same for every file,""")
r("""- **Enum- and `Bool`-keyed collections** find repeats with a bitset of ⌈members/8⌉ bytes; up to 64 bytes (512
  members) it is a fixed array in the validator's frame, which `-fstack-usage` counts; above 64 bytes it is taken from
  the scratch.""",
"""- **Enum- and `Bool`-keyed collections** of at most 512 members find repeats with a bitset of ⌈members/8⌉ bytes (at
  most 64 B), a fixed array in the validator's frame, which `-fstack-usage` counts. An enum key set of more than 512
  members detects repeats as integer keys do, 4 bytes per key in the scratch (rulings L5), so no term of the scratch
  depends on the enum's size rather than on the file.""")
r("""- **A recursive type's levels** (CBR-07).
- **An enum or `Bool` key set over 512 members** (CBR-07).""",
"""- **Enum keys of a type with more than 512 members**, as integer keys (CBR-07, rulings L5).
- **A recursive type's levels**, `Lv` bytes each (CBR-07).""")
r("""  record. `*need` is a multiple of 4 and never more than 4 bytes per file byte plus 4,096 bytes (a key takes at least
  one byte of its row; the recursion stack is at most 512 levels), the C form of D-BINRESOURCE's `n × S`.""",
"""  record. `*need` is a multiple of 4 and never more than `4 × len + 512 × Lv` bytes: a key takes at least one byte of
  its row, so the keys open at once take at most 4 bytes per byte of the file, and the recursion stack holds at most
  512 levels of `Lv` bytes (BINARY.md §7), the C form of D-BINRESOURCE's `n × S`; with the design's 8 B a level the
  second term is 4,096 B. No term is paid for by anything but the file (rulings L5).""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
