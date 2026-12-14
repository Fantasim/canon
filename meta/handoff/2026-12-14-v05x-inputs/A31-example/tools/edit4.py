import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""and `Read`, which decodes a row into the caller's `<prefix>_<T>View` (§8a's view; strings are `canon_str` into the bytes; a collection is a `canon_list` or `canon_map` into the row's bytes, read with `canon_cursor`, and `At`, `ReadAt`, `KeyAt`, `ValueAt` and `ReadValueAt` on it cost the elements before them except for `Bool`, presence, fixed-width and mask elements, and a map's `Find` is a scan).""",
"""and `<prefix>_<V>_Read(v, <prefix>_<V>Row, view)`, which decodes a row into the caller's `<prefix>_<T>View` (§8a's view; a `data` emit declares the root position's row type and `Read` only; strings are `canon_str` into the bytes; a recursive record is a `canon_rec` whose `p_` is the record's first byte and `at_` its length, read by `<prefix>_<H>_ReadRec`; a collection is a `canon_list` or `canon_map` into the row's bytes, read with `canon_cursor`, and `At`, `At<Branch>`, `AtValue`, `ReadAt`, `KeyAt`, `ValueAt`, `ReadValueAt` and a `table` field's `Key` on it cost the elements before them except for `Bool`, presence, retired, fixed-width and mask elements, and a map's `Find` is a scan; a ref into a `load.defines` table gives its key and `<f>Value`, found in the define table the emit carries).""")
r("""**CBR-07** `Open` validates a non-recursive type with a stack its type bounds, stated per value in the generated header; a recursive type's levels, and an enum key set of more than 512 members, live in the scratch, never on the stack. """,
"""**CBR-07** `Open` validates a non-recursive type with a stack its type bounds, stated per value in the generated header; a recursive type's levels, and an enum key set of more than 512 members, live in the scratch, never on the stack; after `Open`, an accessor of a recursive position (and `ScratchSize`) steps over a recursive value on a fixed explicit stack of 512 levels, about 4,096 bytes, the same for every file, stated beside it in the header. """)
r("""refs into another package's table whose C emit is `baked` through its id (`unknownValue`); any other ref is a key.""",
"""refs into another package's table whose C emit is `baked` through its id, and refs into a `load.defines` table through the emit's define table (`unknownValue`); any other ref is a key.""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
