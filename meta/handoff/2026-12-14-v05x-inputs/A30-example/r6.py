def edit(p,pairs):
    s=open(p).read()
    for a,b in pairs:
        assert a in s,(p,a[:90]); s=s.replace(a,b)
    open(p,'w').write(s)
edit('part3.md',[
("""  1. every enum, id, kind and branch type, and every record or variant whose view another package's accessors fill, has
     a **type block** in its owner's header; its stamp is the hash of that block (member names, order, values, codes,
     retired flags, counts; a view's members and their order), computed as a value block's is; the block declares a
     **type stamp object** `pfx_d_<E>_L<h>` (`extern const unsigned char`, one byte, defined in the owner's `.gen.c`);""",
"""  1. every enum, id, kind and branch type, and every public record and variant (every view), has a **type block** in
     its owner's header, **unconditionally**, whether or not any package uses it, as make hooks are written "for each
     public record, variant case and dependent-type branch of its package, used or not" (CODEGEN §5.14, DECISIONS 323);
     its stamp is the hash of that block (member names, order, values, codes, retired flags, counts; for a view, its
     members, their C types and their order), computed as a value block's is; the block declares a **type stamp
     object** `pfx_d_<E>_L<h>` (`extern const unsigned char`, one byte of `.rodata`, defined in the owner's `.gen.c`).
     **An owner's C output never depends on the packages that import it**: its header and `.gen.c` are a function of its
     own package, its imports and its emit's options. Cost: one byte per type in the data object; each object is its own
     section under `-fdata-sections`, so `--gc-sections` drops every one no program reads: in §4.9's example the 19
     type stamp objects of `shop` are dropped from every program linked with `-Wl,--gc-sections` (none reads them; only
     another package's accessors do), and the two of `zoo` that `shop` reads are kept (`gc.log`); without
     `--gc-sections` all are kept (`shop.gen.c`'s `.rodata` 605 B against 573 B before them, alignment included);""",),
("""  4. **across packages** (O1): when a value block of package Q names a type of another package P, Q's `q_Get<V>()` reads
     that type's stamp object once before returning the container, `(void)*(const volatile unsigned char
     *)&p_d_<E>_L<h>;` (the volatile read cannot be elided, so the reference survives every optimisation level), one
     read per such type in rule 2's order; Q's value block redeclares the object (`extern const unsigned char
     p_d_<E>_L<h>;`, identical to the owner's declaration, valid C), so a stale Q header always compiles and fails at
     link. Every consumer of Q's value calls `q_Get<V>()`, so every consumer pulls P's type stamp in; an inline accessor
     that only casts (a getter returning `p_<E>`) references nothing more, being reachable only through that `v`. A lookup
     of Q naming P's type performs the same read. Cost: one byte load per foreign type per `Get<V>()` call (not
     measured).""",
"""  4. **across packages** (O1, S2): **every accessor of Q that returns or reads a type of another package P references
     that type's stamp object** with one read, `(void)*(const volatile unsigned char *)&p_d_<E>_L<h>;` (the volatile
     read cannot be elided, so the reference survives every optimisation level), one read per such type in rule 2's
     order, in the header (the header is what can be stale): `q_Get<V>()` does it before returning the container, for
     every type the value's block names; an accessor without a container does it in its own body when inline (a lookup,
     CS-25) and in its header wrapper when defined in `.gen.c` (a precomputed result, CS-24; a list or map constant's
     `Len`, `At`, `KeyAt`, `ValueAt`, `Find`, CS-08), the wrapper calling the `.gen.c` function under its stamped name
     `q_d_<Fn>_L<h>`. Q's header redeclares each such object (`extern const unsigned char p_d_<E>_L<h>;`, identical to
     the owner's declaration, valid C), so a stale Q header always compiles and fails at link. An inline accessor that
     takes the container and only casts (a getter returning `p_<E>`) references nothing more, being reachable only
     through `v`. Cost: one byte load per foreign type per call of such an accessor (not measured); in a `-fPIC`
     consumer the read also costs a GOT entry, as `pfx_Get<V>`'s address of its own stamp object already does."""),
("""`o1.sh` rebuilds `zoo` with its `MonsterId` entries reordered while `shop`'s header and object stay old, and a
  consumer compiled against `zoo`'s new header and `shop`'s old one fails to link (`o1.log`).""","""`o1.sh` rebuilds `zoo` with its `MonsterId` entries reordered while `shop`'s header and object stay old, and a
  consumer compiled against `zoo`'s new header and `shop`'s old one fails to link, both through `shop_GetItems()` and
  through `shop_Favourite()`, a precomputed result of `zoo`'s id type with no container (S2) (`o1.log`)."""),
("""  lookup's block; kind and branch enums, retired flags and coded ids' codes are type blocks under rule 1; view structs
  are type blocks too, and within a package a view is filled only by a `Read` reached through a stamped container).""","""  lookup's block; kind and branch enums, retired flags, coded ids' codes and views are type blocks under rule 1, and
  within a package a view is filled only by a `Read` reached through a stamped container)."""),
("""  the reference rows name their flags, one list in both ADRs (ADR-0031 CBR-13): **hosted** `-std=c99 -O2` and `-Os`
  with `-fno-stack-protector`; **freestanding** `-std=c99 -ffreestanding -nostdlibinc -fno-stack-protector` at `-O2`
  and `-Os`, plus `-fno-pic` on i386 and powerpc (a position-independent i386 object leaves the linker-defined
  `_GLOBAL_OFFSET_TABLE_` undefined). `-nostdlibinc` is clang's, so the freestanding rows are clang's (x86-64, i386,
  powerpc, `thumbv7em-none-eabi`), as P4 §3.1 found. On those rows the undefined-symbol set of every generated and
  runtime object is a subset of {`abort`} when hosted (an object with no trap has none) and empty when freestanding
  (CT-09; I4); §4.9's `shop.gen.c` meets it on every one of them (`ref_rows.log`).""",
"""  the reference rows name their flags, one list in both ADRs (ADR-0031 CBR-13), every row at `-O2` and at `-Os`:
  - **hosted**, gcc and clang, x86-64: `-std=c99 -fno-stack-protector`;
  - **freestanding, clang**: `-std=c99 -ffreestanding -nostdlibinc -fno-stack-protector`, on x86-64
    (`--target=x86_64-linux-gnu`), i386 (`--target=i386-linux-gnu`, plus `-fno-pic`: a position-independent i386 object
    leaves the linker-defined `_GLOBAL_OFFSET_TABLE_` undefined), powerpc (`--target=powerpc-linux-gnu`, plus `-fno-pic`)
    and Cortex-M4 (`--target=thumbv7em-none-eabi -mcpu=cortex-m4`);
  - **freestanding, gcc** (CS-30 and §4.10 promise GCC): `-std=c99 -ffreestanding -fno-stack-protector`, without
    `-nostdlibinc`, which is clang's alone, on x86-64, the only target this machine's gcc has (no 32-bit or cross
    headers, P4 §3.1).

  On those rows the undefined-symbol set of every generated and runtime object is a subset of {`abort`} when hosted (an
  object with no trap has none) and empty when freestanding (CT-09; I4); §4.9's `shop.gen.c` meets it on every row
  (`ref_rows.log`)."""),
("""`shop/shop.gen.h` (1,427 lines), `enumonly.c`, `m2.sh`, `m2.log`, `o1.sh`, `o1.log`, `ref_rows.log`,""","""`shop/shop.gen.h` (1,457 lines), `enumonly.c`, `favonly.c`, `m2.sh`, `m2.log`, `o1.sh`, `o1.log`, `gc.sh`, `gc.log`,
`refrows.sh`, `ref_rows.log`,"""),
("""compiled against both headers fails to link with 1 undefined reference, `zoo_d_MonsterId_La89ed86f4427a725`, the old
type stamp object `shop_GetItems()` reads (`o1.log`); the old consumer with both old objects links.""","""compiled against both headers fails to link with 1 undefined reference, `zoo_d_MonsterId_La89ed86f4427a725`, the old
type stamp object `shop_GetItems()` reads, and so does a consumer calling only `shop_Favourite()` (a precomputed
result of `zoo_MonsterId`, defined in `.gen.c` behind a reading wrapper: 1 undefined reference, the same symbol) (`o1.log`);
the controls with both old objects link."""),
("""Measured: `shop.gen.c` at gcc `-O2` has 581 B of `.rodata` (573 B plus 8 of `.rodata.cst8`),""","""Measured: `shop.gen.c` at gcc `-O2` has 613 B of `.rodata` (605 B plus 8 of `.rodata.cst8`; 32 B of it the 19 type
stamp objects with their alignment, which `--gc-sections` drops when unread, `gc.log`),"""),
("""on Cortex-M4, 537 B of `.rodata` (plus 6 of `.rodata.str1.1`);""","""on Cortex-M4, 553 B of `.rodata` (plus 6 of `.rodata.str1.1`);"""),
("""On ADR-0031's reference rows (CS-34),
`shop.gen.c`'s undefined-symbol set is empty on clang's freestanding x86-64, i386 (`-fno-pic`), powerpc (`-fno-pic`)
and Cortex-M4 rows at `-O2` and `-Os`, and `abort` alone on the hosted gcc rows (`ref_rows.log`).""","""On CS-34's reference rows,
`shop.gen.c`'s undefined-symbol set is empty on every freestanding row (clang x86-64, i386, powerpc, Cortex-M4; gcc
x86-64) at `-O2` and `-Os`, and `abort` alone on the hosted gcc and clang rows (`ref_rows.log`)."""),
])
edit('part4.md',[
("""| `TestCStampTypes` (CT-17; M2, O1) | for every example: a member inserted, renamed, retired or reordered within an enum, kind or branch type, a changed `@codes` code, two table entries reordered, and a view's member added,""","""| `TestCStampTypes` (CT-17; M2, O1, S1, S2) | for every example: a member inserted, renamed, retired or reordered within an enum, kind or branch type, a changed `@codes` code, two table entries reordered, and a view's member added,"""),
("""still links. Stamps are computed by the generator here, unlike §4.9's hand-renamed proof | GEN-C-BAKED |""","""still links; across packages, a consumer of each accessor kind that reads another package's type (`Get<V>()`, a lookup, a precomputed result, a list constant) fails against a rebuilt owner; every public record, variant and enum of every example has its type stamp object whether or not another package uses it, and an owner's output is byte-identical with and without an importer. Stamps are computed by the generator here, unlike §4.9's hand-renamed proof | GEN-C-BAKED |"""),
("""no relocation section against data (`-fPIC`), no `.init_array`; on the reference rows with their named flags (`-fno-stack-protector` among them) the undefined-symbol set (`nm -u`) of every generated and runtime object is a subset of {`abort`} when hosted and empty when freestanding, at `-O2` and `-Os` on x86-64 and Cortex-M4, and on AArch64 when TESTKIT-CC has that row (CS-34's rule, shared with ADR-0031, L3, N2) |""","""no relocation section against data (`-fPIC`), no `.init_array`; on CS-34's reference rows with their named flags the undefined-symbol set (`nm -u`) of every generated and runtime object is a subset of {`abort`} when hosted (gcc and clang, x86-64) and empty when freestanding (clang on x86-64, i386, powerpc and Cortex-M4; gcc on x86-64), at `-O2` and `-Os`, and on AArch64 when TESTKIT-CC has that row (CS-34's rule, shared with ADR-0031, L3, N2) |"""),
("""  under `emit c { mode: baked }` in a package of its own,""","""  under `emit c { mode: baked }` in a package of its own (whose type stamp objects, one byte per type, CS-04 rule 1,
  are in the bytes, as everything the object holds),"""),
("""  - nothing for lookup indexes (sorted key index, code index), rank directories, dictionaries' arrays or array tails,
    which are H's overheads over the information.""","""  - nothing for lookup indexes (sorted key index, code index), rank directories, dictionaries' arrays, array tails,
    or stamp objects, which are H's overheads over the information (the stamp objects are one byte per type of the
    fixture's package, a handful against its bytes)."""),
])
s=open('part5.md').read()
a="""28. The fourth draft extended M2 to enum, id, kind and branch types only; another package's view struct, filled by
    the naming package's `Read`, has the same hazard (included in CS-04 rule 1, beyond O1's list)."""
assert a in s
s=s.replace(a,"""28. The fourth draft extended M2 to enum, id, kind and branch types only; another package's view struct, filled by
    the naming package's `Read`, has the same hazard. The fifth draft added type blocks only for views an importer
    fills, which made an owner's output depend on its importers (resolved by S1: every public record and variant has
    its type block and stamp object unconditionally, as make hooks are written, CODEGEN §5.14, DECISIONS 323).
29. The fifth draft's cross-package read covered `Get<V>()` and lookups only (resolved by S2: every accessor of Q that
    returns or reads another package's type, its header wrapper when defined in `.gen.c`).
30. The fifth draft's freestanding reference rows were clang's alone, against CS-30's GCC promise (resolved by S3: a gcc
    freestanding x86-64 row without `-nostdlibinc`).""")
lines=s.split('\n')
idx=[i for i,l in enumerate(lines) if l.startswith('| TESTKIT-CC |')][0]
lines[idx]=lines[idx].replace("`UndefinedSymbols` (`nm -u`, CS-34's rule);","`UndefinedSymbols` (`nm -u`, CS-34's rule) on CS-34's rows: hosted gcc and clang x86-64, freestanding clang x86-64, i386, powerpc and Cortex-M4 and gcc x86-64;")
s='\n'.join(lines).replace('1,427 lines','1,457 lines')
open('part5.md','w').write(s)
s=open('part1.md').read()
a="across packages, `zoo` rebuilt with reordered ids against `shop`'s old header and object: 1 undefined reference, the old type stamp (`o1.log`); stamps renamed by hand, none computed"
assert a in s
s=s.replace(a,"across packages, `zoo` rebuilt with reordered ids against `shop`'s old header and object: 1 undefined reference, the old type stamp, through a value and through a container-less precomputed result alike (`o1.log`); unread type stamp objects dropped by `--gc-sections` (`gc.log`); stamps renamed by hand, none computed")
s=s.replace("`shop.gen.c`: `.rodata` 581 B,","`shop.gen.c`: `.rodata` 613 B (32 of them type stamp objects),").replace("(**this ADR's own**, `A30/build.log`, round 5)","(**this ADR's own**, `A30/build.log`, round 6)")
open('part1.md','w').write(s)
