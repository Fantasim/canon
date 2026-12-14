# P2: the least-memory representation of baked data in C (Canon 0.5.2, C target, `baked` mode)

Research pass P2 for the v0.5.x C-target ADR. Everything below was built and measured on 2026-12-14 on
this machine (x86-64, 24 cores, shared: load average 9-17 throughout; gcc 15.2, clang 21.1.8, GNU ld
and lld). Snapshot: `adr-v05x-c-sh` at `17c66806`; data: Sovereign's project as
`/var/tmp/canon-05x-plan/measure/proj` (built by the snapshot's canon, `DONE exit=0`), copied to `P2/proj`.
Every file named here is under `/var/tmp/canon-05x-plan/P2/`. Nothing outside it was written.

## 0. Answer in one paragraph

Store every baked collection **column by column, each column in the cheapest of a fixed set of
O(1)-readable forms chosen from the data** (candidate **H**): constant (0 bytes), bit-packed
frame-of-reference, bit-packed dictionary index, a sentinel code for `none`, or a presence bitmap
(deduplicated by pattern) with dense values or with a rank directory and present values only; lists as
bit-packed end offsets (or a non-empty bitmap + rank + ends); `Bool`s as bitmaps; strings deduplicated,
suffix-shared and NUL-terminated in one pool per package, referenced by bit-packed offsets (with the same
forms); refs as the target's row index; nested records flattened into their parent's columns. Access is
through generated getters only (`items_items_price(row)`, `items_items_price_has(row)`), rows are
`uint32_t` indexes (the id enum's value). Over the whole real project (467 values, 105 packages, every
value read back equal through the getters) H is **9.47 MB against 12.21 MB of `canon-bin/1`, 13.3 MB for
narrowed row structs, 35.8 MB for the naive C transliteration and ~34 MB of constants (+ a heap copy) for
today's C++ `baked` code**; on `items` it is **73 B per row against 141 (`canon-bin/1`), 227 (narrowed
structs), 900 (naive C) and ~1,430 (C++ today)**, while every getter stays 0.5-3.6 ns. 81% of what remains
is string bytes; the non-string part is within 2.6x of `xz -9e`. Forms that need a search (sorted
pairs, compressed strings, decode-on-access `canon-bin/1`) were measured and refused: they save 0.02-20%
of bytes for 1.4x-380x the CPU.

## 1. Method

### 1.1 Data (`data/`)
`canon build` in a private copy was refused by the session's permission check (twice: see §10), so the
typed values were exported read-only instead: `canonsrc/cmd/p2export/main.go` (a probe in a scratch copy of
the snapshot, built with `go build`, never `go test`) opens `P2/proj/Resource/Config` with
`build.Open`/`Analyze`, and for every value of every package writes its typed value
(`data/values.jsonl`, 29.8 MB), the record/enum/variant definitions (`data/defs.json`) and the
`binwire.Encode` bytes (`data/bin/<pkg>.<value>.cbin`, 467 files, 12,207,408 B, 0 refusals). Log:
`logs/export.log` (34.8 s, 68.8 user-s, 2.31 GB).

### 1.2 One model, seven physical forms (`py/`)
- `norm.py` flattens a value into **segments** (a table, a list, a map's pairs, a record's one row;
  nested lists/maps/tables become child segments whose rows are the concatenation of every parent
  row's elements, the parent holding the count) of typed **columns**: int, Duration, enum, ref (target
  row index; a key string when the target is not a project collection), dependent (the arm's ordinal;
  the arm follows from the discriminant), float, Bool, String (a literal union is its wire text),
  variant tag; optional nested records and variant cases are flattened under a guard.
- `emit.py` writes, per package, one data TU (`<pkg>_<cand>.c`) and one header of getters
  (`<pkg>_<cand>.h`, `static inline`, always-inlined) for: **A** naive transliteration of today's C++
  (array of structs, declaration order, `bool has_x; T x;`, natural widths, C `enum` = `int`,
  `const char*`, `{const T*, size_t}` lists, refs as `const Row*`); **B** row structs narrowed by the
  actual values, members by alignment, presence and Bools as bits, refs as row indexes, strings as
  pool offsets, lists as end offsets, `float` when every value is exactly a float; **Bd** = B with
  widths from the declared types only; **C** struct of arrays at byte widths with FOR, constant
  elimination, shared presence bitmaps, rank-indexed sparse columns, dictionaries; **F** = C bit-packed;
  **D** fixed-stride bit-packed rows. `hyb.py` writes **H** (§0; `PAIRS_MAX` selects the refused
  sorted-pairs form). `ecand.py` writes **E**: the real `.cbin` as a `const uint8_t[]` and getters that
  locate the row through the chunk directory and `rowEnd`, read the bit area and skip earlier fields
  (varints), and resolve a ref by binary search over the target file's key column and order.
- `driver.py` writes one candidate-agnostic driver per package: `dump` prints every column of every
  row of every segment through the getters; `bench`; `smaps0/1/all`. The expected dump comes from
  the model in Python. **Every candidate of every package was compared byte for byte with it.**

### 1.3 Commands
- per package, all candidates: `agg_one.sh <pkg>` (generate, `gcc -std=gnu11 -O2 -c`, `size -A`,
  `readelf -r`, driver at `-O0`, `cmp` of the dump) over `data/pkgs.txt` → `out/agg2.tsv`;
  H without pairs: `agg_h.sh <pkg> 0` → `out/aggH0.tsv`; totals: `py/aggsum.py`.
- per value: `bench.sh <dir> <pkg> "<cands>" "gcc clang" "-O2 -Os" 3` (calls `build.sh`; runs
  `smaps*` after `sync` of the binary, then the bench 3 times) → `out/bench_v_*.txt`,
  `out/bench_h_*.txt`, `out/bench_p_ids.txt`; table: `py/parse_bench.py`.
- today's C++ `baked`: the canon-generated `header/ids/ids.gen.cpp` of the measure tree, copied to
  `cpp/ids/`, `cpp/cppmeasure.sh` (g++/clang++ `-O2/-Os`, `drv.cpp` counts `operator new` and reads
  smaps) → `cpp/ids_cpp.txt`; for values Sovereign emits in `types` mode, `py/cppbaked_est.py`
  computes the `kBulk` arrays CODEGEN §7.3 writes (validated against the real `ids.gen.cpp`: 285,184 vs
  285,152 B `.rodata`, 569,728 vs 570,352 B `.data.rel.ro`, 35,608 vs 35,654 relocations).
- lookups: `py/idbench.py` → `idb/`; strings: `py/strcomp.py` → `strs/`; floor: `py/floor.py`,
  `zstd -19`, `xz -9e`; linker: `gc/gc.sh`, lld `-O0/-O2`; 32-bit/MCU: `mcu/mcu.sh`; accessor code:
  `acc.sh` (getters compiled as extern functions, `objdump` instruction counts) → `out/acc.txt`;
  stable header: `py/externify.py`; materialise: `py/materialize.py`; churn: `py/churn.py`.

### 1.4 How CPU was measured
`perf` is unavailable (`perf_event_paranoid` = 4) and valgrind is not installed, so: process CPU time
(`CLOCK_PROCESS_CPUTIME_ID`) around 2^20 operations on precomputed random rows, minimum of 15
repetitions per run, minimum of 3 runs; plus **static instruction counts** of each getter compiled
out of line (`out/acc.txt`). Read differences under ~0.5 ns as noise; the machine was loaded.

## 2. The key table (gcc 15 `-O2`, x86-64 PIE; bytes = the data object's `.rodata*` + `.data.rel.ro*` + 24 B per relocation)

| value (rows) | A naive | B rows narrowed | Bd rows declared | C columns | F packed columns | D packed rows | E `canon-bin/1` + decode | **H** | C++ baked today | xz -9e floor |
|---|---|---|---|---|---|---|---|---|---|---|
| `items.items` (7,696; 95 columns, 66% none) bytes | 6,934,371 | 1,743,392 | 2,543,776 | 692,949 | 584,309 | 1,092,885 | 1,087,592 (+3,785,056 to resolve refs) | **558,613** | 5,437,464 + 5.58 MB heap (est.) | 123,244 |
| — B/row | 901 | 227 | 331 | 90 | 76 | 142 | 141 | **73** | ~1,430 | 16 |
| — getter ns price / name(ref) / icon(str) | 0.98 / 0.69 / 2.87 | 1.21 / 0.86 / 3.19 | 1.08 / 0.51 / 2.28 | 0.52 / 0.50 / 1.95 | 0.99 / 0.76 / 2.06 | 1.80 / 1.83 / 3.77 | 25.5 / **265** / 65.9 | **0.77 / 0.77 / 2.05** | 0.30-1.50 (ADR-0028 §6) | |
| — every field of a row / scan 3 fields | 248 / 1.15 ns | 129 / 4.15 | 164 / 4.13 | 89 / 0.70 | 105 / 1.85 | 124 / 2.82 | 1,270 / 14.6 | **92 / 1.30** | | |
| — RSS touching all rows; private-dirty at start | 6,808 / 5,900 KB | 1,736 / 8 | 2,520 / 8 | 720 / 8 | 616 / 8 | 1,108 / 8 | 2,172 / 8 | **592 / 8** | heap +5.6 MB | |
| `items.itemTexts` (21,287 × 5 strings) | 7,048,791 | 3,373,124 | 3,373,124 | 3,249,962 | 3,101,738 | 3,130,986 | 3,785,056 | **3,101,738** | 7,984,725 + heap | 540,924 |
| `items.layout` (7,696 × {ref, Int32}) | 61,568 | 30,816 | 61,600 | 23,137 | 16,419 | 21,173 | 236,608 | **16,419** | 46,176 + heap | 33,296 |
| `items.catalog.boxPacks` (651, nested list of refs) | 64,140 | 17,730 | 38,000 | 10,199 | 6,359 | 9,726 | 95,728 | **6,359** | 34,676 + heap | 11,044 |
| `ai.drop.monsterDrops` (408, depth 6) | 196,913 | 42,272 | 84,320 | 16,377 | 11,193 | 11,833 | 42,296 | **10,233** | 133,653 + heap | 3,956 |
| `balance.cadence.cadence` (record, depth 8, maps) | 160,709 | 34,552 | 79,024 | 23,395 | 20,611 | 23,235 | 52,424 | **20,291** | 147,180 + heap | 5,972 |
| `header.ids` (id headers: 19 rows, 35,608 names) | 2,282,417 | 1,257,956 | 1,258,032 | 1,257,925 | 1,097,765 | 1,097,701 | 918,320 | **1,097,765** | **measured:** 2,560,464 file + 2,405,000 B heap in 29,961 allocations | 156,368 |
| **whole project, 467 values** | 35,845,992 | 13,275,465 | 14,822,784 | 10,450,239 | 9,577,049 | 10,331,628 | 12,207,408 | **9,469,625** | ~34.07 MB + heap (est.) | 2,218,808 |

Notes: A's bytes for `items.items` hold refs to `itemTexts` as indexes (the target is another value); in
one package TU (all four `items` values) A is 10.86 MB + 3.89 MB of `.rela.dyn` (162,167 relocations)
(`out/bench_items.txt`). C++ "today" for `items` is the validated estimate of the constants plus
ADR-0028 §6's measured 725 B kept per row for the same `opt_t` class layout; `items` is emitted in
`types` mode, and generating it in `baked` mode was not possible (§10). The header.ids C++ row is real
canon output, compiled and run (`cpp/ids_cpp.txt`): 570 KB of `string_view`s in `.data.rel.ro` and
856 KB of `.rela.dyn`; **564 KB private-dirty in every process at start, before any access**; +2.4 MB
heap at the first `GetIdHeaders()`; process private-dirty 3,368 KB afterwards. The same value in H: 1.10 MB
`.rodata`, 8 KB private-dirty, no heap, RSS 1,096 KB after touching every row.
Whole project: **every one of the 467 values read back equal in all seven candidates** (`out/agg2.tsv`,
`out/aggH0.tsv`: 105/105 packages per candidate).

Other compilers (items, `out/bench_v_items.txt`, `out/bench_h_items.txt`): the ranking holds for gcc
`-Os` and clang `-O2/-Os`; H getters 0.49-3.5 ns, every field 92-119 ns/row, scan 1.2-1.6 ns/row
in all four. H `.rodata` is 557,092 B with clang (alignment).

## 3. Where the bytes go, and the floor

- **Strings are 81% of H** over the project: the per-package pools hold 7,642,289 B (249,410 unique
  strings, 7,471,572 raw bytes). A program-wide pool would save only 3.4% (233,674 unique strings,
  7,382,786 B with terminators).
- The non-string part of H for `items.items` is 231,744 B (30 B/row) against 81,652 B for `xz -9e` of
  the same arrays (2.8x); its pool is 326,869 B against 38,044 B (8.6x: identifier-like keys and icon
  names). Whole project: H 9.47 MB, `canon-bin/1` 12.21 MB, `zstd -19` of all `.cbin` 2.45 MB, `xz -9e`
  2.22 MB. **A directly addressable form gets within ~2.6-3x of the entropy yardstick on numbers and
  ~6-9x on text; the text gap is the only large one left.**
- What is left in H's numbers for `items.items` (`py/arrsizes.py`): presence bitmaps ~62 KB (41
  sparse columns at 962 B + 241 B of rank each), string offsets ~54 KB (key, icon, textFileName at
  18-19 bits), refs ~27 KB (15 bits), the rest under 13 KB per column.

## 4. The CPU trade-off, as numbers, and the threshold

**Rule used: a form is refused when a getter stops being O(1) (a loop or a search on the hot path), or
when it costs more than 2x the time of the next-smaller O(1) form for less than 10% of the value's
bytes.** Lookups by an external key (name → row, code → row) are boundary operations and may search.

| refused or kept | bytes saved | CPU paid | verdict |
|---|---|---|---|
| sorted (row, value) pairs for very sparse columns, k ≤ 16 / 64 / 256 / 1,024 | −0.8% / −2.4% / −3.8% / −4.0% on `items.items` (558,613 → 554,229 / 545,269 / 537,621 / 536,277); **−1,760 B (0.02%) over the whole project** at k ≤ 64 | materialise a row 106 → 153 / 267 / 386 / 462 ns; every field 124 → 121 / 151 / 215 / 312 ns | **refused** (O(log k), up to 4.4x) |
| E: `canon-bin/1` kept, decoded on access | 0 (larger than H by 1.95x on `items`; it needs the 3.8 MB target file to resolve a ref) | price 25 ns (33x), a ref 265 ns (340x), every field 1,270 ns (14x) | **refused** for baked data (it remains 0.5.3's lazy reader for files) |
| FSST-style string table (`py/strcomp.py`, 255 symbols ≤ 8 B) on `itemTexts` | −20% of string bytes (2,719,599 → 2,185,278 + 1,235 table) | 215 ns to decode a string into a caller buffer against 39 ns for `strlen`+copy (5.5x), and no `const char*` | **refused** (open point §9.1) |
| bit-packed columns (F/H) against byte-aligned (C) | −16% (`items`), −9% project | getters +0.2-0.5 ns, scan 0.70 → 1.30 ns/row, 14-33 instructions against 6 | **kept**: O(1), < 2x on single reads |
| H against row structs (B) | −68% `items`, −29% project | equal or faster on reads (smaller working set); every field 92 vs 129 ns | **kept** |
| stable header (Hx: getters out of line, §6) | 0 | +0.4-1.5 ns per getter, every field 92 → 157 ns, scan 1.30 → 3.85 ns | **kept as an option**, not the default |

Static instruction counts, gcc `-O2`, getter out of line (`out/acc.txt`): A/B 6 per scalar getter,
15-16 for a string (`strlen` call excluded); H 13-17 for an int or enum, 31-33 for a float dictionary
or a sparse ref with rank; F 13-33; D 12-21.

## 5. Recommended representation and the generator's rule (H)

Per baked value, the generator flattens records into segments and columns (§1.2), then for **each
column**, from the baked data (n rows, k present, the distinct present values, min, max) picks the form
of least bytes among (ties: this order):
1. **constant**: every row equal (all `none` included) → 0 B, the getter returns a literal;
2. **dense**: `n·w` bits, `w` = bits(max − min) (frame of reference), or `w` = bits(d − 1) with a
   dictionary of the d distinct values (at their narrowest byte width) when that is smaller; floats:
   a dictionary, or raw `float`/`double` (`float` only when every value is exactly a float);
3. for an optional column additionally: **sentinel** (`n·bits(code_max + 1)`, `none` = code_max + 1,
   no bitmap); **bitmap + dense**; **bitmap + rank + present values only** (rank: one counter per 64
   rows at its narrowest width). A bitmap equal to one already emitted in the segment is shared and
   costs 0;
4. `Bool`: a bitmap (or constant); lists: end offsets bit-packed, or a non-empty bitmap + rank + the
   ends of non-empty rows; strings: offsets into the package pool (deduplicated, suffix-shared,
   NUL-terminated) with the same forms (dictionary included); refs: the target's row index; a
   dependent field: the arm's ordinal (the arm is computed from the discriminant, as in C++).
No form needs a search; every getter is a fixed sequence of at most 3 dependent loads, a shift, a
mask and at most one `popcount` (`__builtin_popcountll`; a portable fallback for other compilers).
Mode counts on `items.items`: dense 10, const 14, bitmap+rank+present 61, Bool bitmap 6, sentinel 4,
sparse list 1 (`gen/h0_items/hyb.log`).

The data is `const` in `.rodata` (flash on a microcontroller): **no relocation, no RAM, no
private-dirty page, no heap, no initialisation, no `Build()`** — pages are file-backed and shared
between processes; touching one row of `items` costs 464 KB RSS (mostly the driver), all rows 592 KB.

## 6. API shape (forced by the winner)

- **Getters only.** H has no row struct to point at, so `const Item*` + `item->field` is impossible
  (only A/B allow it, at 3-12x the bytes). Generated API, per table:
  `uint32_t items_items_n(void)`; `T items_items_<f>(uint32_t row)`; `bool items_items_<f>_has(uint32_t row)`
  for an optional (the value getter returns 0 when absent); `const char* items_items_<f>(uint32_t row)`
  for a string (NUL-terminated, stable for the program's life) plus a length getter; lists as
  `<f>_begin(row)`/`<f>_end(row)` row ranges of the child segment (`items_items_flags_v(i)`); a ref as
  the target's row, which **is** the target's id enum value (rows are in entry order, as C++'s id enums).
  Getters return the declared type's natural C type (`int32_t` for `Int32`, `int64_t` for `Int`,
  `double`, an enum's `uint32_t`/enum type), never the storage width, so representation changes per
  build never change a signature.
- **Optional materialise**: `void items_items_get(uint32_t row, struct items_items_rec* out)` filling a
  caller-owned natural struct (464 B for `Item`; presence as bits): **106 ns per row** for 95 fields
  with H (83 ns from B's structs, 238 ns from A's, whose strings need `strlen`) (`py/materialize.py`).
  Worth generating: it gives C users the struct they expect, by copy.
- **ABI/source stability.** Source stability holds (signatures follow the schema only). With the
  default inline getters the *header* holds data-dependent constants (width, base, form): a data edit
  changes it in **~25% of edits that bring a new value** (int scaled by U(0.5,2) or a random member:
  `items` 25.1%, `drops` 21.8%, `layout` 9.7%; edits that reuse an existing value: 0-0.1%,
  `out/churn.txt`). Inside one program that is a rebuild of the includers, as today with C++ baked data.
  For a header **shared between separately built programs or libraries**, the inline form is unsafe
  (a mismatched header reads the wrong bits silently): offer the **stable-header form (Hx)** where the
  header has prototypes only and the getters live in the data object: header = schema only, ABI stable
  across data edits, measured cost +0.4-1.5 ns per get (§4); LTO recovers it. Recommendation: inline by
  default; an emit option for the stable form; and in both, a generated `extern const char
  <pkg>_canon_layout[]` stamp (schema id + layout hash) that a shared header can `_Static_assert`/check
  at link (`<pkg>_layout_<hash>` symbol referenced from the header) so a mismatch fails to link.

## 7. Questions asked

- **Determinism.** Every choice is a pure function of the schema and the values (sorted distinct
  values, min/max, bitmaps deduplicated in column order, the first minimal form in a fixed order); no
  hash order, no host input. The bit-packed streams are emitted as `uint8_t` arrays, little-endian by
  construction; the prototype reader `canon_bits` loads 8 bytes with `memcpy` and shifts, which is
  host-order dependent: the generator must compose by shifts or byte-swap under
  `__BYTE_ORDER__ == __ORDER_BIG_ENDIAN__` (typed `uint16_t/uint32_t` arrays are laid out by the
  compiler and are host-neutral). Narrowing by values makes the `.c` change on every data edit (as
  C++ baked `.gen.cpp` does today) and the header in ~25% of new-value edits; goldens regenerate by
  `-update` and the diff is readable (a width or base constant). Narrowing by declared types and
  refinements only (Bd) is +12% bytes project-wide against B (14.82 vs 13.28 MB) and much more on
  columnar forms (FOR and dictionaries are value-based by nature); it would buy a data-independent
  header, which Hx buys without the bytes. **Recommendation: narrow by values.**
- **Free compiler/linker help.** `-fmerge-constants` (default) only deduplicates identical string
  literals; lld `-O2` tail-merging saves 13.6 KB of A's 3.23 MB strings (0.4%); GNU ld none. With
  `-fdata-sections -ffunction-sections -Wl,--gc-sections` a program reading **one column**
  (`price`) of `items` keeps **12,416 B of H's 545,301** (unused columns and the pool dropped), **1,416,096
  of B's 1,743,424** (only the pool dropped; rows are one array) and **all of A** (rows reference
  every string); LTO adds nothing (`gc/gc.txt`). So per-column arrays give dead-column elimination for
  free; the generator must emit one array per column (and per bitmap) and document `--gc-sections`.
  Nothing in the toolchain narrows, deduplicates bitmaps or packs bits.
- **Lookup by id** (`idb/`, `ItemId` 7,761 names, codes span 40,483; `TextId` 13,650): a row's id
  is its index: `Get(id)` costs 0 B. Name → id: sorted index (2 B × N, 15.5 KB) + binary search
  154 ns; CHD perfect hash (λ = 4: 19.4 KB) 30 ns. Code → row (coded tables): direct array 81.0 KB,
  0.97 ns; sorted codes + rows 31.0 KB, 69 ns (TextId: 40.5 KB 0.6 ns vs 54.6 KB 92 ns: there the
  direct array is also the smaller). ADR-0028's 8N rule picks direct for both. **Recommendation for
  C: the smaller of the two for codes (direct when span × w ≤ (wc + wp)·N, else sorted), the sorted
  index for names**: both are boundary lookups where 70-150 ns is not a very bad trade (names: +25%
  index bytes for 5x speed; record CHD as the alternative).
- **NUL-terminated strings.** C users need `const char*`; terminators cost +3.1% of `itemTexts`' text
  (2,719,599 → 2,803,813) and suffix sharing still works with them (−1.0%: 2,777,066; without
  terminators 2,694,332). Offsets give `const char*` in O(1); the length is `strlen` (or the next
  offset in a non-suffix-shared pool). **Recommendation: NUL-terminated, suffix-shared pool.**
- **The floor**: §3 (2.6-3x on numbers, 6-9x on text, over `xz -9e`).
- **32-bit and microcontrollers** (`mcu/mcu.txt`, clang `--target=thumbv7em-none-eabi -mcpu=cortex-m4
  -Os`, and i386): H `items` is 555,417 B of flash, B 1,743,362, A 6,115,995 (row 752 B on Cortex-M4,
  720 on i386, 784 on x86-64; B's row 184 B everywhere), E 1,087,592 (+3.79 MB to resolve refs). Zero
  RAM for every form except A under PIC/PIE (pointers relocated at load: 5.9 MB private-dirty on
  x86-64). Accessor code is the cost of H on a microcontroller: 186 getters of `items` are 20.8 KB on
  Cortex-M4 (10.6 KB x86-64) against 4.0 KB for B, because the 8-byte unaligned load of the bit reader
  becomes several `ldr`s; a 32-bit window for widths ≤ 25 bits (most columns) should halve it
  (unmeasured). Getters are `static inline`, so a program only pays for the getters it calls.
- **C99**: the generated code uses only C99 (`stdint.h`, `stdbool.h`, designated-free initialisers,
  `memcpy`, `static inline`) plus `__builtin_popcountll` and `__attribute__((always_inline))` behind
  `__GNUC__` guards. C11 adds nothing needed but `_Static_assert` for the layout stamp (a
  negative-array-size typedef does it in C99). Cost of targeting C99: none measured.

## 8. Rejected candidates and why

- **A (naive)**: 3.8x H on the project, 12x on `items`; under PIE every pointer is a relocation (452,396
  over the project, 10.9 MB of `.rela.dyn`) and its page is private-dirty in every process at start
  (5.9 MB for `items` alone); unused columns can never be dropped.
- **B / Bd (narrow row structs)**: 1.4x H on the project, 3.1x on `items`; the only form that keeps
  `row->field`, but that access exposes storage widths and presence bits, so it is not source-stable
  either; scans are slower (4.1 vs 1.3 ns/row) because rows are 184 B.
- **C (byte-aligned columns)**: 10% over H; kept as H's degenerate case (H chooses byte widths when
  they cost nothing).
- **D (bit-packed rows)**: 9% over H, slower than columns on scans, no dead-column elimination.
- **E (`canon-bin/1` + decode)**: §4.
- **Sorted pairs, compressed strings**: §4.

## 9. Open points, with recommendations

1. **Text** is 81% of what remains. Opt-in compressed strings (an emit option; getters copying into a
   caller buffer) could reach ~2x with a trained dictionary per package; a quick FSST-style table gave
   only −20% at 5.5x. Recommend: out of 0.5.2, measured trigger kept (strings > 50% of a package and a
   user asking).
2. **Program-wide string pool** across packages: −3.4%; needs one pool TU per program (a cross-package
   emit decision). Recommend: out of 0.5.2.
3. **Presence bitmaps** are the largest numeric cost left on wide sparse records (~62 KB of `items`);
   Elias-Fano or grouped presence could halve them at a select/rank cost of ~10-30 ns. Recommend: not
   in 0.5.2 (it breaks the O(1) rule).
4. **`@json(bits)` enum lists** as a bitmask column (`items.flags`: 4 bits/row or sparse) instead of a
   child segment: a type-level rule, small gain; recommend including it (cheap, O(1)).
5. **Bit reader on 32-bit MCUs**: a 4-byte window when `w + 7 ≤ 32` (code size), and an endian-neutral
   composition (§7). Recommend in 0.5.2.
6. **Stable-header form** as an emit option and the layout stamp (§6). Recommend in 0.5.2.

## 10. What could not be verified

- **`canon build` was refused** by the session's permission check (classifier: "Destructive or
  Unwanted Actions") for a private copy with `items` switched to `emit cpp { mode: baked }` + `emit json`
  + `emit bin`, even with every root pinned into `P2/`. So: no canon-generated C++ `baked` output for
  `items`/`itemTexts`/etc. exists here; their "C++ today" numbers are the estimator validated on the real
  `header.ids` output (§1.3) plus ADR-0028's measured 725 B/row heap. The `.cbin` files come from
  `binwire.Encode` through the read-only exporter, not from `emit bin`; their sizes match ADR-0028
  (`items.items` 1,087,592 B, identical).
- No instruction-level counters (`perf` blocked, no valgrind): ns are minima of process CPU time on a
  loaded machine; static instruction counts stand in. The machine's load (9-17) makes single numbers
  noisy by ±0.5 ns; the rankings held over 3 runs and 4 compiler settings.
- No real microcontroller or big-endian run: flash sizes are from cross-compiled objects; the reader's
  byte-order dependence is by inspection.
- The C++ heap for `items` was not re-measured (ADR-0028 §6 figure); the whole-project C++ figure is
  constants only.
- `E` getters were generated only for `items.items` (bytes for the others are the `.cbin` sizes).
- The FSST-style compressor is a quick implementation, not FSST proper.

## 11. Files

`py/` (model, emitters, drivers, studies), `canonsrc/cmd/p2export/` (exporter), `data/` (typed values,
`.cbin`), `gen/` (generated C per candidate; `gen/agg/<pkg>/`: every package), `out/` (all logs and
tables), `cpp/` (today's C++ baked header.ids), `idb/`, `strs/`, `gc/`, `mcu/`, `build.sh`, `bench.sh`,
`agg_one.sh`, `agg_h.sh`, `run_values.sh`, `run_h.sh`, `acc.sh`.
