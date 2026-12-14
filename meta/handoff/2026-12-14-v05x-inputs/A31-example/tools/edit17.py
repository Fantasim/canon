import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
# S1/S2 stamp rule
i = s.index("- **A `data` emit's stamp** (ADR-0030 CS-04 and ruling M2 applied to `data`).")
j = s.index("- Rejected: P3 R7's `const pfx_<V> *pfx_<V>_Open(bytes, len, arena, cap, err)`")
s = s[:i] + """- **A `data` emit's stamp** (ADR-0030 CS-04 and rulings M2, P1-P3 applied to `data`). A `data` emit has no baked
  layout, but its header and its `.gen.c` must agree: `Read` writes the view structs the header declares, and the
  context's members are the header's. The `$schema` check at `Open` guards the file against the compiled reader, not the
  header against the object. The usual use of `data` mode is to open once and hand `const pfx_<V> *` to other units, or
  from a library to a program, so a stale unit must fail to link whatever it calls, not only `Open` (review S1). So:
  1. **Every out-of-line `data` accessor is stamped** (rulings P3): `Open`, `ScratchSize`, `Read`, `ReadRec`, `ReadAt`,
     `ReadValueAt`, `Begin`, `Next`, `At`, `At<Branch>`, `AtValue`, `KeyAt`, `ValueAt` and `Find` of a collection,
     `Find`, `Get`, `GetId`, `FindBy<F>`, `Key`, `Retired`, `<Fn>Cell`, and the snapshot's `Open`, `ScratchSize` and
     value getters, are each defined in `.gen.c` under a stamped name `pfx_d_<S>_<Word>_L<h>` and declared in the header
     with a `static inline` wrapper of the public name that calls it, as ADR-0030 CS-04 rule 3 does for type helpers.
     Only the container's `Len` and `At(v, i)`, which read the context alone, stay plain `static inline` functions with
     no symbol. **No run-time cost**: the wrapper is inlined at every call, so the call is the same direct call to a
     differently named function, which only the linker sees; nothing is added to the call or to the object but the
     longer name.
  2. **What `<h>` hashes** (rulings P2): the first 16 hex digits of the SHA-256 of the value's block of the header
     (context, row types, wrappers and prototypes; comments removed, stamps written as sixteen `0`, as CS-04 computes
     it), together with the type blocks of every type its accessors name or fill, its own package's and other packages'
     alike, in package-path order, then declaration order (ADR-0030 CS-04 rule 2): every enum, id, kind and branch type
     and every record and variant whose view `Read`, `ReadRec`, `ReadAt` or `ReadValueAt` fills. One `<h>` per value
     stamps all of its accessors. The snapshot's stamp hashes the blocks of every `@reload` value of the package, in
     declaration order, with the type blocks they name, in the same order.
  3. **Foreign types** (rulings P2, P3; ADR-0030 CS-04 rule 4). `pfx_<V>_Open`'s wrapper, and the snapshot `Open`'s,
     read each foreign type's stamp object once before calling the stamped function, `(void)*(const volatile unsigned
     char *)&p_d_<E>_L<h>;`, one read per enum, id, kind, branch or view type of another package that the value names,
     in package-path then declaration order; the header redeclares each object as its owner declares it. So when P's enum
     is reordered or P's view changes and P is rebuilt, a Q whose header and object are both stale (so consistent with
     each other) still fails to link against P's new object. ADR-0030 gives every public record and variant, as every
     enum, id, kind and branch type, a type block and a stamp object unconditionally (rulings P1), so the object a Q
     `data` emit reads always exists in P's output.
  4. **Proof and limit.** `TestCBinStaleHeader` (GEN-C-BINREAD) proves each case with CS-04's method. The one limit
     left: a view struct filled in one unit, compiled against the current header, and handed to another unit compiled
     against a stale one, which reads its members directly, references no symbol and is not caught, as a Canon `const`
     macro compiled into a stale unit is not (ADR-0030 K5's exception). The guide says to rebuild every unit that
     includes a regenerated header.

  This text names only public names (`pfx_E_ToPosition`, `pfx_E_Member`, `pfx_<Rec>Id_ToWire`, `FromWire`, `FromCode`),
  never a helper's stamped `pfx_d_<E>_<Fn>_L<h>` symbol. Rule 3 does not rely on them: `Member` and `ToPosition` are not
  stamped helpers in ADR-0030 (rule 3 stamps `ToName`, `ToWire`, `FromWire`, `IsRetired`, `FromCode`), and an enum
  without `@codes` maps by a cast, so the foreign type's stamp object is read explicitly. §4.8's example proves the link
  mechanism with stamps written by hand.
""" + s[j:]
# TestCBinStaleHeader
r("""`TestCBinStaleHeader` (a consumer compiled against the old `data` header, after a view member is added and after an enum member is reordered, fails to link at `pfx_<V>_Open`'s stamped symbol, CS-04's method)""",
"""`TestCBinStaleHeader` (CBR-01's stamp, CS-04's method: a consumer compiled against the old `data` header fails to link after a view member is added and after an enum member is reordered; a second unit that is handed a container and only calls `Read` fails to link on its stale header too; across packages, with Q's `data` header and object both stale, P rebuilt with an enum member reordered, and P rebuilt with a member added to a view Q's `Read` fills, each fails to link at the foreign stamp object `Open`'s wrapper reads)""")
# S4
r("""not the root has no `data` form, since `data` mode has no segment rows. ADR-0030's CS-23 is to say the same in the same words (review N7). This writes""",
"""not the root has no `data` form, since `data` mode has no segment rows. ADR-0030's CS-23 says the same: "the root
position's `Read` (a `data` emit declares no nested position's `Read`, nested rows having no handle there)". This writes""")
# P4
r("""`abort` and `__stack_chk_fail` under gcc's defaults, `abort` alone with `-fno-stack-protector`. The reference rows'
  flags are: hosted `-std=c99 -O2` and `-Os` with `-fno-stack-protector`; freestanding `-ffreestanding -nostdlibinc
  -fno-stack-protector`, and `-fno-pic` for i386 and powerpc. The freestanding i386 and powerpc rows build with `-fno-pic` (a freestanding program has""",
"""`abort` and `__stack_chk_fail` under gcc's defaults, `abort` alone with `-fno-stack-protector`. The reference rows'
  flags, one list in both ADRs (rulings P4): hosted, `-std=c99 -O2` and `-Os` with `-fno-stack-protector`; freestanding
  with gcc, `-std=c99 -ffreestanding -fno-stack-protector`; freestanding with clang, the same plus `-nostdlibinc`;
  `-fno-pic` on i386 and powerpc. (Naming `-nostdlibinc` alone would make the freestanding rows clang-only, against the
  GCC floor both ADRs promise.) The freestanding i386 and powerpc rows build with `-fno-pic` (a freestanding program has""")
# S3 §8
r("""  `data` emit's own `.gen.h` and `.gen.c`; a `types` emit's views, which a `data` emit of another package reads (CS-16),
  are not touched; IR-CBIN's changes are findings, not outputs.""",
"""  `data` emit's own `.gen.h` and `.gen.c`; a `types` emit's views, which a `data` emit of another package reads (CS-16),
  are not touched; IR-CBIN's changes are findings, not outputs. A 0.5.3 `data` consumer never needs a stamp object
  0.5.2's output lacks: ADR-0030 gives every public record and variant, and every enum, id, kind and branch type, a type
  block and a stamp object unconditionally, whatever its importers (rulings P1; review S3), so CBR-01's foreign reads
  find their objects in an unchanged 0.5.2 output.""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
