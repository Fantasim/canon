p='part2.md'; s=open(p).read()
def rep(a,b):
    global s
    assert a in s, a[:100]
    s=s.replace(a,b)
i0=s.index('  - **Homes.** In a value,'); i1=s.index('- **CL-03 Columns.**')
s=s[:i0]+open('cl02_new.md').read()+s[i1:]
rep("""  codes). A column whose cells are row indexes of a ref into a coded table, or of a recursive record, is never
  dictionary-coded, so its read stays within three dependent loads (J6). The forms, in tie-break order:""","""  codes). A column whose cells are row indexes of a ref into a coded table, or of a recursive class, is never
  dictionary-coded, so its read stays within three dependent loads (J6). A row-index column of a recursive class (M1)
  also allows the **identity** coding: the index is the row (dense forms) or the cell's rank among the present cells
  (bitmap + rank + present) plus a base written as a literal, at 0 code bytes; it is costed with the other codings, and
  on equal bytes identity comes before frame of reference. A required non-cut field of a recursive class, whose
  instances the walk appends one per row, is the identity form, so it costs nothing; an optional one costs its presence.
  The forms, in tie-break order:""")
rep("""- **CL-14 The constant-time rule** (J3, K4, K7).""","""- **CL-14 The constant-time rule** (J3, K4, K7, M4).""")
rep("""**rendered from one step table**, a table in `gen/c` mapping each (form, coding, element kind) the chooser can return to
  the read steps its C is written from; `TestFormsConstantTime` (LAYOUT-FORMS) walks that same table""","""**rendered from one step table**, a table in `internal/gen/c/layout` (`clayout`, LAYOUT-FORMS's) mapping each (form,
  coding, element kind) the chooser can return to the read steps its C is written from, which `gen/c` renders from
  (`clayout` never imports `gen/c`); `TestFormsConstantTime` (LAYOUT-FORMS) walks that same table""")
rep("""stable`, CS-05) with gcc `-O2` on x86-64 and checks the object code: no backward branch and no call but
  `CANON_C_TRAP()`'s (`abort`, or the trap instruction), so a rendering that strays from its steps is caught.""","""stable`, CS-05) with gcc `-O2 -fno-stack-protector` on x86-64 and checks the object code (CT-16): no backward branch
  outside CL-17's search form, which is exempt by name; no call outside the other checked getters, the `static`
  helpers of its own `.gen.c`, and `CANON_C_TRAP()` (`abort`, or the trap instruction), so a rendering that strays from
  its steps is caught.""")
open(p,'w').write(s)
