import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""   D-CSURFACE's shared subset).** Every accessor takes the container first, then a row handle; Len,
   At, Find, FindBy, Get and GetId of a coded id, Key, Retired, Read, the collection accessors and
   the view types are common to both modes, so a program moves between them by changing how it
   acquires a value, except where a ref into a table of its own package is an id in baked and a key
   in data. Read fills the view struct of baked mode; a ref holds its key getter's type and is
   resolved by the target's Find or Get; a collection is a canon_list or canon_map into the row with
   a canon_cursor, and an element, key or value found by position costs the elements before it, a
   map's Find a scan.""",
"""   D-CSURFACE's shared subset).** Every accessor takes the container first, then the row handle of
   its position; Len, At, Find, FindBy, Get and GetId of a coded id, Key, Retired, Read, ReadRec,
   the collection accessors, <Fn>Cell and the view types are common to both modes, so a program
   moves between them by changing how it acquires a value, except where a ref into a table of its
   own package is an id in baked and a key in data. Read fills the view struct of baked mode; a ref
   holds its key getter's type and is resolved by the target's Find or Get; a ref into a define
   table also holds the define's value, found in the table the emit carries; a recursive record is a
   canon_rec into the file; a collection is a canon_list or canon_map into the row with a
   canon_cursor, and an element, key or value found by position costs the elements before it, a
   map's Find a scan; an accessor of a recursive position steps over a recursive value on a fixed
   explicit stack of 512 levels.""")
r("""   bytes, len, err)` checks the head and every chunk and row in BINARY.md §6's order, then keeps only
   the bytes' address and the offsets a read needs, 16 to 40 bytes and at most 56 per value. Nothing
   after Open fails: Len, At, Find, Get, Key, Retired and Read, which decodes a row's checked bytes
   into a view whose strings and collection handles point into the bytes;""",
"""   bytes, len, err)` checks the head and every chunk and row in BINARY.md §6's order, then keeps only
   the bytes' address and the offsets a read needs, 16 to 40 bytes and at most 56 per value. Nothing
   after Open fails: Len, At, Find, Get, Key, Retired, Read and ReadRec, which decode checked bytes
   into a view whose strings, recursive records and collection handles point into the bytes;""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
