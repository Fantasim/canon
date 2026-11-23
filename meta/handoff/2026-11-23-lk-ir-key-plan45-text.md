# LK-IR-KEY: IMPLEMENTATION-PLAN §4.5 additions (to paste at the LK landing)

Proposed by the LK-IR-KEY builder (2026-11-23). Check against the code and the reviewer's verdict before pasting.

```
// Key reads (DECISIONS 531; §4 review rule):
// KeyRead{T, Value *Value, Form KeyForm, Key PExpr, Path []*Field}: Value is a public top-level let of the package typed a table,
//   a keyed list or a map with String, integer or enum keys, read at Key (a value of the key type at its own type: never a ref,
//   an optional or none), then each field of Path from the element, in order.
//   KeyIndex `c[k]`: Path's fields are neither optional, refs nor collections; T is the scalar it ends on; E4002 when no element has Key.
//   KeyGet `c.get(k)` / `c.find(k)` then `?.f` / `.f` steps: T optional, none when no element has Key or an optional field of Path is
//     none; it stands only as the X of the Coalesce its `??` closes, or, when that `??` changes the present value's float width, as the
//     Value of the Let binding that X (If(IsNone(x), y, Convert(Unwrap(x))), G-l).
//   KeyHas `c.hasKey(k)` (table, keyed list), `c.contains(k)`, `k in c` (map): T Bool, Path empty.
//   Each distinct (Value, Path, Form) is one private helper of a baked emit (TypeScript embedded too), named ir.KeyHelperName
//   (keyAt_ / keyGet_ / keyHas_ + value + path fields, `_`-joined), reserved by the go (package scope), cpp (detail) and ts (module)
//   plans, E8005 on a collision; data and types emits refuse key reads (E8013 tableRead, E8014 TableRead), a baked emit whose values
//   leaves Value out is E8019 UnselectedTableRead.
// KeyForm: KeyIndex, KeyGet, KeyHas.
```

## Corrections after review (round 2)

Replace KeyRead's first line with:

```
// KeyRead{T, Value *Value, Form KeyForm, Key PExpr, Path []*Field}: Value is a public top-level let of the package typed a table,
//   a keyed list or a map with String, integer or enum keys, read at Key, a String, integer or enum value at its own type, never
//   converted to the key type (an integer is never narrowed: a key outside the key type matches no element, so E4002 for KeyIndex,
//   none for KeyGet, false for KeyHas, as the evaluator gives), never a ref, an optional or none; then each field of Path from the
//   element, in order.
```

Add to the helper line: "a translated fn's read or parameter spelled like a helper its body calls is E8005 `derived` in cpp and
ts; go escapes it, and every local, like any package-level name".
