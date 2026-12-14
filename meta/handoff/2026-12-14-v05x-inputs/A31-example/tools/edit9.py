import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""  > A C reader allocates nothing (`S` is 0); a value whose rows hold a `String`-, integer- or literal-union-keyed collection, a recursive type or an enum key set of more than 512 members takes from its caller a scratch, whose size its `ScratchSize` computes: at most four bytes per byte of the file plus 4,096 bytes (CODEGEN.md §8a).""",
"""  > A C reader allocates nothing (`S` is 0); a value whose rows hold a `String`-, integer-, literal-union- or (over more than 512 members) enum-keyed collection, or a recursive type, takes from its caller a scratch, whose size its `ScratchSize` computes: at most four bytes per byte of the file plus 512 times the size of one level of its recursion stack (CODEGEN.md §8a).""")
r("""- **§6.3, the ref bullet. Replace** "(every Go and C++ reader; no TypeScript one)" with "(every Go, C++ and C reader;
  no TypeScript one)": a C `data` emit carries the define values its view holds (CODEGEN.md §5.8, §8a; CBS-07).""",
"""- **§6.3, the ref bullet** (rulings L1). **Replace** "or, where a Go or C++ loader reads the define's value (a field's
  own, a list field's elements, a dependent arm's: CODEGEN.md §5.8, §5.6), into a load.defines table whose values the
  reader holds (every Go and C++ reader; no TypeScript one)" with "or, where a Go or C++ loader or a C reader reads the
  define's value (a field's own, a list field's elements, a dependent arm's: CODEGEN.md §5.8, §5.6, §8a), into a
  load.defines table whose values the reader holds (every Go, C++ and C reader; no TypeScript one)". A C `data` emit
  carries the define values its view holds there and nowhere else (CBS-07).""")
r("""an enum key set of 600 members takes its bitset from the scratch;""",
"""an enum key set of 600 members is checked as integer keys, 4 bytes per key in the scratch (rulings L5); `Lv` measured and written into the header and §8a's figure;""")
r("""`TestCBinReadDefines` (CBS-07: every `<f>Value` equals the define table's value; a key the table lacks is `unknownValue` at `Open`)""",
"""`TestCBinReadDefines` (CBS-07, rulings L1: every `<f>Value` equals the define table's value, in a field's own ref, a list field's elements and a dependent arm; a key the table lacks there is `unknownValue` at `Open`; an unknown define key inside a map, a nested list and a literal union is accepted, as `binwire.Verdict` accepts it, and the view holds that key alone; an absent optional define ref reads `<f>Value` 0)""")
r("""| ref into a `load.defines` table | its key | the key (`canon_str`) and `int64_t <f>Value` (CS-20), the define's value, which `Read` finds in the emit's define table (CBS-07); for an optional ref, the key's presence in `has_` and `<f>Value` 0 when absent |""",
"""| ref into a `load.defines` table, as a field's own ref, a list field's elements or a dependent arm's (BINARY.md §6.3) | its key | the key (`canon_str`) and `int64_t <f>Value` (CS-20), the define's value, which `Read` finds in the emit's define table (CBS-07); for an optional ref, the key's presence in `has_`, and when absent the key the empty `canon_str` of rulings L6 and `<f>Value` 0 |
| ref into a `load.defines` table anywhere else (a map key or value, a nested list, a literal union, a stored result, a lookup cell) | its key | the key only, not looked up: an unknown key is accepted, as `binwire` accepts it (rulings L1) |""")
r("""**CBS-07, define values** (the orchestrator's ruling of 2026-12-14; ADR-0030 CS-20). A ref into a `load.defines` table
gives the view its key and `int64_t <f>Value`. A C `data` emit""",
"""**CBS-07, define values** (the orchestrator's ruling of 2026-12-14; ADR-0030 CS-20; rulings L1). Where BINARY.md §6.3
holds a define table, "a field's own, a list field's elements, a dependent arm's" (`binwire`'s `atDefine`,
`internal/binwire/decode_ref.go:168-174`, and `heldKeys`, `:58`), a ref into a `load.defines` table gives the view its
key and `int64_t <f>Value`; anywhere else it is a key only, never looked up, and an unknown key is accepted. A C `data`
emit""")
r("""refs use: the define names sorted by their bytes,""", """refs use in those places: the define names sorted by their bytes,""")
r("""(not measured; P2's 154 ns at 7,761 names is the order of cost); `AtValue` does the same for a list element, and a
dependent field's define-ref branch value is read the same way.""",
"""(not measured; P2's 154 ns at 7,761 names is the order of cost); `AtValue` does the same for a list field's element,
and a dependent arm's define-ref value is read the same way. An absent optional define ref has `<f>Value` 0
(rulings L6).""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
