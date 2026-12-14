import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
# R11 root-only Read + ReadRec per class
r("""compiles against a `data` one. In `data` mode only the root position has a row type and a `Read` (`pfx_<V>Row`,
`pfx_<V>_Read`), since no `data` accessor gives a row of a nested position: nested positions' rows come from `baked`'s
field getters and row-handle `At`, which CS-23 keeps `baked`'s, and a nested record is read through its view (by value,
`ReadAt`, `ReadValueAt` or `ReadRec`).""",
"""compiles against a `data` one. In `data` mode only the root position has a row type and a `Read` (`pfx_<V>Row`,
`pfx_<V>_Read`), since no `data` accessor gives a row of a nested position: nested positions' rows come from `baked`'s
field getters and row-handle `At`, which CS-23 keeps `baked`'s, and a nested record is read through its view (by value,
`ReadAt`, `ReadValueAt` or `ReadRec`). Beside it, a `data` emit declares `void pfx_<S>_ReadRec(const pfx_<V> *v,
canon_rec h, pfx_<C>View *out)` for **every** recursive class `C` the value reaches (ADR-0030 CL-02, CS-17, CN-04, as
ruling M1 fixes them): `S` is `<V>` when the value's rows are instances of `C`, else `<V>_<C>` (`C` in UpperCamel; a
variant's name for a variant), as ADR-0030's `shop_Tree_ReadRec`, `shop_Shapes_ReadRec`, `shop_Shelves_Node_ReadRec`,
`shop_Chain_ReadRec` and `shop_Chain_B_ReadRec` are; `baked`'s `pfx_<S>_Read(v, pfx_<S>Row, …)` of a segment that is
not the root has no `data` form, since `data` mode has no segment rows.""")
r("""| `pfx_<H>_ReadRec(v, canon_rec, &view)` |""", """| `pfx_<S>_ReadRec(v, canon_rec, &view)`, one per recursive class `C` the value reaches (`S` = `<V>` or `<V>_<C>`) |""")
r("""a recursive record is a `canon_rec` whose `p_` is the record's first byte and `at_` its length, read by `<prefix>_<H>_ReadRec`""",
"""a cut (a field on a cycle of the type graph, ADR-0030 CL-02) is a `canon_rec` whose `p_` is the value's first byte and `at_` its length, read by `<prefix>_<S>_ReadRec`, which a `data` emit declares for every recursive class `C` the value reaches (`S` = `<V>` when the value's rows are instances of `C`, else `<V>_<C>`), and a non-cut member of a recursive class is held by value, read in place""")
r("""and `pfx_<H>_ReadRec(v, h, &view)` reads it into its type's view (`pfx_<T>View` or `pfx_<X>View`);""",
"""and `pfx_<S>_ReadRec(v, h, &view)` (`S` = `<V>` or `<V>_<C>`, CS-17) reads it into its type's view (`pfx_<C>View`, a variant's for a variant);""")
# add non-cut row after the cut row: find the cut row end marker
r("""Filled from file bytes, no allocation; the step uses CBR-07's fixed stack |""",
"""Filled from file bytes, no allocation; the step uses CBR-07's fixed stack |
| a member of a recursive class that is not a cut (ADR-0030 CS-17: `Shelf.root: Node?`, `Pair.left`, with `Shelf` and `Pair` on no cycle; ruling M1) | its bytes inline | the nested view by value, its view being finite (CL-02): `Read` fills it by reading the nested value in place, as it reads any nested record; its own cuts are `canon_rec`s. (`baked` fills the same member through its row index with `pfx_<S>_Read`.) |""")
# R5 String row
r("""a present empty string points at the byte after its length, and an absent one (an optional's zero, `has_` clear) is `{(const char *)v->b_, 0}`, the container's first byte |""",
"""a present empty string points at the byte after its length, which may be one past the file's last byte: valid to form, never dereferenced (rulings N5); an absent one (an optional's zero, `has_` clear) is `{(const char *)v->b_, 0}`, the container's first byte, the member `Read` stores, which `pfx_<T>View_Get<F>` returns as it stored it (ADR-0030 CS-21: never a literal zero) |""")
# R10
r("""a list of dependent elements by `At<Branch>(v, l, i, &out)`, each element's branch from its own tag;""",
"""a list of dependent elements by `At<Branch>(v, l, i, &out)`, each element's branch from its own tag (rulings N6: the view has no branch member for a list of dependent values; the per-element `At<Branch>` is the way both modes share, and `Get<F>Branch` on such a list is a `baked` getter);""")
# R11 stamp: after the 'Rejected: P3 R7' bullet (insert before it)
r("""- Rejected: P3 R7's `const pfx_<V> *pfx_<V>_Open(bytes, len, arena, cap, err)` with `pfx_k<V>AllocPerByte`: the reader""",
"""- **A `data` emit's stamp** (ADR-0030 CS-04 and ruling M2 applied to `data`). A `data` emit has no baked layout, but its
  header and its `.gen.c` must still agree: `Read` writes the view structs the header declares, and the context's
  members are the header's. The `$schema` check at `Open` guards the file against the compiled reader, not the header
  against the object. So `pfx_<V>_Open`, `pfx_<V>_ScratchSize`, and the snapshot's `Open` and `ScratchSize`, are
  `static inline` wrappers in the header over `pfx_d_<V>_Open_L<h>` (and the like) defined in `.gen.c`, where `<h>` is
  the first 16 hex digits of the SHA-256 of the value's block of the header (context, row type, prototypes; comments
  removed, stamps zeroed, as CS-04 computes it) together with the type blocks of every enum, id, kind and branch type it
  names (M2) and the blocks of every view type its `Read`, `ReadRec`, `ReadAt` and `ReadValueAt` fill, in declaration
  order. A container is obtained only by `Open`, so a consumer compiled against a stale header fails to link, before
  any read. This text names only public names (`pfx_E_ToPosition`, `pfx_E_Member`, `pfx_<Rec>Id_ToWire`, `FromWire`,
  `FromCode`), never a helper's stamped `pfx_d_<E>_<Fn>_L<h>` symbol; a `data` emit's code calls the public wrappers,
  so it references the types' stamps too. GEN-C-BINREAD proves it with CS-04's method (a consumer compiled against the
  old header, a view member added, an enum member reordered: link errors).
- Rejected: P3 R7's `const pfx_<V> *pfx_<V>_Open(bytes, len, arena, cap, err)` with `pfx_k<V>AllocPerByte`: the reader""")
# example description
r("""  record type, `elixirs`, with its own container `shop_Elixirs`, row type `shop_ElixirsRow`, `_At` and `_Read`;""",
"""  record type, `elixirs`, with its own container `shop_Elixirs`, row type `shop_ElixirsRow`, `_At`, `_Read` and its own
  `shop_Elixirs_ReadRec` (its rows are `Potion`, so its segment position is `Elixirs`, CN-04);""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
