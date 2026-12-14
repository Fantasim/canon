import sys
p = sys.argv[1]
s = open(p).read()
R = []
def r(a, b): R.append((a, b))
# R2 CBR-13
r("""  armv7m, riscv32, i386 and powerpc freestanding): the undefined symbols are exactly `abort` on a hosted row, where
  `CANON_C_TRAP()` is `abort()` (ADR-0030 CS-34), and none on a freestanding row, where it is `__builtin_trap()`
  (rulings L3; §4.8 shows both). The freestanding i386 and powerpc rows build with `-fno-pic`""",
"""  armv7m, riscv32, i386 and powerpc freestanding). In ADR-0030 CS-34's words, shared (rulings L3, N2): the reference
  rows name their flags, `-fno-stack-protector` among them; on those rows the undefined-symbol set of every generated and
  runtime object is a subset of {`abort`} when hosted (`CANON_C_TRAP()` is `abort()`; an object with no trap has none)
  and empty when freestanding (`__builtin_trap()`), at `-O2` and `-Os`. A toolchain that enables the stack protector adds
  its own `__stack_chk_fail` and `__stack_chk_guard` to any function with a local array (the reader has several: the
  bitsets of CBR-07, the 512-level stack, `canon_bin_render`'s digit buffer): documented as the toolchain's, not ours.
  gcc on this machine enables `-fstack-protector-strong` by default, and §4.8's stub with a 4 KB local array shows
  `abort` and `__stack_chk_fail` under gcc's defaults, `abort` alone with `-fno-stack-protector`. The reference rows'
  flags are: hosted `-std=c99 -O2` and `-Os` with `-fno-stack-protector`; freestanding `-ffreestanding -nostdlibinc
  -fno-stack-protector`, and `-fno-pic` for i386 and powerpc. The freestanding i386 and powerpc rows build with `-fno-pic`""")
r("""  (`abort` alone on a hosted row, none on a freestanding one, rulings L3); a read""",
"""  (on the reference rows and flags of CBR-13, a subset of {`abort`} hosted and none freestanding, rulings L3, N2); a read""")
r("""lists `abort` alone on a hosted row and nothing on a freestanding one)""",
"""is a subset of {`abort`} on a hosted row and empty on a freestanding one, with the rows' flags, `-fno-stack-protector` included; 32-bit freestanding rows show no 64-bit division helper (`__udivdi3`, `__aeabi_uldivmod`); a new implicit helper after a compiler upgrade is a finding of this test, recorded per toolchain version)""")
r("""and leave no undefined symbol on the reference toolchains but `abort` in a hosted build (`CANON_C_TRAP()`, ADR-0030 CS-34).""",
"""and, on the reference rows with their flags (`-fno-stack-protector` among them), leave a subset of {`abort`} undefined in a hosted build (`CANON_C_TRAP()`, ADR-0030 CS-34) and nothing in a freestanding one; a toolchain that enables the stack protector adds its own `__stack_chk_fail` and `__stack_chk_guard`, which are the toolchain's; 64-bit numbers are rendered without 64-bit division.""")
# R4 CBR-09
r("""  the text's full length (so a caller can size a buffer), and calls no library function. A text argument points into""",
"""  the text's full length (so a caller can size a buffer), and calls no library function: a 64-bit number is rendered
  without 64-bit division (rulings N4; by repeated subtraction of powers of ten, or 32-bit halves), so no compiler
  helper (`__udivdi3`, `__aeabi_uldivmod`) is called on a 32-bit freestanding row. A text argument points into""")
r("""prints a negative code as Vector 9's `keyCode` and a coded ref's `unknownValue` need, and `INT64_MIN`;""",
"""prints a negative code as Vector 9's `keyCode` and a coded ref's `unknownValue` need, and `INT64_MIN` and `UINT64_MAX`, without 64-bit division (rulings N4: `nm -u` of the runtime object on the 32-bit freestanding rows names no `__udivdi3` or `__aeabi_uldivmod`);""")
# R6
r("""| `internal/diag/variant_test.go:56`, `render_test.go:45`, `builder_test.go:66`,""",
"""| `internal/diag/render_test.go:12` (`catalogueMessages = 732`) and `internal/diag/testdata/messages.txtar` | the catalogue's message count and every message rendered | **change at S2**, S2's standing practice (ADR-0028 §15.2: "followed by diaggen, the `render_test.go` count and `go test ./internal/diag -update`"): S2 raises the count by one and regenerates the golden, reading its diff (the new row only) |
| `internal/diag/variant_test.go:56`, `render_test.go:45`, `builder_test.go:66`,""")
r("""- **S2, diagnostics**: the `E8154` `scratch` row (rulings F6), §1.6's C-only sentence and `diaggen`.""",
"""- **S2, diagnostics**: the `E8154` `scratch` row (rulings F6), §1.6's C-only sentence, `diaggen`, the count in
  `internal/diag/render_test.go:12` and `go test ./internal/diag -update` for `testdata/messages.txtar` (§6.1).""")
r("""   types (CS-32), the name plan (CN-01 to CN-11), `gen/c`'s constants room, `testkit/cc`, `bench-c-mem` and `C_PATCH`.""",
"""   types (CS-32), the name plan (CN-01 to CN-11), `gen/c`'s constants room, `testkit/cc`, `bench-c-mem` and `C_PATCH`.
   §6.1's grep for the consumers of `E8154`'s variant list is re-run at the tag (the v0.5.0 run's new harnesses will
   list variants too), and a new consumer is granted to DIAG-CONLY or excludes the C-only list itself.""")
# R7
r("""  - **Append** (S2, with DIAG-CONLY): "The C helper also holds one C-only variant (`scratch`), which only a C reader
    meets." DIAG-CONLY parses its parenthesis as `reBinTSOnly` parses the five TypeScript-only variants.""",
"""  - **Replace** (S2, with DIAG-CONLY) "exactly the `E8154` variants whose arguments hold no `site`, except `noValue`,
    which only `canon decode` meets;" with "exactly the `E8154` variants whose arguments hold no `site`, except `noValue`,
    which only `canon decode` meets, and the C-only variant;", and **append**: "The C helper also holds one C-only
    variant (`scratch`), which only a C reader meets." DIAG-CONLY parses its parenthesis as `reBinTSOnly` parses the five
    TypeScript-only variants.""")
# R3 CBR-07 enum bullet
r("""  members detects repeats as integer keys do, 4 bytes per key in the scratch (rulings L5), so no term of the scratch
  depends on the enum's size rather than on the file.""",
"""  members detects repeats as integer keys do, 4 bytes per key in the scratch (rulings L5), so no term of the scratch
  depends on the enum's size rather than on the file. **Inside a recursive type**, an enum-keyed keyed list of any size
  does the same (rulings N3): BINARY.md §6.3 reads a keyed list's elements whole and then checks each key against the
  earlier ones, so a keyed list open at every level of the explicit stack would need one live bitset per level in the
  one validator frame; as integer keys, its keys sit in the scratch like any other, and the bound `4 × len + 512 × Lv`
  stands.""")
r("""other enum and `Bool` keys with a bitset on the stack;""",
"""other enum and `Bool` keys with a bitset on the stack, except an enum-keyed keyed list inside a recursive type, which uses the scratch as integer keys do;""")
r("""   validated over an explicit stack in that scratch, never by recursion; enum and Bool key sets of
   at most 512 members use a bitset on the stack.""",
"""   validated over an explicit stack in that scratch, never by recursion; enum and Bool key sets of
   at most 512 members use a bitset on the stack, but an enum-keyed keyed list inside a recursive
   type uses the scratch.""")
# R8
r("""detection for a map, keyed list or `table` field (CBR-08): enum and `Bool` keys use a bitset; `String`, integer and
literal-union keys (compared by wire text) take the scratch.""",
"""detection for a map, keyed list or `table` field (CBR-07, CBR-08): enum and `Bool` keys of at most 512 members use a
bitset on the stack, except an enum-keyed keyed list inside a recursive type (rulings N3); `String`, integer and
literal-union keys (compared by wire text), enum keys of more than 512 members (rulings L5) and those keyed lists take
the scratch, 4 bytes per key.""")
for a, b in R:
    n = s.count(a)
    if n != 1:
        print("COUNT", n, "for:", a[:90]); sys.exit(1)
    s = s.replace(a, b)
open(p, 'w').write(s)
print("ok", len(R))
