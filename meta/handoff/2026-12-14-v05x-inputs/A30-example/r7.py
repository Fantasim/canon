def edit(p,pairs):
    s=open(p).read()
    for a,b in pairs:
        assert a in s,(p,a[:90]); s=s.replace(a,b)
    open(p,'w').write(s)
edit('part3.md',[
# ALIGNMENT
("""  `data` emit's stamp is the same rule** (ADR-0031 CBR-01, "A `data` emit's stamp"): `Open`, `ScratchSize` and the
  snapshot's two functions are `static inline` wrappers over `pfx_d_<V>_Open_L<h>`-style symbols in `.gen.c`, `<h>`
  hashing the value's block, the type blocks it names (M2, and O1 across packages) and the view blocks its reads fill;
  every container comes from `Open`, so a stale header fails to link, as `pfx_Get<V>()` makes it fail here. It adds
  `data`-mode files and symbols only: nothing of a `baked` or `types` output changes (J14).""",
"""  `data` emit's stamp is the same rule**, as ADR-0031 CBR-01 ("A `data` emit's stamp") states it: every out-of-line
  `data` accessor is defined under a stamped name behind a `static inline` wrapper of its public name (only the
  container's `Len` and `At`, which read the context alone, stay plain inline); one `<h>` per value hashes the value's
  block and the type blocks of every type it names or fills, its own package's and others', in package-path order,
  then declaration order; `Open`'s and the snapshot `Open`'s wrappers read each foreign type's stamp object (rule 4
  below); the limit left is a view filled in one translation unit and read by a stale one. It adds `data`-mode files
  and symbols only: nothing of a `baked` or `types` output changes (J14)."""),
# T4 rule 1
("""  1. every enum, id, kind and branch type, and every public record and variant (every view), has a **type block** in
     its owner's header, **unconditionally**, whether or not any package uses it, as make hooks are written "for each
     public record, variant case and dependent-type branch of its package, used or not" (CODEGEN §5.14, DECISIONS 323);""",
"""  1. every enum, id, kind and branch type, and every record and variant that has a view, `local` ones included (one
     rule, no second scope), has a **type block** in its owner's header, **unconditionally**, whether or not any
     package uses it, as make hooks are written "for each public record, variant case and dependent-type branch of its
     package, used or not" (CODEGEN §5.14, DECISIONS 323);"""),
# T5 rule 4
("""every type the value's block names; an accessor without a container does it in its own body when inline (a lookup,
     CS-25) and in its header wrapper when defined in `.gen.c` (a precomputed result, CS-24; a list or map constant's
     `Len`, `At`, `KeyAt`, `ValueAt`, `Find`, CS-08),""",
"""every type the value's block names; an accessor without a container does it in its own body when inline (a lookup,
     CS-25) and in its header wrapper when defined in `.gen.c` (a container-less value's `T pfx_Get<V>(void)` of a
     scalar or a `ref T`, CS-10; a precomputed result, CS-24; a list or map constant's `Len`, `At`, `KeyAt`, `ValueAt`,
     `Find`, CS-08),"""),
# T4 CS-20
("""  field and stored result, of the getter's C type (CS-07);""","""  field and stored result, of the getter's C type (CS-07). Every record and variant that has a view, `local` ones
  included, has its type block and type stamp object (CS-04 rule 1);"""),
# T1
("""  `at_` is the home row and `p_` NULL; in `data`,""","""  `at_` is a row of the class's segment (CL-02) and `p_` NULL; in `data`,"""),
("""`ReadRec` past its home's segment,""","""`ReadRec` past its class's segment,"""),
("""static inline bool shop_Tree_GetNext(const shop_Tree *v, shop_TreeRow r, shop_TreeRow *out);   /* the home's row */""","""static inline bool shop_Tree_GetNext(const shop_Tree *v, shop_TreeRow r, shop_TreeRow *out);   /* a row of Node's segment */"""),
("""static inline shop_Chain_BRow shop_Chain_GetB(const shop_Chain *v, shop_ChainRow r);     /* a row of B's home */""","""static inline shop_Chain_BRow shop_Chain_GetB(const shop_Chain *v, shop_ChainRow r);     /* a row of B's segment */"""),
# CS-34 sentence
("""  ours. On this machine gcc enables `-fstack-protector-strong` by default; §4.9's objects show `abort` alone either way.""","""  ours. On this machine gcc enables `-fstack-protector-strong` by default; §4.9's objects show `abort` alone either way.
  ADR-0031 CBR-13 names two more freestanding clang rows for the reader's runtime, armv7m and riscv32."""),
])
s=open('part5.md').read()
lines=s.split('\n')
def rowedit(start, a, b):
    i=[k for k,l in enumerate(lines) if l.startswith('| '+start+' |')][0]
    assert a in lines[i],(start,a); lines[i]=lines[i].replace(a,b)
rowedit('IR-CPLAN-DATA',"recursive homes,","the segments of recursive classes (CL-02),")
rowedit('GEN-C-TYPES',"| CS-01, CS-07-CS-09, CS-20, CS-21,","| CS-01, CS-04 rules 1 and 3 (type blocks, type stamp objects, the stamped helper names `pfx_d_<E>_<Fn>_L<h>` behind their wrappers), CS-07-CS-09, CS-20, CS-21,")
rowedit('GEN-C-FOREIGN',"CS-04 rule 4 (O1: a foreign type's stamp object read by `Get<V>()`, CT-17's cross-package cases);","CS-04 rule 4 (O1, S2: every accessor of a value that returns or reads another package's type reads that type's stamp object, `Get<V>()` before returning the container; CT-17's cross-package cases);")
rowedit('GEN-C-FNS',"| CS-24-CS-27;","| CS-24-CS-27; CS-04 rule 4 for container-less accessors (the header wrappers of precomputed results, container-less values and list or map constants that return or read another package's type, the reads inline in lookups);")
s='\n'.join(lines)
s=s.replace("The cost of O1's one-byte volatile read per foreign type per `Get<V>()` was not measured.","The cost of O1's one-byte volatile read per foreign type per accessor call was not measured.")
a="""fills, which made an owner's output depend on its importers (resolved by S1: every public record and variant has
    its type block and stamp object unconditionally, as make hooks are written, CODEGEN §5.14, DECISIONS 323)."""
assert a in s
s=s.replace(a,"""fills, which made an owner's output depend on its importers (resolved by S1: every record and variant that has a
    view, `local` ones included, has its type block and stamp object unconditionally, as make hooks are written, CODEGEN
    §5.14, DECISIONS 323).""")
open('part5.md','w').write(s)
s=open('part1.md').read()
a="| 5 | The layout stamp and the stable header | 4.2 | D-CSTAMP | GEN-C-BAKED |"
assert a in s
s=s.replace(a,"| 5 | The layout stamp and the stable header | 4.2 | D-CSTAMP | GEN-C-BAKED; GEN-C-TYPES (CS-04 rules 1 and 3); GEN-C-FOREIGN and GEN-C-FNS (rule 4) |")
open('part1.md','w').write(s)
