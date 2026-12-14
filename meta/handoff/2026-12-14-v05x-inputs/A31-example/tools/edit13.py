import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
PRED = ("a define ref is looked up, and carries a value, where it is a record or case field whose type, without its "
        "outer `?`, is `ref D` or a non-keyed list `[ref D]` of non-optional refs, or a dependent arm of type `ref D`; at "
        "any depth, wherever the record stands; a `[ref D?]` list holds keys only")
# R1 CBR-02
r("""     - a ref into a `load.defines` table names a define of the emit's define table (CODEGEN §5.8's sorted `(name,
       value)` table, which a C `data` emit carries), else `unknownValue`, **only** where BINARY.md §6.3 holds the table:
       "a field's own, a list field's elements, a dependent arm's" (`binwire`'s `atDefine`, `decode_ref.go:168-174`,
       and `heldKeys`, `:58`). A define ref inside a map, a nested list, a literal union, a stored result or a lookup
       cell is a key only, and an unknown key there is accepted, as `binwire` accepts it;""",
"""     - a ref into a `load.defines` table names a define of the emit's define table (CODEGEN §5.8's sorted `(name,
       value)` table, which a C `data` emit carries), else `unknownValue`, **only** where `binwire` holds the table,
       stated in its predicate's words (rulings N1; `internal/ir/defines.go:10-18`'s `DefineTarget`, which unwraps only a
       non-keyed list and asks for a `ref D`; `d.define` set per record field, `internal/binwire/decode_record.go:136-138`,
       and per dependent arm, `internal/binwire/decode_ref.go:201-203`, and reset after each; `heldKeys`,
       `decode_ref.go:58`): """ + PRED + """. So a record inside a map value, a list element or a case still has its
       define-ref fields looked up, while a define ref that is itself a map key or value, a nested list's element, a
       `[ref D?]` element, a literal union's base, a stored result or a lookup cell is a key only, and an unknown key
       there is accepted, as `binwire` accepts it;""")
# R1 §4.3 rows
r("""| ref into a `load.defines` table, as a field's own ref, a list field's elements or a dependent arm's (BINARY.md §6.3) | its key |""",
"""| ref into a `load.defines` table where `binwire` looks it up (rulings N1: a record or case field of type `ref D`, `ref D?` or non-keyed `[ref D]` of non-optional refs, or a dependent arm of type `ref D`, at any depth, a record inside a map value or a list element included) | its key |""")
r("""| ref into a `load.defines` table anywhere else (a map key or value, a nested list, a literal union, a stored result, a lookup cell) | its key | the key only, not looked up: an unknown key is accepted, as `binwire` accepts it (rulings L1) |""",
"""| a define ref that is not such a field or arm (itself a map key or map value, a nested list's element, a `[ref D?]` element, a literal union's base, a stored result, a lookup cell) | its key | the key only, not looked up: an unknown key is accepted, as `binwire` accepts it (rulings L1, N1). A record held in a map value or a list is no such place: its own define-ref fields are the row above |""")
# R1 CBS-07 paragraph
r("""**CBS-07, define values** (the orchestrator's ruling of 2026-12-14; ADR-0030 CS-20; rulings L1). Where BINARY.md §6.3
holds a define table, "a field's own, a list field's elements, a dependent arm's" (`binwire`'s `atDefine`,
`internal/binwire/decode_ref.go:168-174`, and `heldKeys`, `:58`), a ref into a `load.defines` table gives the view its
key and `int64_t <f>Value`; anywhere else it is a key only, never looked up, and an unknown key is accepted.""",
"""**CBS-07, define values** (the orchestrator's ruling of 2026-12-14; ADR-0030 CS-20; rulings L1, N1). In `binwire`'s
words, as ADR-0030's CS-20 quotes them: """ + "\"**" + PRED.replace("a define ref is looked up, and carries a value,", "a define ref carries a value") + "**\"" + """ (`internal/ir/defines.go:10-18`;
`internal/binwire/decode_record.go:136-138`, `decode_ref.go:201-203`). There a ref into a `load.defines` table gives the
view its key and `int64_t <f>Value` (a list's values are read by `AtValue`, the view holding the list's handle);
anywhere else it is a key only, never looked up, and an unknown key is accepted.""")
r("""(not measured; P2's 154 ns at 7,761 names is the order of cost); `AtValue` does the same for a list field's element,""",
"""(not measured; P2's 154 ns at 7,761 names is the order of cost); `AtValue` does the same for an element of a `[ref D]`
field,""")
# R1 §7.1
r("""- **§6.3, the ref bullet** (rulings L1). **Replace** "or, where a Go or C++ loader reads the define's value (a field's
  own, a list field's elements, a dependent arm's: CODEGEN.md §5.8, §5.6), into a load.defines table whose values the
  reader holds (every Go and C++ reader; no TypeScript one)" with "or, where a Go or C++ loader or a C reader reads the
  define's value (a field's own, a list field's elements, a dependent arm's: CODEGEN.md §5.8, §5.6, §8a), into a
  load.defines table whose values the reader holds (every Go, C++ and C reader; no TypeScript one)". A C `data` emit
  carries the define values its view holds there and nowhere else (CBS-07).""",
"""- **§6.3, the ref bullet** (rulings L1, N1). **Replace** "or, where a Go or C++ loader reads the define's value (a
  field's own, a list field's elements, a dependent arm's: CODEGEN.md §5.8, §5.6), into a load.defines table whose values
  the reader holds (every Go and C++ reader; no TypeScript one)" with "or, where a Go or C++ loader or a C reader reads
  the define's value, into a load.defines table whose values the reader holds (every Go, C++ and C reader; no
  TypeScript one): a define ref is looked up where it is a record or case field whose type, without its outer `?`, is
  `ref D` or a non-keyed list `[ref D]` of non-optional refs, or a dependent arm of type `ref D`, at any depth, wherever
  the record stands; a `[ref D?]` list holds keys only (CODEGEN.md §5.8, §5.6, §8a)". This narrows BINARY.md's "a list
  field's elements" to `binwire`'s predicate. A C `data` emit carries the define values its view holds there and
  nowhere else (CBS-07).""")
# R1 D-CBINSURFACE
r("""   holds its key getter's type and is resolved by the target's Find or Get; a field's own ref into a
   define table, a list field's elements and a dependent arm's also hold the define's value, found
   in the table the emit carries, and a define ref anywhere else is a key only;""",
"""   holds its key getter's type and is resolved by the target's Find or Get; a define ref that is a
   record or case field of type ref D or a non-keyed [ref D] of non-optional refs, or a dependent
   arm of type ref D, at any depth, also holds the define's value, found in the table the emit
   carries, and a define ref anywhere else is a key only;""")
# R1 §8a
r("""a ref into a `load.defines` table gives its key and, as a field's own ref, a list field's elements or a dependent arm's, `<f>Value`, found in the define table the emit carries (elsewhere it is a key only)""",
"""a ref into a `load.defines` table gives its key and, where it is a record or case field whose type, without its outer `?`, is `ref D` or a non-keyed list `[ref D]` of non-optional refs, or a dependent arm of type `ref D`, at any depth, wherever the record stands, `<f>Value`, found in the define table the emit carries (a `[ref D?]` list, and a define ref anywhere else, holds keys only)""")
r("""and refs into a `load.defines` table, where BINARY.md §6.3 holds it (a field's own, a list field's elements, a dependent arm's), through the emit's define table (`unknownValue`)""",
"""and refs into a `load.defines` table, in those places only, through the emit's define table (`unknownValue`)""")
r("""in a field's own ref, a list field's elements and a dependent arm; a key the table lacks there is `unknownValue` at `Open`; an unknown define key inside a map, a nested list and a literal union is accepted, as `binwire.Verdict` accepts it, and the view holds that key alone; an absent optional define ref reads `<f>Value` 0)""",
"""in a field's own ref, a `[ref D]` field's elements and a dependent arm; a key the table lacks there is `unknownValue` at `Open`, an unknown key in a define-ref field of a record inside a map value included; an unknown define key as a map value, inside a nested list, a `[ref D?]` list and a literal union is accepted, as `binwire.Verdict` accepts it, and the view holds that key alone; an absent optional define ref reads `<f>Value` 0)""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
