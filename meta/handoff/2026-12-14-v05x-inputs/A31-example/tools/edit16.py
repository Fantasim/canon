import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
r("""`TestCBinReadDepTag` (BIN-12: in-record mismatch `armMismatch`, across a ref read by the tag, no key-to-branch table);""",
"""`TestCBinReadDepTag` (BIN-12: in-record mismatch `armMismatch`, across a ref read by the tag, no key-to-branch table); `TestCBinStaleHeader` (a consumer compiled against the old `data` header, after a view member is added and after an enum member is reordered, fails to link at `pfx_<V>_Open`'s stamped symbol, CS-04's method);""")
r("""an enum key set of 600 members is checked as integer keys, 4 bytes per key in the scratch (rulings L5);""",
"""an enum key set of 600 members is checked as integer keys, 4 bytes per key in the scratch (rulings L5); a keyed list keyed by an enum of at most 512 members, nested through a recursive type, with a repeat at an outer level reported after an inner level was read, gives `binwire`'s `keyRepeat` text and offset with its keys in the scratch (rulings N3); a `pfx_<S>_ReadRec` per recursive class the fixture reaches, `S` per CN-04;""")
r("""  `notData` and leaves the empty container, written member by member""",
"""  `notData` and leaves the empty container, written member by member; `Read` writes an absent string as
  `{(const char *)v->b_, 0}` (rulings L6); `ReadRec` steps through a local 4 KB array standing for CBR-07's fixed
  stack""")
r("""`-Os`: hosted gcc and clang on x86-64, `abort` alone; freestanding clang for thumbv7em, armv7m and riscv32, and for
i386 and powerpc with `-fno-pic`, nothing. Two findings of that check:""",
"""`-Os`, with the stub's 4 KB local array: hosted gcc with its defaults (this machine's gcc enables
`-fstack-protector-strong`), `abort` and `__stack_chk_fail`; hosted gcc with `-fno-stack-protector`, and hosted clang
either way, `abort` alone; freestanding gcc, and freestanding clang `-fno-stack-protector` for thumbv7em, armv7m and
riscv32, and for i386 and powerpc with `-fno-pic`, nothing (CBR-13, rulings N2). Two earlier findings of that check:""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
# §14 round 3 append before "  - `codeTargets` is declared"
anchor = "  - `codeTargets` is declared"
assert s.count(anchor)==1
s = s.replace(anchor, """- **The third review** (rulings N1-N6) and ADR-0030's fourth revision (ruling M1, M2):
  - R1 (N1): the define rule in `binwire`'s predicate, quoted as ADR-0030 CS-20 quotes it, in CBR-02, CBS-07 and both
    §4.3 rows, §7.1's BINARY.md §6.3 sentence (narrowing "a list field's elements"), §8a and D-CBINSURFACE; the
    dependent-arm line is `internal/binwire/decode_ref.go:201-203` (the ruling's "decode_record.go:201-203" points at
    `decode_ref.go`); `TestCBinReadDefines` gains a `[ref D?]` list (accepted) and a record inside a map value (refused).
  - R2 (N2): CBR-13 in CS-34's words with the rows' flags, `-fno-stack-protector` among them; §0's bug bar, §8a and
    `TestCBinSymbols` follow; §4.8 shows `nm -u` under gcc's defaults and with `-fno-stack-protector`.
  - R3 (N3): CBR-07, CBR-08, §4.4, §8a and D-CBINSCRATCH; GEN-C-BINCOLL's fixture. R4 (N4): CBR-09 and CRT-BIN's
    acceptance, `TestCBinSymbols` per toolchain version. R5 (N5): §4.3's string row. R6: §6.1's two S2 files, S2's step,
    §0 item 8's re-run of the grep. R7: §7.5's §1.6 clause. R8: §4.4's last paragraph. R9: the §4.3 table holds one
    `Bool` field row in this text (checked with `uniq -d` over its rows); nothing to remove. R10 (N6): §4.3's list row.
  - R11 (M1, M2): `pfx_<S>_ReadRec` per recursive class (§4.1, §4.3, §8a, the example's `shop_Elixirs_ReadRec`); a
    non-cut member of a recursive class read in place (§4.3); a `data` emit's stamp on `Open` (CBR-01) and only public
    helper names; the example's absent strings.
""" + anchor)
open(p, 'w').write(s)
print("ok", len(R))
