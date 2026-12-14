import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""  acceptance package at `-O2` and `-Os` on every reference toolchain row (gcc and clang on x86-64; clang thumbv7em,
  armv7m, riscv32, i386 and powerpc freestanding): no undefined symbol outside the documented set, which is empty on
  those rows. The spec text""",
"""  acceptance package at `-O2` and `-Os` on every reference toolchain row (gcc and clang on x86-64; clang thumbv7em,
  armv7m, riscv32, i386 and powerpc freestanding): the undefined symbols are exactly `abort` on a hosted row, where
  `CANON_C_TRAP()` is `abort()` (ADR-0030 CS-34), and none on a freestanding row, where it is `__builtin_trap()`
  (rulings L3; §4.8 shows both). The spec text""")
r("""**Stack on small targets (the embedded rows).** `Open` of a value that is not recursive uses its type's measured figure
(CBR-07; P5's `Item`: 2.4 KB at gcc `-O2` before the two reductions, below 1 KB the target). An accessor of a recursive
position (CBR-07: `Read`, `ReadRec`, `ReadAt` or `Next` over a recursive collection, and `ScratchSize`) adds a fixed
explicit stack of 512 levels, about 4,096 B, the same for every file; no other accessor carries it, and a value with no
recursive type never pays it.""",
"""**Stack on small targets (the embedded rows).** `Open` of a value that is not recursive uses its type's measured figure
(CBR-07; P5's `Item`: 2.4 KB at gcc `-O2` before the two reductions, below 1 KB the target). Every accessor that steps
over or measures a value of a recursive type (CBR-07: `Read`, `ReadRec`, `ReadAt`, `ReadValueAt`, `Next`,
`ScratchSize`) adds a fixed explicit stack of 512 levels of `Lv` bytes, about 4,096 B, the same for every file; no
other accessor carries it, and a value with no recursive type never pays it.""")
r("""after `Open`, an accessor of a recursive position (and `ScratchSize`) steps over a recursive value on a fixed explicit stack of 512 levels, about 4,096 bytes, the same for every file, stated beside it in the header.""",
"""after `Open`, every accessor that steps over or measures a value of a recursive type (`Read`, `ReadRec`, `ReadAt`, `ReadValueAt`, `Next`, `ScratchSize`) does so on a fixed explicit stack of 512 levels of `Lv` bytes (about 4,096 bytes), the same for every file, stated beside it in the header; a recursive type is ADR-0030 CL-02's (every type on a cycle of the type graph, through any weak link), and every field on such a cycle is a `canon_rec` in the view.""")
r("""a recursive type's levels, and an enum key set of more than 512 members, live in the scratch, never on the stack""",
"""a recursive type's levels live in the scratch, never on the stack""")
r("""CBR-08** Repeated `String`, integer and literal-union keys are found by heapsorting key positions in the scratch, ties by position, enum and `Bool` keys with a bitset;""",
"""CBR-08** Repeated `String`, integer and literal-union keys, and enum keys of a type of more than 512 members, are found by heapsorting key positions in the scratch, ties by position, other enum and `Bool` keys with a bitset on the stack; the scratch never needs more than `4 × len + 512 × Lv` bytes;""")
r("""   ties by position; a recursive type is validated over an explicit stack in that scratch, never by
   recursion; an enum key set of more than 512 members takes its bitset there; smaller enum and Bool
   key sets use a bitset on the stack. The scratch is judged where its need is known, the need
   counting the enclosing uses still open, so a value needs its peak; too small, it is E8154
   scratch, API misuse. ScratchSize gives the peak by a pass in Open's order without repeat
   detection, at most four bytes per file byte plus 4,096. A non-recursive value's stack is bounded
   by its type and stated per value; after Open, an accessor of a recursive position steps over a
   recursive value on a fixed explicit stack of 512 levels, about 4 KB, the same for every file.""",
"""   ties by position, enum keys of a type of more than 512 members included; a recursive type is
   validated over an explicit stack in that scratch, never by recursion; enum and Bool key sets of
   at most 512 members use a bitset on the stack. The scratch is judged where its need is known, the
   need counting the enclosing uses still open, so a value needs its peak; too small, it is E8154
   scratch, API misuse. ScratchSize gives the peak by a pass in Open's order without repeat
   detection, at most 4 bytes per file byte plus 512 levels of the measured level size. A
   non-recursive value's stack is bounded by its type and stated per value; after Open, Read,
   ReadRec, ReadAt, ReadValueAt, Next and ScratchSize step over a recursive value on a fixed
   explicit stack of 512 levels, about 4 KB, the same for every file.""")
r("""   map's Find a scan; an accessor of a recursive position steps over a recursive value on a fixed
   explicit stack of 512 levels.""",
"""   map's Find a scan; Read, ReadRec, ReadAt, ReadValueAt and Next step over a value of a recursive
   type on a fixed explicit stack of 512 levels.""")
r("""`TestCBinSymbols` (CBR-13: `nm -u` of the runtime object at `-O2` and `-Os` on every reference row is empty)""",
"""`TestCBinSymbols` (CBR-13: `nm -u` of the runtime object at `-O2` and `-Os` on every reference row lists `abort` alone on a hosted row and nothing on a freestanding one)""")
r("""and leave no undefined symbol on the reference toolchains. A compiler""",
"""and leave no undefined symbol on the reference toolchains but `abort` in a hosted build (`CANON_C_TRAP()`, ADR-0030 CS-34). A compiler""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
