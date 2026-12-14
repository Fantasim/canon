import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""  keys: one pointer and seven offsets, CBR-03); `shop_Potions_Open`, `_Len`, `_At`, `_Find`, `_Key`, `_Retired`,
  `_FindByCode`, `_Read(v, shop_PotionsRow, …)`, `_ReadRec(v, canon_rec, …)` (`Potions` is `Potion`'s home position,
  CL-02), and at the position `Potions_Tags` `_Len`, `_At` (returning a `canon_str`), `_Begin` and `_Next` over a
  `canon_cursor`, each taking `const shop_Potions *` first;""",
"""  keys: one pointer and seven offsets, CBR-03); `shop_Potions_Open`, `_Len`, `_At`, `_Find`, `_Key`, `_Retired`,
  `_Read(v, shop_PotionsRow, …)`, `_ReadRec(v, canon_rec, …)` (`Potions` is `Potion`'s home position, CL-02), and at the
  position `Potions_Tags` `_Len`, `_At` (returning a `canon_str`), `_Begin` and `_Next` over a `canon_cursor`, each
  taking `const shop_Potions *` first (no `FindBy<F>`: `Potion` has no `@stable` field); and a second value of the same
  record type, `elixirs`, with its own container `shop_Elixirs`, row type `shop_ElixirsRow`, `_At` and `_Read`;""")
r("""- `canon_c.h`: a stub of 0.5.2's runtime header with CS-32's types (`canon_str {ptr; size_t len}`, `canon_list`,
  `canon_map`, `canon_rec`, `canon_cursor`) and `CANON_C_TRAP()`;""",
"""- `canon_c.h`: a stub of 0.5.2's runtime header with CS-32's types (`canon_str {ptr; size_t len}`, `canon_list`,
  `canon_map`, `canon_rec`, `canon_cursor`) and `CANON_C_TRAP()` as ADR-0030 CS-34 defines it (`abort()` when
  `__STDC_HOSTED__`, `__builtin_trap()` freestanding under GCC or Clang, else `#error`);""")
r("""- `stub.c`: a stub standing in for `shop.gen.c` and `canon_c_bin.c` (syntax and linkage only; `Open` refuses with
  `notData` and leaves the empty container; the accessors trap as CBR-04 says);""",
"""- `stub.c`: a stub standing in for `shop.gen.c` and `canon_c_bin.c` (syntax and linkage only; `Open` refuses with
  `notData` and leaves the empty container, written member by member; the accessors trap as CBR-04 says);""")
r("""context shapes on both; `wrongpos.c` passes a row of another position to `shop_Potions_Read` and must not compile;""",
"""context shapes on both; `wrongpos.c` passes a row of `elixirs`' root position to `shop_Potions_Read`, two real
  positions, and must not compile;""")
r("""-Werror -pedantic` compiles `stub.c` and `sz.c` (the ILP32 sizes hold); gcc refuses `wrongpos.c` (a row of another
position is an incompatible type, CS-06); `nm -u` of `stub.o` at gcc `-O2` and `-Os` is empty (CBR-13's check, on a
stub).""",
"""-Werror -pedantic` compiles `stub.c` and `sz.c` (the ILP32 sizes hold); gcc and clang refuse `wrongpos.c` ("incompatible
type for argument 2 of `shop_Potions_Read`", CS-06). `nm -u` of `stub.o` (CBR-13's check, on a stub), at `-O2` and
`-Os`: hosted gcc and clang on x86-64, `abort` alone; freestanding clang for thumbv7em, armv7m and riscv32, and for
i386 and powerpc with `-fno-pic`, nothing. Two findings of that check: an earlier stub that copied a static empty
container with one struct assignment left `__aeabi_memclr4` undefined on thumbv7em at `-Os` (ARM's EABI form of
`memset`), which writing the members one by one removed; and i386 built position-independent leaves
`_GLOBAL_OFFSET_TABLE_` undefined, a symbol the linker supplies, so CBR-13's i386 and powerpc rows build `-fno-pic`.""")
r("""  `CANON_C_TRAP()` is `abort()` (ADR-0030 CS-34), and none on a freestanding row, where it is `__builtin_trap()`
  (rulings L3; §4.8 shows both). The spec text""",
"""  `CANON_C_TRAP()` is `abort()` (ADR-0030 CS-34), and none on a freestanding row, where it is `__builtin_trap()`
  (rulings L3; §4.8 shows both). The freestanding i386 and powerpc rows build with `-fno-pic` (a freestanding program has
  no dynamic loader; position-independent i386 code leaves the linker-defined `_GLOBAL_OFFSET_TABLE_` undefined, §4.8).
  On ARM EABI the compiler's implicit calls are `__aeabi_memcpy*`, `__aeabi_memclr*`, `__aeabi_memset*` and
  `__aeabi_memmove*` rather than the four names (§4.8 met `__aeabi_memclr4` from one struct assignment at `-Os`), so the
  check names no function, it requires the set to be empty. The spec text""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
