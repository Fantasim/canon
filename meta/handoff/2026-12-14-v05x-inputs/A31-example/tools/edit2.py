import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))

r("""| nested record (non-optional) | its bit area and fields, inline | the nested `pfx_<R>View` by value (CS-20) |""",
"""| nested record that does not recur (non-optional) | its bit area and fields, inline | the nested `pfx_<R>View` by value (CS-20) |
| record that recurs (CL-02, CS-17: a field of `T` where `T` recurs on its own path) | its bit area and fields, inline, as any record | a `canon_rec` (CS-32), never the struct by value: `Read` sets `p_` to the nested record's first byte (its bit area) and `at_` to its length in bytes, which it learns while stepping over it to reach the next field, then `pfx_<H>_ReadRec(v, h, &view)` reads it into `T`'s view; optional, its presence in `has_` and `pfx_<T>View_Get<F>` writing the handle. Filled from file bytes, no allocation |""")
r("""| list, keyed list, `table` field | count, then elements (bit sets for `Bool` and optional elements) | a `canon_list` into the row's bytes (§4.4) |
| map | count, keys, then values | a `canon_map` into the row's bytes (§4.4) |""",
"""| list, keyed list, `table` field | count, then elements (bit sets for `Bool` and optional elements) | a `canon_list` into the row's bytes (§4.4); a list of a recursive `T` too, read by `ReadAt` and the cursor into `T`'s view; a list of dependent elements by `At<Branch>(v, l, i, &out)`, each element's branch from its own tag; a `[ref D]` into a define table by `At` (the key) and `AtValue` (CBS-07) |
| map | count, keys, then values | a `canon_map` into the row's bytes (§4.4); a dependent map's `{e in t: R(e)}` values read by `ReadValueAt` into `R`'s view, their dependent fields' branches from the file's tags |""")
r("""| ref into a `load.defines` table | its key | the key (`canon_str`); the define's value follows ADR-0030 ("Open for the orchestrator" item 2) |""",
"""| ref into a `load.defines` table | its key | the key (`canon_str`) and `int64_t <f>Value` (CS-20), the define's value, which `Read` finds in the emit's define table (CBS-07); for an optional ref, the key's presence in `has_` and `<f>Value` 0 when absent |""")
r("""`Find` result once). The alternative, keeping the id's position from `Open`, would need memory per ref and is refused
under Louis's rule.""",
"""`Find` result once). The alternative, keeping the id's position from `Open`, would need memory per ref and is refused
under Louis's rule.

**CBS-07, define values** (the orchestrator's ruling of 2026-12-14; ADR-0030 CS-20). A ref into a `load.defines` table
gives the view its key and `int64_t <f>Value`. A C `data` emit carries CODEGEN §5.8's table for every define table its
refs use: the define names sorted by their bytes, each a `(pool offset, length)` pair, beside their `int64_t` values,
all `static const` integer arrays with no pointer (CBR-13), the same data C++'s `detail::k<Table>Defines` holds. `Open`
looks each such key up when it reads the ref, and a key the table lacks is `unknownValue` (BINARY.md §6.3: the reader's
`held` set then includes the define table, so `bindiff.HeldOf`'s predicate at `run.go:116` adds C, and BINARY.md §6.3's
sentence names C, §7.1). `Read` fills `<f>Value` by a binary search over the sorted names, O(log D) for `D` defines
(not measured; P2's 154 ns at 7,761 names is the order of cost); `AtValue` does the same for a list element, and a
dependent field's define-ref branch value is read the same way. The value never comes from the file: a define's value
is a compile-time fact of the program (CODEGEN §5.8), so a file built against a newer header with a define this program
lacks is refused at `Open`, as Go's and C++'s loaders refuse it.""")
r("""| `table` field (BINARY.md §4.7) | its retired bit set (the keys start ⌈n/8⌉ after it) | the first record | the count |""",
"""| `table` field (BINARY.md §4.7) | its retired bit set (the keys start ⌈n/8⌉ after it) | the first record | the count |
| `canon_rec` (CS-32: `{p_, at_}`, no `n_`) | the nested record's first byte | its length in bytes | — |""")
r("""Every case fits CS-32's three members, so **every `canon_c.h` shape can be filled from file bytes with no allocation**:
the third section of a `table` field and the value bit set of an optional map value are found from `n_` by arithmetic.
A cursor uses""",
"""Every case fits CS-32's members, so **every `canon_c.h` shape can be filled from file bytes with no allocation**: the
third section of a `table` field and the value bit set of an optional map value are found from `n_` by arithmetic, and a
`canon_rec`'s length is known to `Read` because it steps over the record. CS-32's rule holds as written: in a list or
map `at_` is an offset from `p_`; in a cursor it is an offset from the container's bytes (rulings J13). A cursor uses""")
r("""- maps: `KeyAt(v, m, i)`, `ValueAt(v, m, i)` (record values: `ReadValueAt(v, m, i, &view)`), and `bool Find(v, m, key,""",
"""- dependent elements: `bool At<Branch>(v, l, i, T *out)`, false when element `i`'s tag names another branch; a `[ref D]`
  into a define table: `At` gives the key and `int64_t AtValue(v, l, i)` its value (CBS-07);
- maps: `KeyAt(v, m, i)`, `ValueAt(v, m, i)` (`bool` + out for `{K: V?}`; record values and a dependent map's values:
  `ReadValueAt(v, m, i, &view)`), and `bool Find(v, m, key,""")
r("""- keyed lists and `table` fields the same `Find` by key, O(n), and a `table` field `Key` and `Retired` (its keys and
  retired bits; `GetId` only where its id is an enum, a coded table's, which a table field never is, BINARY.md §4.7).""",
"""- keyed lists and `table` fields the same `Find` by key, O(n); a `table` field's `canon_str Key(v, l, i)` (its keys
  section, O(i)) and `bool Retired(v, l, i)` (its retired bits, O(1)); it has no `GetId` and no `Get` (CS-14).""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
