def edit(p, pairs):
    s=open(p).read()
    for a,b in pairs:
        assert a in s, (p, a[:100])
        s=s.replace(a,b)
    open(p,'w').write(s)
s=open('part3.md').read()
i0=s.index('  **Enum and id types in the stamp** (M2).'); i1=s.index('  **Inline functions without a container** (K5).')
s=s[:i0]+'''  **Types in the stamp** (M2, O1). A value's accessors cast to enum and id types and store positions in their order,
  so a stamp over the value block alone would miss an inserted, renamed, retired or reordered member, a changed code,
  or reordered table entries, which change only the type's block in the header and the tables in `.gen.c`. So:
  1. every enum, id, kind and branch type, and every record or variant whose view another package's accessors fill, has
     a **type block** in its owner's header; its stamp is the hash of that block (member names, order, values, codes,
     retired flags, counts; a view's members and their order), computed as a value block's is; the block declares a
     **type stamp object** `pfx_d_<E>_L<h>` (`extern const unsigned char`, one byte, defined in the owner's `.gen.c`);
  2. a value's or a lookup's stamp hashes its own block **together with the type blocks of every type it names**, its own
     package's and other packages' alike, in package-path order, then declaration order. For another package's type the
     naming package reads the block from the owner's emit as copy resolution selects it (CODEGEN §2.8): a copy of Q
     already uses one copy of each imported package P and follows that copy's options (`E8004` `copyOptions`: "a copy's
     code follows its imports' options"), and Q's generated code already holds P's type names and Q's data P's positions,
     so depending on the text of P's type blocks adds no input Q's output did not already depend on;
  3. every array an inline helper of a type reads carries the type's stamp, and every helper `.gen.c` defines for a type
     (`ToName`, `ToWire`, `FromWire`, `IsRetired`, `FromCode`) is defined under the stamped name `pfx_d_<E>_<Fn>_L<h>`
     and declared in the header with a `static inline` wrapper of the public name, so a program that calls a helper of a
     type references its stamp. A program that names an enum without calling a helper (a `switch`, a comparison, an
     enumerator stored in its own struct) references nothing and reads no data: it holds the header's enumerators, which
     are compile-time constants of the header as a Canon `const` is (K5);
  4. **across packages** (O1): when a value block of package Q names a type of another package P, Q's `q_Get<V>()` reads
     that type's stamp object once before returning the container, `(void)*(const volatile unsigned char
     *)&p_d_<E>_L<h>;` (the volatile read cannot be elided, so the reference survives every optimisation level), one
     read per such type in rule 2's order; Q's value block redeclares the object (`extern const unsigned char
     p_d_<E>_L<h>;`, identical to the owner's declaration, valid C), so a stale Q header always compiles and fails at
     link. Every consumer of Q's value calls `q_Get<V>()`, so every consumer pulls P's type stamp in; an inline accessor
     that only casts (a getter returning `p_<E>`) references nothing more, being reachable only through that `v`. A lookup
     of Q naming P's type performs the same read. Cost: one byte load per foreign type per `Get<V>()` call (not
     measured).

  Then a changed type changes its stamp and the stamp of every value and lookup naming it in any package, and a
  consumer compiled against an older header of either package fails to link against the rebuilt one. **§4.9's example
  proves the link mechanism with stamps renamed by hand, as the rule would rename them; no stamp was computed** (no
  generator exists): `m2.sh` reorders Rarity's members (35 undefined references; a consumer naming only `shop_Rarity` and
  calling `shop_Rarity_ToName`, 1) and two `items` entries (45; that enum-only consumer, whose type did not change, still
  links); `o1.sh` rebuilds `zoo` with its `MonsterId` entries reordered while `shop`'s header and object stay old, and a
  consumer compiled against `zoo`'s new header and `shop`'s old one fails to link (`o1.log`). Swept, what a `.gen.c`
  rebuild can leave stale in a header without changing a stamp: Canon `const` and bound-constant macros and enumerators
  used without a helper, the documented exception (K5); nothing else (lookup cell counts and parameter types are in the
  lookup's block; kind and branch enums, retired flags and coded ids' codes are type blocks under rule 1; view structs
  are type blocks too, and within a package a view is filled only by a `Read` reached through a stamped container).

'''+s[i1:]
open('part3.md','w').write(s)

edit('part2.md',[("""  also allows the **identity** coding: the index is the row (dense forms) or the cell's rank among the present cells
  (bitmap + rank + present) plus a base written as a literal, at 0 code bytes; it is costed with the other codings, and
  on equal bytes identity comes before frame of reference. A required non-cut field of a recursive class, whose
  instances the walk appends one per row, is the identity form, so it costs nothing; an optional one costs its presence.""",
"""  also allows the **identity** coding: the index is the row (dense forms) or the cell's rank among the present cells
  (bitmap + rank + present) plus a base written as a literal, at 0 code bytes. It is valid only when **every** present
  cell's index equals its row (or its rank among the present cells) plus the base, which the chooser tests on the
  indexes themselves, never infers from the shape; it is then costed with the other codings, and on equal bytes
  identity comes before frame of reference. With the walk order below it holds, for example, for a field that is the
  only occurrence of its class in each row's walk (`forests`' list elements, `pairs`' `right` with base 1 in §4.9), and
  not for two fields of one class in one row, which interleave (`pairs` with both fields present in every row gives
  `left` 0, 2, 4 … and `right` 1, 3, 5 …: see O2 under CL-02)."""),
("""    the same walk order, appended and queued the same way. A value whose root is a recursive class has its own elements
    as the segment's first rows, in order, so `Len` and `At` count them and the segment is longer.""",
"""    the same walk order, appended and queued the same way. A value whose root is a recursive class has its own elements
    as the segment's first rows, in order, so `Len` and `At` count them and the segment is longer. **The walk order is
    fixed once by measurement** (O2): row-major as written here, or one field over all rows before the next field
    (which would make `pairs`-shaped columns identity at 0 bytes), whichever gives the fewest bytes on LAYOUT-MODEL's
    recursive fixture, chosen as G2 fixes the string-length form and written into the spec; the row-major order stands
    until then.
  - **Values are trees.** A Canon value holds no cycle: every value is immutable (EVALUATION.md §4.1) and a value that
    reads itself while it is built is a cycle between values (`E4301`, EVALUATION.md §3.2); refs are keys, never
    followed. So the walk is finite, and an instance written twice in the source (a `let` used at two places) is stored
    once per occurrence, as every target's data holds it."""),
])

s=open('part4.md').read()
a="| `TestCStampTypes` (CT-17; M2) | for every example: a member inserted into or reordered within an enum, kind or branch type, and two table entries reordered, each change that type's stamp and the stamp of every value and lookup naming it; a consumer built against the old header fails to link against the rebuilt `.gen.c`; a consumer naming only the type fails too; an unrelated type's consumer still links | GEN-C-BAKED |"
assert a in s
s=s.replace(a,"| `TestCStampTypes` (CT-17; M2, O1) | for every example: a member inserted, renamed, retired or reordered within an enum, kind or branch type, a changed `@codes` code, two table entries reordered, and a view's member added, each change that type's stamp and the stamp of every value and lookup naming it, in its package and in another (O1); a consumer built against the older header of either package fails to link against the rebuilt one; a consumer that calls a helper of only the changed type fails too, while one that only switches on its enumerators references nothing and links (documented, rule 3 of CS-04); an unrelated type's consumer still links. Stamps are computed by the generator here, unlike §4.9's hand-renamed proof | GEN-C-BAKED |")
open('part4.md','w').write(s)

s=open('part5.md').read()
lines=s.split('\n')
idx=[i for i,l in enumerate(lines) if l.startswith('| IR-CEMIT |')][0]
lines[idx]=lines[idx].replace("`TestEveryEmitJudged` |","`TestEveryEmitJudged`; `checkMethodCycles` judges C emits (`carriesResults` → `writesCode` includes `TargetC`, `internal/ir/rules_gen_methodcycle.go:121-131`), which CL-02's no-view-holds-itself proof needs (R6) |")
idx=[i for i,l in enumerate(lines) if l.startswith('| LAYOUT-MODEL |')][0]
lines[idx]=lines[idx].replace("reports the one choice for the spec before GEN-C-TYPES (G2, J5) |","reports the one choice for the spec before GEN-C-TYPES (G2, J5); measures CL-02's two walk orders (row-major, field-major) on the recursive fixture and reports the one with fewer bytes for the spec (O2) |")
idx=[i for i,l in enumerate(lines) if l.startswith('| GEN-C-FOREIGN |')][0]
lines[idx]=lines[idx].replace("| CS-16;","| CS-16; CS-04 rule 4 (O1: a foreign type's stamp object read by `Get<V>()`, CT-17's cross-package cases);")
s='\n'.join(lines)
a="- **The map threshold** of 16 pairs (G4) is unmeasured."
assert a in s
s=s.replace(a,a+"""
- **CL-02's walk order** (O2): row-major against field-major was not measured; LAYOUT-MODEL measures it.
- **The stamps** of §4.9's example are hand-written and the M2 and O1 proofs rename them by hand as the rule would; no
  stamp was computed. The cost of O1's one-byte volatile read per foreign type per `Get<V>()` was not measured.""")
s=s.replace("""26. The third draft's `c-refused/` copies broke the one-project rule of `examples/` (resolved by M3: no C emit, the
    finding proven by txtar).""","""26. The third draft's `c-refused/` copies broke the one-project rule of `examples/` (resolved by M3: no C emit, the
    finding proven by txtar).
27. The fourth draft's type stamps did not cross packages: an older header of a naming package linked against a
    rebuilt owner (resolved by O1: CS-04 rule 4, the foreign type stamp object read by `Get<V>()`).
28. The fourth draft extended M2 to enum, id, kind and branch types only; another package's view struct, filled by
    the naming package's `Read`, has the same hazard (included in CS-04 rule 1, beyond O1's list).""")
open('part5.md','w').write(s)
