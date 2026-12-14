import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""`Open` reads `bytes[0..len)` and nothing else, does no I/O, calls no library function and allocates nothing.""",
"""`Open` reads `bytes[0..len)` and nothing else, does no I/O, calls no library function and allocates nothing. Every out-of-line accessor of a `data` emit is defined in `.gen.c` as `<prefix>_d_<S>_<Word>_L<h>` behind a `static inline` wrapper of its public name, `<h>` hashing the value's header block with the blocks of every type it names or fills, in package-path then declaration order, and `Open`'s wrapper reads the stamp object of every type of another package the value names, so a unit compiled against a stale header, or a stale package beside a rebuilt one, fails to link; only the container's `Len` and `At` are plain inline functions.""")
r("""   pointer is. The caller keeps the bytes alive and
   unchanged while the container is used; a read after a change is undefined.""",
"""   pointer is. Every out-of-line accessor is defined under a stamped name behind an inline wrapper,
   and Open's wrapper reads each foreign type's stamp object, so a stale unit fails to link. The
   caller keeps the bytes alive and unchanged while the container is used; a read after a change
   is undefined.""")
r("""- `use_shop.c`, the consumer:""",
"""- the stamp (CBR-01), **with stamps written by hand; none is computed**: `shop.gen.h` declares `shop_Potions_Open` and
  `shop_Potions_Read` as `static inline` wrappers over `shop_d_Potions_Open_Laaaaaaaaaaaaaaaa` and
  `shop_d_Potions_Read_Laaaaaaaaaaaaaaaa`, which `stub.c` defines; `Len` and `At` are inline over the context;
  `Open`'s wrapper reads the foreign view type's stamp object `zoo_d_MonsterView_Lbbbbbbbbbbbbbbbb`, which
  `zoo_stub.c` defines as `zoo`'s output would; `zoo_stub_rebuilt.c` is `zoo` rebuilt with that view changed (its
  object renamed `…_Lcccccccccccccccc`); `reader.c` is a second unit that is handed a container and only calls `Len`,
  `At` and `Read`; `stale/shop.gen.h` is `shop.gen.h` with `Read`'s stamp renamed `…_Ldddddddddddddddd` (the two files
  differ in that name alone), and `stale/reader.c`, a copy of `reader.c` beside it, is compiled against it;
- `use_shop.c`, the consumer:""")
r("""`_GLOBAL_OFFSET_TABLE_` undefined, a symbol the linker supplies, so CBR-13's i386 and powerpc rows build `-fno-pic`. `f64.h`/`f64.c` hold CBR-10's float path, checked the same way (§2). This proves syntax,
sizes and the shape of the calls, not a reader.""",
"""`_GLOBAL_OFFSET_TABLE_` undefined, a symbol the linker supplies, so CBR-13's i386 and powerpc rows build `-fno-pic`.
The freestanding clang rows also compile with exactly rulings P4's flags (`-std=c99 -ffreestanding -fno-stack-protector
-nostdlibinc`, `-fno-pic` on i386 and powerpc), with no other include option. The stamp, by `tools/linkcheck.sh` in the
scratch tree: `use_shop.o`, `stub.o`, `zoo_stub.o` and `reader.o` link; with `stale/reader.o` in `reader.o`'s place the
link fails with "undefined reference to `shop_d_Potions_Read_Ldddddddddddddddd`" (the Read-only unit caught, review S1);
with `zoo_stub_rebuilt.o` in `zoo_stub.o`'s place, `shop`'s header and objects unchanged, it fails with "undefined
reference to `zoo_d_MonsterView_Lbbbbbbbbbbbbbbbb`" (the foreign type caught, review S2). `f64.h`/`f64.c` hold CBR-10's
float path, checked the same way (§2). This proves syntax, sizes, the shape of the calls and the link mechanism with
hand-written stamps; it proves no reader and no stamp computation.""")
anchor = "  - `codeTargets` is declared"
assert s.count(anchor)==1
s = s.replace(anchor, """- **The fourth review** (rulings P1-P4; the reviewer withdrew R9): S1 and S2 (P2, P3): CBR-01's stamp rewritten:
  every out-of-line `data` accessor stamped behind an inline wrapper (no run-time cost), `<h>` over the value's block and
  every type block it names or fills in package-path then declaration order, the snapshot's hash over its `@reload`
  values, `Open`'s and the snapshot `Open`'s wrappers reading each foreign type's stamp object, and the limit left (a
  view handed to a stale unit); `TestCBinStaleHeader` gains the Read-only unit and the two cross-package cases; §7.2's
  §8a and D-CBINREAD follow; §4.8's example proves the link mechanism with hand-written stamps. S3 (P1): §8. S4: §4.3
  quotes CS-23. P4: CBR-13's flag list.
""" + anchor)
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
