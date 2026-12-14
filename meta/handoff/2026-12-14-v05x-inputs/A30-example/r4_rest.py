import re
def edit(p, pairs):
    s=open(p).read()
    for a,b in pairs:
        assert a in s, (p, a[:100])
        s=s.replace(a,b)
    open(p,'w').write(s)
def block(p, start, end, new):
    s=open(p).read(); i0=s.index(start); i1=s.index(end,i0); s=s[:i0]+new+s[i1:]; open(p,'w').write(s)

edit('part1.md',[
("""    dependent map, a keyed list, a `table` field or an optional field has one home segment per value; every field on a
    cycle of the type graph is a cut, a row index in storage and a handle in the view, the same in every value.""",
"""    dependent map, a keyed list, a `table` field or an optional field has one segment per value holding every instance
    of it, each occurrence a row index (M1); every field on a cycle of the type graph is a cut, a handle in the view,
    the same in every value."""),
("""  data; a generated or runtime object whose undefined-symbol set is not `abort` alone on a hosted row, or not empty on a
  freestanding row (CS-34, shared with ADR-0031);""","""  data; a generated or runtime object whose undefined-symbol set, on a reference row with its named flags
  (`-fno-stack-protector` among them), is not a subset of {`abort`} when hosted, or not empty when freestanding (CS-34,
  shared with ADR-0031);"""),
])
s=open('part1.md').read()
i=s.index("| The worked example of §4.9 (**this ADR's own**"); j=s.index('\n',i)
s=s[:i]+"""| The worked example of §4.9 (**this ADR's own**, `A30/build.log`, round 4) | 64 compile steps OK (gcc and clang × C99/C11/C17/C2x over four files, among them an 8 KB byte-array pool; the stricter set; `-O0` with portable bits, linked and run; `-ffreestanding` at `-O2` and `-Os` for each generated `.c`; ASan+UBSan; Cortex-M4; big-endian powerpc, compiled; C++17 and C++20 consumers) and 6 refusals as intended (a handle of another position, in C and C++; another id domain from C++); every run's output equal, six recursive values included; `shop.gen.c`: `.rodata` 581 B, `.data` 0, `.bss` 0, no relocation section against data; the undefined-symbol set (`nm -u`) empty on every freestanding object and `abort` alone on every hosted one, with gcc's defaults (which enable the stack protector here) and with `-fno-stack-protector` (CS-34); a header with a changed `items` stamp fails to link (33 undefined references); after a reordered enum and after reordered table entries, the old header's consumer fails to link against the rebuilt `.gen.c` (35 and 45 undefined references, `m2.log`) | the surface compiles and runs; not a measurement of H |"""+s[j:]
open('part1.md','w').write(s)

edit('part2.md',[("    is `types`) by its key, in the key type's code; a recursive record by its home row (CL-02);","    is `types`) by its key, in the key type's code; an occurrence of a recursive class by its row in that class's segment\n    (CL-02);")])

# part3
block('part3.md','- **CS-17 Recursive types**','### 4.5 The view struct','''- **CS-17 Recursive types** (J1, K1-K3, M1). Every occurrence of a recursive class `C` in value `V` reads a row of `C`'s
  segment, whose position `S` is `<V>` or `<V>_<C>` (CL-02): a field's getter returns `pfx_<S>Row` (`bool` + out when
  optional), and a collection of `C` returns a handle whose `At` (baked) gives `pfx_<S>Row` and whose `ReadAt`,
  `ReadValueAt` and cursor read into `C`'s view; so a recursive walk stays within the segments' accessors, and no
  position name grows. `S` has `void pfx_<S>_Read(v, pfx_<S>Row r, pfx_<C>View *out)` and `void pfx_<S>_ReadRec(v,
  canon_rec h, pfx_<C>View *out)` (a variant's view for a variant), for every recursive class the value reaches; `ReadRec`
  traps on a handle past the segment. In the view, a cut is a `canon_rec` member (`<f>_` with `Get<F>` when optional),
  read by `ReadRec`; a non-cut member of a recursive class (`Shelf.root: Node?`, `Pair.left`, `Shelf` and `Pair` on no
  cycle) is held by value, its view being finite (CL-02), and `Read` fills it through its row index with `pfx_<S>_Read`.
  In `baked`, `canon_rec.at_` is the row of the segment and `p_` is NULL; in `data` (ADR-0031), `p_` points at the
  nested value's bytes and `at_` is their length.

''')
edit('part3.md',[
("""  `pfx_<V>_Open` (ADR-0031 CBR-01): a program moves between the modes by changing only how it acquires `v` (C3).
""","""  `pfx_<V>_Open` (ADR-0031 CBR-01): a program moves between the modes by changing only how it acquires `v` (C3).

  **Enum and id types in the stamp** (M2). A value's accessors cast to enum and id types and store positions in their
  order, so a stamp over the value block alone would miss an inserted or reordered member, or reordered table entries,
  which change only the type's block in the header and the tables in `.gen.c`. So: (1) every enum, id, kind and branch
  type has a **type block** in the header, and its stamp is the hash of that block (member names, order, values,
  codes, counts), computed as a value block's is; (2) a value's or a lookup's stamp hashes its own block **together with
  the type blocks of every enum, id, kind and branch type it names**, in the order they are declared; (3) every array an
  inline helper of a type reads carries the type's stamp, and every helper `.gen.c` defines for a type (`ToName`,
  `ToWire`, `FromWire`, `IsRetired`, `FromCode`) is defined under the stamped name `pfx_d_<E>_<Fn>_L<h>` and declared in
  the header with a `static inline` wrapper of the public name, so a program that names only an enum also references
  its stamp. Then a reordered enum changes its type's stamp and the stamp of every value and lookup naming it, and a
  consumer compiled against the old header fails to link against the rebuilt `.gen.c`: proved in §4.9's example
  (`m2.sh`): Rarity's members reordered, 35 undefined references, and a consumer naming only `shop_Rarity` 1; two
  `items` entries reordered, 45, while that enum-only consumer, whose type did not change, still links. Swept, what a
  `.gen.c` rebuild can leave stale in a header without changing a stamp: Canon `const` and bound-constant macros, the
  documented exception (K5); nothing else (lookup cell counts and parameter types are in the lookup's block; kind and
  branch enums and coded ids' codes are type blocks under (1); view structs are reached only through a value's `Read`,
  whose container carries the value's stamp)."""),
("""  that row's list (N16).""","""  that row's list (N16). That branch getter is `baked` only: the view holds no branch member for a list of dependent
  values, and the way both modes share is the per-element `At<Branch>` (N6)."""),
("""  `int64_t <f>Value` (its define value; 0 when an optional ref is absent) exactly where CODEGEN §5.8 gives a value
  getter and BINARY.md §6.3 holds the define table (L1): a field's own ref, a list field's elements (read by `AtValue`,
  the view holding the list's handle), a dependent arm's; refs to defines inside maps and nested lists are keys only;""","""  `int64_t <f>Value` (its define value; 0 when an optional ref is absent) exactly where `binwire` looks the define up
  (L1, N1; `internal/ir/defines.go:10-18`, `internal/binwire/decode_record.go:136-138, 201-203`): **a define ref carries
  a value where it is a record or case field whose type, without its outer `?`, is `ref D` or a non-keyed list `[ref D]`
  of non-optional refs, or a dependent arm of type `ref D`; at any depth, wherever the record stands; a `[ref D?]` list
  holds keys only** (a list's values are read by `AtValue`, the view holding the list's handle; refs to defines inside
  maps and nested lists are keys only);"""),
("""  `pfx_<T>View_Get<F>(const pfx_<T>View *view, F *out)`, which writes zero and returns false when absent.""","""  `pfx_<T>View_Get<F>(const pfx_<T>View *view, F *out)`, which returns false when absent and writes the member `Read`
  stored: zero, and for a `canon_str` the zero-length string with a valid `ptr` (a view accessor cannot reach the
  container, so it never makes a literal one)."""),
("""  length 0 has a valid, non-null `ptr` in both modes: the pool's start in `baked`, the pool always holding at least one
  byte, and the container's bytes in `data`; an absent string is that value);""","""  length 0 has a valid, non-null `ptr` in both modes: the pool's start in `baked`, the pool always holding at least one
  byte, and the container's bytes in `data`, where a present empty string's `ptr` may be one past the file's last
  byte; such a `ptr` is valid to form and never dereferenced; an absent string is that value);"""),
("""  define it first (a logging handler that does not return). **The undefined-symbol rule, shared with ADR-0031 (L3):**
  the undefined-symbol set of every generated and runtime object is `abort` alone on hosted rows and empty on
  freestanding rows, at `-O2` and `-Os` on the reference rows (CT-09; I4).""","""  define it first (a logging handler that does not return). **The undefined-symbol rule, shared with ADR-0031 (L3, N2):**
  the reference rows name their flags, `-fno-stack-protector` among them; on those rows the undefined-symbol set of
  every generated and runtime object is a subset of {`abort`} when hosted (an object with no trap has none) and empty
  when freestanding, at `-O2` and `-Os` (CT-09; I4). A toolchain that enables the stack protector adds its own
  `__stack_chk_fail` and `__stack_chk_guard` to any function with a local array: documented as the toolchain's, not
  ours. On this machine gcc enables `-fstack-protector-strong` by default; §4.9's objects show `abort` alone either way."""),
("""a home on a nested optional field with a hole (`shelves`) and mutual recursion with two homes (`chain`); only the string""","""a class first met at an optional field (`shelves`), at a list that is no cut (`forests`), at two non-cut fields
(`pairs`), and mutual recursion with two segments (`chain`); only the string"""),
("""record Shelf { label: String, root: Node? }
let shelves: [Shelf] = [{ label: "fine", root: { name: "sword", kids: [{ name: "shield", kids: [] }] } }, { label: "rare" }]""","""record Shelf { label: String, root: Node? }
let shelves: [Shelf] = [{ label: "fine", root: { name: "sword", kids: [{ name: "shield", kids: [] }] } }, { label: "rare" }]
record Forest { trees: [Node] }
let forests: [Forest] = [{ trees: [{ name: "blade", kids: [] }, { name: "iron", kids: [{ name: "herb", kids: [] }] }] },
                         { trees: [] }]
record Pair { left: Node?, right: Node? }
let pairs: [Pair] = [{ left: { name: "sword", kids: [] }, right: { name: "shield", kids: [] } },
                     { right: { name: "herb", kids: [] } }]"""),
("""static inline bool shop_Shelves_GetRoot(const shop_Shelves *v, shop_ShelvesRow r, shop_Shelves_RootRow *out); /* row r */""","""static inline bool shop_Shelves_GetRoot(const shop_Shelves *v, shop_ShelvesRow r, shop_Shelves_NodeRow *out); /* rank identity */
static inline shop_Forests_NodeRow shop_Forests_Trees_At(const shop_Forests *v, canon_list l, uint32_t i);  /* identity */
static inline bool shop_Pairs_GetRight(const shop_Pairs *v, shop_PairsRow r, shop_Pairs_NodeRow *out);   /* identity, base 1 */
void shop_Pairs_Node_Read(const shop_Pairs *v, shop_Pairs_NodeRow r, shop_NodeView *out);
canon_str shop_d_Rarity_ToName_L71a0b2c3d4e5f607(shop_Rarity v);                         /* M2: stamped helper */
static inline canon_str shop_Rarity_ToName(shop_Rarity v);                               /* its public wrapper */"""),
("""`zoo/zoo.gen.h`, `zoo/zoo.gen.c`, `shop/shop.gen.h` (1,153 lines),""","""`zoo/zoo.gen.h`, `zoo/zoo.gen.c`, `shop/shop.gen.h` (1,415 lines), `enumonly.c`, `m2.sh`, `m2.log`,"""),
("""Results (`build.log`, round 3,""","""Results (`build.log`, round 4,"""),
("""print what their sources hold (the tree depth first, the shapes, a shelf with its root and one with none, the chain
blade → 1 → iron → 2).""","""print what their sources hold (the tree depth first, the shapes, a shelf with its root and one with none, two forests,
two pairs, the chain blade → 1 → iron → 2)."""),
("""Measured: `shop.gen.c` at gcc `-O2` has 549 B of `.rodata` (541 B plus 8 of `.rodata.cst8`),""","""Measured: `shop.gen.c` at gcc `-O2` has 581 B of `.rodata` (573 B plus 8 of `.rodata.cst8`),"""),
("""on Cortex-M4, 492 B of `.rodata` (plus 6 of `.rodata.str1.1`);""","""on Cortex-M4, 537 B of `.rodata` (plus 6 of `.rodata.str1.1`);"""),
("""alone on the hosted ones (CS-34's rule);""","""alone on the hosted ones, with gcc's defaults and with `-fno-stack-protector` alike (CS-34's rule);"""),
("""byte-identical. A header whose `items` stamp differs from the object's fails to link with 33 undefined references.""","""byte-identical. A header whose `items` stamp differs from the object's fails to link with 33 undefined references;
after Rarity's members are reordered, `use_shop.c` built against the old header fails to link against the rebuilt
`.gen.c` with 35 undefined references and `enumonly.c` with 1; after two `items` entries are reordered, 45 and 0 (the
enum it names did not change, so it links, as it should); each new header with its new object links (`m2.log`)."""),
])
# CS-23 N6 note
edit('part3.md',[("""  `GetKind`, `As<Case>`, `Get<F>Branch`, `Get<F>As<Branch>`), the nested positions' `Read`,""","""  `GetKind`, `As<Case>`, `Get<F>Branch`, including a list of dependent values' branch, `Get<F>As<Branch>`), the nested
  positions' `Read`,""")])

# part4
edit('part4.md',[
("""  finite-parameter method's cells `<P>_<Fn>Cell`. A cut (CL-02) takes no position of its own: it reads rows of its
  class's home position `H`, whose path is where the value's walk first meets the class (CL-02, CS-17), so position
  paths are finite.""","""  finite-parameter method's cells `<P>_<Fn>Cell`. An occurrence of a recursive class `C` takes no position of its own:
  it reads rows of `C`'s segment, whose position is `<V>` when the value's rows are instances of `C`, else `<V>_<C>`
  (`C` UpperCamel; a variant's name for a variant) (CL-02, CS-17), so position paths are finite; `<V>_<C>` meeting a
  field position `<V>_<F>` of the same spelling is `E8005` `both`, with `@c(name:)` as the way out."""),
("""| `TestGetterObjects` (CT-16; K7) | every example value's getters compiled out of line (`header: stable`, gcc `-O2`, x86-64): no backward branch, no call but `CANON_C_TRAP()`'s | GEN-C-BAKED |""","""| `TestGetterObjects` (CT-16; K7, M4) | every example value's getters compiled out of line (`header: stable`, gcc `-O2 -fno-stack-protector`, x86-64): no backward branch outside CL-17's search form, exempt by name; no call outside the other checked getters, the `static` helpers of the same `.gen.c`, and `CANON_C_TRAP()` | GEN-C-BAKED |
| `TestCStampTypes` (CT-17; M2) | for every example: a member inserted into or reordered within an enum, kind or branch type, and two table entries reordered, each change that type's stamp and the stamp of every value and lookup naming it; a consumer built against the old header fails to link against the rebuilt `.gen.c`; a consumer naming only the type fails too; an unrelated type's consumer still links | GEN-C-BAKED |"""),
("""no relocation section against data (`-fPIC`), no `.init_array`; the undefined-symbol set (`nm -u`) of every generated and runtime object is `abort` alone on hosted rows and empty on freestanding rows, at `-O2` and `-Os` on x86-64 and Cortex-M4, and on AArch64 when TESTKIT-CC has that row (CS-34's rule, shared with ADR-0031, L3) |""","""no relocation section against data (`-fPIC`), no `.init_array`; on the reference rows with their named flags (`-fno-stack-protector` among them) the undefined-symbol set (`nm -u`) of every generated and runtime object is a subset of {`abort`} when hosted and empty when freestanding, at `-O2` and `-Os` on x86-64 and Cortex-M4, and on AArch64 when TESTKIT-CC has that row (CS-34's rule, shared with ADR-0031, L3, N2) |"""),
("""recursive values (records and variants through lists, maps, dependent maps, keyed lists, `table` fields and optionals; mutual recursion; a home on a nested optional field with holes; three levels and a 1,000-deep chain) read back, their cuts as CL-02's type rule says and their homes in its queue order;""","""recursive values (records and variants through lists, maps, dependent maps, keyed lists, `table` fields and optionals; mutual recursion; a class first met at an optional field, at a list that is no cut, at two non-cut fields; three levels and a 1,000-deep chain) read back, their cuts as CL-02's type rule says, one segment per class, rows in its queue order, the identity form where it applies;"""),
])
s=open('part4.md').read()
i0=s.index('- **C refuses three** with `E8019` `CTranslatedFn`'); i1=s.index('- Since `features/lookup` is refused')
s=s[:i0]+"""- **C refuses three** with `E8019` `CTranslatedFn`, each holding a translated function (and a `<last>_conformance.gen.cpp`
  in its golden): `examples/features/formulas` (`gear.canon`, many), `examples/features/lookup` (`upgradeScore(level:
  Int)`, unbounded, `lookup.canon:42`), `examples/guide/legacyformula` (`upgradedPrice(price: Int(0..=4_294_967_294), …)`,
  past 8,192 cells). They carry no C emit (M3): `examples/` is one project and a directory is one package (TYPES.md
  §3.1), so no copy of them can sit beside them; the refusal is proven by `E8019`'s `CTranslatedFn` findings txtar
  (§7.2, IR-CEMIT).
"""+s[i1:]
open('part4.md','w').write(s)

# part5
s=open('part5.md').read()
lines=s.split('\n')
def rowrep(start,new):
    idx=[i for i,l in enumerate(lines) if l.startswith('| '+start+' |')]
    assert len(idx)==1,start
    lines[idx[0]]=new
rowrep('EX-CEMITS',"| EX-CEMITS | `examples/` (the five packages of §7.5 that C accepts) | sonnet: example sources and goldens | GEN-C-FNS (W9) | M | each gains `emit c`, out in its own directory (`E8152` otherwise), goldens by `-update`, the diff read, MANIFESTs; the three with translated functions carry no C emit (M3); the list re-derived by reading each source after the tag (J10) |")
rowrep('LAYOUT-MODEL',"| LAYOUT-MODEL | `internal/gen/c/layout` (new) | opus: what C stores | S1 (W1) | M | CL-01-CL-04 (recursive types and cuts by the class graph, one segment per class, the queue, CL-02, K1, K3, M1; branch columns, CL-03), CL-15, CL-16, CL-21; the Go reference reader; `TestLayoutReadBack`, `TestLayoutRecursive` (CT-12) on every example value and on the unit's named fixtures, since recursive types first reach `examples/` at EX-C (W11): `internal/gen/c/layout/testdata/recursive/` (a recursive record and variant through every weak link, mutual recursion, a class first met at an optional field, at a list that is no cut, at two non-cut fields, a 1,000-deep chain); measures on P2's export (`/var/tmp/canon-05x-plan/P2/data/`, if present, else the examples) CL-16's (a) and (b) over every package and reports the one choice for the spec before GEN-C-TYPES (G2, J5) |")
rowrep('LAYOUT-FORMS',"| LAYOUT-FORMS | `internal/gen/c/layout` | opus: the chooser decides every byte | LAYOUT-MODEL (W2) | L | CL-05-CL-10 (the identity coding of row-index columns, M1), CL-12 (with CRT's reader test, CL-11), CL-14's step table, which lives in `clayout` and which `gen/c` renders from, and `TestFormsConstantTime` (K4, K7, N22), CL-17-CL-19 (G3, G4, J9), CL-22; `TestChooserMinimal`, `TestLayoutRecord`, `TestCBitsOrder`; `FuzzCLayout` clean for 3 min |")
gf=[l for l in lines if l.startswith('| GEN-C-FNS |')][0]
lines[lines.index(gf)]="| GEN-C-FNS | `internal/gen/c` | opus: lookups and refusals | GEN-C-FOREIGN (W8) | M | CS-24-CS-27; CT-05 on the unit's named fixture `internal/gen/c/testdata/lookups/` (an enum lookup, an integer-parameter lookup of precomputed cells with a sized type and a range, a constant-form lookup, a structured result), since integer-parameter lookups first reach `examples/` at EX-C (W11); `canon_eval` through `canon_c_width_fault`/`canon_c_range_fault` |"
gb=[l for l in lines if l.startswith('| GEN-C-BAKED |')][0]
lines[lines.index(gb)]=gb.replace("CT-09, CT-10, CT-15, CT-16 (K7: the out-of-line getters' object code);","CT-09, CT-10, CT-15, CT-16 (K7, M4: the out-of-line getters' object code), CT-17 (M2: types in the stamp, type helpers under stamped names);")
s='\n'.join(lines)
s=s.replace("""23. P2's 25.1% churn counted numeric layout changes only, not row counts (resolved by K6: CS-05).""","""23. P2's 25.1% churn counted numeric layout changes only, not row counts (resolved by K6: CS-05).
24. The third draft gave a nested home one-to-one rows, which a list or a second field of one class cannot have, and
    its queue never reached a nested home's rows (resolved by M1: one segment per class, every occurrence a row
    index, the identity coding).
25. The third draft's stamp missed reordered enum members and table entries (resolved by M2: type blocks in the stamp,
    type helpers under stamped names).
26. The third draft's `c-refused/` copies broke the one-project rule of `examples/` (resolved by M3: no C emit, the
    finding proven by txtar).""")
open('part5.md','w').write(s)
