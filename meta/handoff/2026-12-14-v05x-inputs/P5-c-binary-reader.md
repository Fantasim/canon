# P5: the C reader of `canon-bin/1` (v0.5.3, `data` mode for a C target)

Research pass P5 for the v0.5.x ADR. Snapshot read: `main` at `17c66806`
(`.claude/worktrees/adr-v05x-c-sh`). Compiler: `/var/tmp/canon-05x-plan/bin/canon` (`canon-bin/1`, `canon-fp v2`).
Everything below is under `/var/tmp/canon-05x-plan/P5/`. Nothing in the repository or under `/home/louis/Desktop/Sovereign`
was written. (The repository's Write-tool hook refuses paths outside the repository, so files here were written
through the shell, as the brief's output directory requires.)

## 0. Outcome

**Recommendation: a lazy, zero-allocation C reader that validates the whole file at `open`, then reads rows on demand
from the caller's bytes.** The reader keeps only a 56-byte context per value. A read decodes the validated bytes
into a caller-owned struct whose strings point into the file. It cannot fail. Measured on the real files (7,696-row
`items`, 1.09 MB; text-heavy `itemTexts`, 3.79 MB):

- **Memory.** No heap for the reader.
  - **Reader state:** 56 B per value. The file's pages are its only other footprint. They stay clean and the kernel
    can reclaim them when the file is mmapped (`Private_Dirty` +4 KB; `Private_Clean` +4,776 KB for the two files).
    In ROM or flash they cost no RAM.
  - **C++ eager reader, same machine:** +5,400 KB private dirty for `items` (718 B per row) and +9,004 KB for
    `itemTexts`.
  - **Eager C array** (400 B structs plus a string arena): +3,512 KB for `items`.
- **CPU, as minima.**
  - **`open`:** 1.43 ms for `items` (validates every byte; the C++ eager `Open` takes 3.39 ms on the same bytes) and
    3.64 ms for `itemTexts` (C++ 8.51 ms).
  - **One row:** `find` 38-47 ns, then 24-27 ns to read all 90 fields of the row.
  - **Full walk:** 0.18-0.21 ms.
  - **The cost of laziness:** a loop that reads 3 fields of every row takes 177-201 µs, against 14.8 µs from an eager
    C array and 18.3 µs from C++. That is 12-13× slower, but in absolute terms 0.2 ms per full scan. A program with
    such a loop builds its own array with the same API in 0.19-0.21 ms, so it pays memory only where it chooses to.
- **The verdict is the reference's, unchanged.**
  - **Vectors:** all ten are read equal to `canon decode`. Of 8,000 vector mutants, 7,998 match `canon decode`'s
    verdict and text exactly. The other 2 crash `canon decode` (a binwire bug, §11 item 1).
  - **Real-file mutants:** 9,800 mutants of the real files give the same verdict, text, offset and values as
    canon's generated C++ reader. That reader is verified against `binwire`.
  - **Clean runs:** ASan+UBSan reports none, libFuzzer finds no crash in 15.7 M executions, and TSan is clean.
- **Rejected:** lazy *validation* (per chunk), an eager decode into packed structs, a row cache, a per-row offset index,
  and per-field getters. Each has its number in §5.

## 1. Inputs and how they were obtained

- **Real `.cbin` files.** The project tree was copied to `P5/proj/` (838 MB: `cp -a` of
  `measure/proj/{Resource,Source,services}`), and emit lines were added in the copy only:
  - `items/emit.canon`: `emit bin { out: "@resource/P5bin/items/", values: [items, itemTexts, itemDefaults] }` and
    `emit cpp { out: "@resource/P5cpp/items/", namespace: "p5::items", mode: data, values: [...] }`;
  - `progression/emit.canon`: `emit bin { ..., values: [cardTitles, cardTitleItems] }` and an `emit cpp` data emit
    for `cardTitles`.

  Build: `nice -n 19 systemd-run --user --scope -p MemoryMax=4G canon build items progression` (15.7 s,
  24-25 user-s, 1.9 GB; logs `build1.log`, `build2.log`). Every file decodes with `canon decode` (exit 0;
  `decode_*.json`).

  | File | Bytes | Kind | What it covers | SHA-256 (prefix) |
  |---|---|---|---|---|
  | `items/items.cbin` | 1,087,592 | 3, 7,696 rows, 31 chunks, head 252,520 | the big table: `Item`, 90 fields (81 optional), 3 dependent values, a bits list, a nested record, refs | `b21c6222` |
  | `items/itemTexts.cbin` | 3,785,056 | 3, 21,287 rows | text-heavy (`GameText`: 5 strings) | `ed8246a6` |
  | `items/itemDefaults.cbin` | 144 | 0 | a small record value (an `Item`) | `23253a82` |
  | `progression/cardTitles.cbin` | 344 | 3, coded (`@stable code`) | a real coded table | `a4183522` |
  | `progression/cardTitleItems.cbin` | 104 | 1 | real coded refs (`title: ref cardTitles`) | `be4c2395` |

  The data-mode C++ reader that `canon` generates for the same values is in `proj/Resource/P5cpp/`. It is the CPU
  baseline and the differential oracle.
- **Vectors.** `internal/binwire/testdata/vectors` was copied to `P5/vectors/`. All ten files match BINARY.md §11's
  SHA-256s, and `canon decode` takes 0.01 s each there.
- **The prototype's per-type code is generated, not hand-typed.** `c/extract.py` parses canon's generated C++ reader
  (`items.gen.cpp`, `progression.gen.cpp`) into field tables (`items_schema.json`, `prog_schema.json`). These hold the
  exact read order, bits, ranges, refinements with their sites and bounds, refs, dependent arms and `absentBit` pairs.
  `c/gen_c.py` then writes the C from them (`items_c.{h,c}`, `prog_c.{h,c}`). A real `gen/c` would take the same facts
  from `binwire.Plan`/`PlanOf` and `SiteOf`. The vector readers (`c/vec_c.c`) are hand-written in the same style.

## 2. The prototype (`P5/c/`)

| File | Lines | Role |
|---|---|---|
| `canon_bin.h`, `canon_bin.c` | 231 + 560 | **generic runtime** in C11, using only `stdint.h`, `stddef.h`, `stdbool.h` and `string.h`. It covers: byte composition (`cb_le16/32/64`); CRC-32C, slicing-by-8 or `-DCB_CRC_SMALL` with 64 B of tables; UTF-8 and the identifier form; the refusal struct and a renderer into a caller buffer; the validation cursor (`cb_uvarint`, `cb_int`, `cb_uint`, `cb_ordinal`, `cb_count`, `cb_bits`, `cb_byte01`, `cb_f64/f32`, `cb_str_read`, `cb_coded_ref`, `cb_enter/leave`); the head (`cb_read_head`: §6.1 steps 1-14); the chunk (`cb_read_chunk`: §6.2 steps 1-3); access (`cb_row_at`, `cb_find_str/int`); and unchecked decoders over validated bytes (`cb_u_*`). It is a translation of the generated C++ `canon_runtime_bin.h`, with one change: the order section's permutation check uses no memory (below). |
| `canon_bin_text.inc` | 52 | the `E8154` templates without a site, generated from the C++ runtime's `text` namespace (same bytes) |
| `canon_bin_crc.inc`, `gen_crc.py` | | slicing-by-8 tables as literals (8 KB) |
| `extract.py`, `gen_c.py` | 264 + 379 | the field-table extractor and the C generator described in §1 |
| `items_c.{h,c}` (generated) | 2,762 | validators `v_Item`, `v_GameText` and `v_BlinkTarget`, straight-line in §6.3 order; materializers `m_*` and `items_<T>_read`; the per-field getters, the seek tables and the offset index that were measured and rejected; `items_{items,itemDefaults,itemTexts}_open`. Item's arm-mismatch text uses the 136 `ItemKind3` names. |
| `prog_c.{h,c}` (generated), `progdrv.c` | | `cardTitles` (coded table with `codeField`) and a hand-written `cardTitleItems` (coded refs, kind 1) |
| `vec_c.c` | 506 | the ten vectors, with a JSON dump in `canon decode`'s shape. It covers scalars, optionals, `[String?]` presence bits, a bits list, variants, a table with refs and a lookup, two chunks, a map, a literal union, a nested table with duplicate-key detection, the `$fns` block (domains, `domainOrder`, `domain`, `cells`), coded tables and coded refs. |
| `drv.c`, `mt.c`, `embed.c`, `embed_data.c`, `crcbench.c`, `fuzz_items.c`, `mut.{c,h}`, `mkmut.c` | | drivers, benches, memory phases, TSan, the ROM case, the mutator (after ADR-0028 §9.6) and the libFuzzer targets |
| `../cpp/cppdrv.cpp`, `../cpp/tonames.cpp` | | the C++ baseline driver over canon's generated `items.gen.cpp` |

**The order section checks its permutation with no memory.** The reference keeps a bitset of seen rows (`R/8` bytes)
and refuses with `order` on a repeated row. The C reader needs no such memory:

- Along the order, keys must increase strictly.
- So a row can repeat only where the key comparison with the previous entry is ≥ 0, which is the failure path.
- On that path only, the reader binary-searches the row's key among the entries before it (already sorted strictly)
  and asks whether the entry found is that same row. If it is, the refusal is `order`; if not, `keyTwice` or `keySort`.
- This takes O(log R) extra work, only on refusal, and reports the same first failure. The real-file mutants hit
  `order` 109 times and `keyTwice` and `keySort` 604 times with 0 differences.

## 3. Correctness (commands and counts)

| Check | Command | Result |
|---|---|---|
| The real files open; values equal the C++ reader's | `c/drv verify …`; `c/drv dump` against `cpp/cppdrv dump` (`c_dump.txt`, `cpp_dump.txt`) | all 7,696 `items` rows **identical** in stackMax, price, kind3, name, icon and lifetime. Every row of `items` (7,696) and `itemTexts` (21,287) ends exactly at its `rowEnd` when materialized. The 90 getters, the indexed getters and the materializer agree on every row (`VERIFY mismatches=0`). |
| Real coded data | `c/progdrv cardTitles.cbin cardTitleItems.cbin` (`prog_real.txt`) | codes, keys, icons and authorities equal `canon decode`'s; the 3 coded refs resolve to staff_guardian, contributor and designer, as decode says |
| Ten vectors | `c/vecdrv <v> <file>` against `canon decode`, as parsed JSON | **10/10 equal** |
| Vector mutants against `canon decode` (binwire), C under ASan+UBSan | `vec_fuzz.sh 800`, then `compare_vec.py` (`vec_fuzz_final.txt`) | 8,000 mutants. **7,998 agree** with full texts and offsets: 311 accepted with equal values; 217 where decode gives `noValue` and the reader gives `schema` (decode picks the value by identifier, §6.1 step 7, so this differs by rule). The **2 others** (`flow.statuses` seeds 309 and 448) make **`canon decode` exit 3 with an internal error** (§11 item 1), where C refuses with `rowLength`. 43 `E8154` variants occur, and 0 sanitizer reports. |
| Real-file mutants against canon's generated C++ eager reader | `fuzz_run.sh` (`fuzz/summary.txt`): C built with clang `-fsanitize=address,undefined -fno-sanitize-recover=all`; the same deterministic mutants (`mut.c`, CRCs resealed in 19 of 20) go through both readers; accepted files are compared by an FNV digest of every row's id and 6 fields (`itemTexts`: all 5 strings) | **9,800 mutants** (`items` 3,000, `itemDefaults` 6,000, `itemTexts` 800): **0 differences** in verdict or full text, offsets included. 699 accepted, all with equal digests, and every accepted file read through every getter. 36 `E8154` variants (`classify.py`). **0 sanitizer reports.** |
| A sample against `canon decode` itself | `xcheck.sh` (44 real mutants, decode restricted to `items`, about 8 s each; `xcheck.txt`) | 27 identical, 8 of them accepted. 12 `noValue`/`schema`, which differ by rule. **5 differ by held set**, all at the same offset: in 4, C says `noEntry` (as the generated C++ snapshot code does for this ref) where decode says `unknownValue` (§11 item 2); in 1, decode holds `itemTexts` when reading `itemDefaults` and the standalone reader holds nothing. |
| libFuzzer (clang 21, ASan+UBSan; CRCs resealed for half the inputs; accepted inputs read through every accessor) | `fuzz_items -max_total_time=180`; `fuzz_vec -max_total_time=180` (`fuzz/libfuzzer_*.log`) | **13,987,609 runs** (Item reader, 969 edges) and **1,714,848 runs** (10 vector readers): **no crash, no report** |
| Threads | `mt_tsan` (clang `-fsanitize=thread`, 8 threads × 20,000 find+read on one context; `tsan.txt`) | clean. A race planted in the first harness (a shared `sink`) was reported, so TSan was live. |
| Byte order, alignment, 32-bit | `clang --target={i386-linux,powerpc-linux,armv7m-none-eabi,riscv32-unknown-elf} -ffreestanding -Wall -Wextra -Wpedantic -Werror` | compiles clean. **Not run** on a big-endian or 32-bit host: no qemu and no multilib here. Every multi-byte read is `cb_le*` shifts; floats are `memcpy` of a composed integer (§6.6); there is no wide load from the file. UBSan's alignment check was on for every ASan run. |

## 4. Measurements

Machine: shared, load average 15-20 on 24 cores while the release run went on. CPU is thread CPU time
(`CLOCK_THREAD_CPUTIME_ID`), the minimum of 41 reps per run, then the minimum over 5 runs (`bench_all.sh`,
`bench_final.txt`). `perf` is not usable here (`perf_event_paranoid` = 4), so instructions were not counted. gcc 15
`-O2`, with the runtime and generated code in two TUs ("gcc"), in one TU ("1tu"), or clang 21 one TU ("clang").

### 4.1 CPU (`items` unless noted)

| Operation | C lazy (gcc / 1tu / clang) | C eager array (built from the lazy reader) | C++ generated eager reader |
|---|---|---|---|
| open: head + every chunk, every check | **1.43** / 1.68 / 1.64 ms | open + build = 1.43 + 0.19-0.21 ms | **3.39 ms** (`Items::Open`) |
| open `itemTexts` | **3.64** / 4.43 / 4.25 ms | | 8.51 ms |
| open `items` with `name` and `description` refs checked in `itemTexts` (snapshot) | 2.99 / 3.28 / 3.42 ms | | not measured |
| head only (§6.1) `items` / `itemTexts` | 0.25 / 0.55 ms | | (ADR-0028 §6: 0.73 ms then) |
| CRC-32C of all of `items` (slicing-by-8) | 0.46 ms (2.4 GB/s); nibble-table option 5.65 ms (193 MB/s) | | |
| cold, single shot, new process: open | 2.29 ms (median 2.38) | | 6.06 ms (median 6.28) |
| cold: find + read the first row | 2.8 µs | | 3.3 µs (find + one field) |
| find(key), warm | 38-47 ns | | 42 ns |
| `row_at(i)` | 1.8-2.3 ns | | |
| read all 90 fields of a row (materialize into a 400 B struct) | **24-27 ns** | 1.2 ns per field read | |
| one field by a re-scanning getter: field 3 / 10 / 24 / 84 (last) | 7.4-8.2 / 21-22 / 5.4-5.6 / 136-147 ns | 1.2 ns | |
| every field of a row through 90 re-scanning getters | 1.30-1.43 µs | | |
| per-row offset index (85 `uint16`, table-driven) | 164-188 ns | | |
| scan all rows, 3 fields (price, kind3, name) | getters 295-307 µs; materialize **177-201 µs** | **14.8 µs** | **18.3 µs** |
| full walk, every field | **185-210 µs** | 28-33 µs | |
| hybrid: 64-row direct-mapped cache, skewed lookups | 32-38 ns per access, against 31 ns for a plain lazy getter | | |
| `itemTexts`: field 0 / field 4 getter | 3.4-3.7 / 5.2-9.9 ns | | |

### 4.2 Memory (`/proc/self/smaps_rollup`, KB; `mem_c.txt`, `mem_cpp.txt`, `lazyval.txt`, `embed.txt`)

| Design | After open | After one lookup | After every field of every row | Reader's own heap |
|---|---|---|---|---|
| C lazy, file mmapped (both files) | Private_Dirty +4; Private_Clean +4,776 (the files' clean pages, reclaimable) | +4 | +8 | **0 B**; context 56 B per value |
| C lazy, file read into the caller's heap | Private_Dirty +4,768 (the file bytes) | same | same | 0 B |
| C lazy, file linked as a `const` array (ROM case, `embed`) | Private_Dirty +4; the 1,087,592 B array stays clean `.rodata` (Private_Clean +880) | same | | **RAM: 56 B** (`sizeof(items_items)`), plus stack |
| Rejected: lazy *validation* (head at open, one chunk at first touch; mmap) | file pages touched +340 (head plus readahead) | +436 (one chunk checked: 50-70 µs) | as whole validation | 0 B |
| C eager array (`items` only, after unmapping the file) | +3,512 Private_Dirty: array 3,078,400 B (400 B × 7,696) + string arena 511,931 B | | | 466 B per row |
| C++ generated eager (`Items::Open`, `ItemTexts::Open`) | `items` +5,400 (718 B per row; ADR-0028: 725); `itemTexts` +9,004 | | | |

**Stack** (gcc `-fstack-usage`, `-O2`):
- `v_Item` takes 1,808 B, `items_items_open` 320 B and `cb_read_head` 224 B, so `open` peaks near 2.4 KB.
- `items_Item_read` takes 8 B, plus the 400 B struct the caller supplies.

### 4.3 Code size (`size -A`, `sz/`; x86-64 gcc 15; Cortex-M4 thumb clang 21 freestanding)

| Part | x86 `-O2` | x86 `-Os` | M4 `-O2` | M4 `-Os` |
|---|---|---|---|---|
| runtime `.text` (slicing-by-8 / small CRC) | 12.2 / 12.2 KB | 9.7 / 9.5 KB | 13.1 / 12.3 KB | 7.9 / 7.7 KB |
| runtime `.rodata` (CRC tables + 4.6 KB of templates) | 13.3 / 5.2 KB | 13.1 / 5.0 KB | 13.3 / 5.2 KB | 13.3 / 5.2 KB |
| per type, validate + open (Item + GameText + BlinkTarget, 3 values) | 15.8 KB | 12.8 KB | 10.7 KB | 10.5 KB |
| per type, materialize | 10.0 KB | 2.3 KB | 25.9 KB | 7.9 KB |
| per type, 90 re-scanning getters (rejected) | 13.3 KB | 9.6 KB | 30.9 KB | 11.6 KB |
| per type, 90 indexed getters plus index (rejected) | 10.6 KB | 8.8 KB | 24.8 KB | 9.7 KB |
| **recommended surface** (validate + open + materialize) | **25.8 KB** | **15.1 KB** | 36.6 KB | **18.4 KB** |
| C++ `items.gen.o` (same values) | 81.6 KB | 44.7 KB | | |

### 4.4 Against ADR-0028 §2

- **ADR-0028 §2 (another day):**
  - C++ open plus every field took 2.0 ms and kept 725 B per row.
  - Go took 3.1 ms and kept 566 B per row.
- **Measured today on this machine:**
  - The real generated C++ `Items::Open` takes 3.39 ms (min) and keeps 718 B per row.
  - The C reader takes 1.43 ms for open, plus 0.19-0.21 ms for a full walk.
  - The C reader keeps 0 B per row.

## 5. Candidates and the decision

**Threshold applied.** Memory wins unless the less-memory design fails one of three tests, chosen before reading the
results and taken from the paths Louis's data takes:

1. **Boot:** open plus one row must cost at most 1.5× the eager alternative's open plus one row.
2. **One row:** reading one row must stay under 1 µs.
3. **Full read:** reading everything once must cost no more than validating it, so a full walk must be ≤ open.

A slower hot loop is not "a very bad trade-off" by itself when the API lets that one caller buy the eager form (a loop
over `<v>_get`) and pay memory only where it chooses.

| Candidate | Reader memory for `items` | Boot (open + 1 row) | One row | Full walk | Verdict = reference | Outcome |
|---|---|---|---|---|---|---|
| **1a. Lazy, validated whole at open, materialize a row into a caller struct** | **56 B**; file clean or ROM | **1.43 ms** (0.88× the C eager path, 0.42× C++) | **24-27 ns** | **0.19-0.21 ms**, below open | **yes**: whole file, §6 order; binwire Strict with its held set | **chosen** |
| 1b. Same, with per-field re-scanning getters | 56 B | same | 7-22 ns for early fields, 136-147 ns for the last; every field 1.3-1.4 µs | 0.30 ms for 3 fields by getters | yes | rejected as the main path: slower than materialize past about field 10, and +9.6-13.3 KB per 90-field type. Kept as an option (§11 item 6). |
| 1c. Same, with a per-row offset index on the stack (85 `uint16`) | 56 B + 170 B of stack | | 164-188 ns to build, then O(1) | | yes | rejected: building it costs 6-7× a materialize |
| 1d. Lazy *validation*: head at open, each chunk at first touch | 56 B + C/8 B of mutable "checked" bits | 0.25 ms + 50-70 µs per chunk | | | **no**: a file whose untouched chunk is bad is accepted; failures come in touch order | rejected (§7) |
| 2. Eager decode into a compact struct array (caller buffer) | 3.59 MB private: 466 B per row, 3.3× the file; even fully packed fixed-width rows (about 260 B) would exceed the 1.09 MB file | 1.63 ms | 1.2 ns per field | 0.03 ms | yes | rejected: memory. Any fixed-width row is larger than the varint file it came from. Available to callers as a loop over 1a. |
| 3. Hybrid: lazy plus a K-row cache in caller memory | 56 B + K × 400 B | | 32-38 ns per access against 31 ns without the cache | | yes | rejected: no gain (a materialize already costs about as much as a cache probe), and it adds mutable shared state |
| C++ eager (reference point) | 5.4 MB | 3.39 ms | | | yes | |

The 12-13× hot-loop slowdown of 1a against an array (177-201 µs against 14.8 µs per full 3-field scan) is the price,
stated plainly. It applies only to code that re-reads every row repeatedly, and that code fixes it locally.

## 6. The validation schedule (BINARY.md §6), recommended design

**At `<v>_open(bytes, len)`**, in this order, stopping at the first failure (the same order and texts as
`canon_runtime_bin.h`, which ADR-0028 §9 verifies against `binwire.Verdict`):

1. **§6.1 steps 1-14.**
   - **Steps 1-6:**
     1. `len` at most 2^30, checked as `uint64` before any byte is read (`length`);
     2. `len` at least 32 and the magic present (`notData`);
     3. the version (`version`);
     4. `len` a multiple of 8 (`length`);
     5. `H` (`headSize`);
     6. the head CRC and the zero word (`headChecksum`).
   - **Step 7:** `L`, then the identifier's form, then the identifier byte for byte against the one compiled in
     (`schemaLength`, `schemaForm`, `schema`).
   - **Steps 8-11:** the kind (`kind`), then the flags and the reserved bytes (`flags`, `reserved`). Data mode
     expects flags 0, because data mode refuses package functions (E8013), so a flags-1 file is `flags`. Then `R`
     (`rowCount`) and the schema's padding (`padding`).
   - **Step 12, section by section:** each fits before its content is read (`section`), then:
     - the directory (`chunkEnd`, `trailing`);
     - the key column (`keyEnd`, `keyText`, `keyRange`, `keyCode`, padding);
     - the order (`order`, `keyTwice`, `keySort`, padding; memoryless, §2);
     - a coded table's member count (`noRow`);
     - the retired bits (`bitSet`, padding);
     - `$fns`, which data mode never has.
   - **Step 13:** the head's end (`headEnd`).
   - **Step 14:** `R` within the value's count refinement (`elementCount`).
2. **§6.2, for every chunk in ascending order:**
   - its CRC (`chunkChecksum`);
   - its row ends (`rowEnd`);
   - its length, then its padding (`chunkLength`, `padding`);
   - then every row by §6.3, decoded into nothing (no allocation). Each item gets bytes, then form, then range. A
     record's bit area is checked whole first (`truncated`, `bitSet`, `absentBit`). Refinements come right after their
     value (`value`, `byteLength`, `elementCount`). After the record come the dependent tags (`armMismatch`). Coded refs
     give `intRange` then `unknownValue`. Refs into the file's own key column give `noEntry`. Counts are checked
     against the bytes left (`count`), and depth is checked (`depth`).
   - Then `rowLength`, and the `keyField` or `codeField` check.
3. **Snapshot only (R7), `<pkg>_snapshot_open`:**
   - every file's head first, in declaration order;
   - then every file's rows, a ref into another file of the snapshot being checked against that file's key column
     when it is read (`noEntry`).

   A standalone `<v>_open` holds no other file, so it checks no such ref, exactly like C++ `Items::Open`.

**At find, row access and field reads:** nothing is checked. The bytes were checked at open. The unchecked decoders
(`cb_u_*`) do no bound test, which is safe only because open validated every row whole. libFuzzer and 699 accepted
mutants exercise exactly this path under ASan.

**What the open touches:** every byte of the file, through the CRCs and the row decode. So RSS equals the file's size
after open, but only as clean file-backed pages when mmapped (reclaimable and re-faulted on demand), or no RAM at all
in ROM. The reader dirties nothing.

## 7. Lazy validation and the one-verdict rule (ruled)

- **What a lazy reader could defer.**
  - **Only to the chunk's first touch:** §6.2 and §6.3 for a chunk, and `find` needs the head anyway. It can defer
    nothing finer, because §6.4 forbids returning any row of a chunk before the whole chunk is read.
  - **What it would gain:** open at 0.25 ms instead of 1.43 ms, and 436 KB of the file's clean pages touched instead
    of 1,062 KB. That gain exists only for an mmapped file. A file read into memory or held in ROM gains nothing.
- **What it would break.**
  - **Verdicts:**
    - It accepts files the reference refuses (a bad chunk never touched).
    - It reports failures in touch order, not in file order.
    - So ADR-0028 §9's "one verdict in four readers" would hold only with an extra full pass.
  - **Reads:**
    - Every row access needs an error channel, because a chunk can fail at first touch, against R3's "a getter never
      fails".
    - The checked-chunk bits are mutable shared state, so a shared context needs atomics or a lock.
- **Ruling:** the C reader validates the whole file at open; it is a "whole" reader in §6.4's sense. Its verdict
  equals `binwire.Verdict` (Strict) with its held set, by construction, with nothing optional. **No `canon_verify` is
  needed**, and none is offered. If lazy validation is ever wanted (huge files on a server that maps them),
  it should be a separate `open_lazy` plus a mandatory `verify` for the verdict, with TypeScript's per-chunk rule.
  It is recorded as an alternative, not built.

## 8. Recommended API (prefix-agnostic; `<p>` the package prefix, `<v>` a value, `<T>` a record)

```c
/* runtime: canon_bin.h (one copy per program, stamped like the C++ runtime) */
typedef struct cb_err { uint8_t code; uint8_t nargs; uint32_t offset; const char *tmpl; cb_arg args[3]; } cb_err;
size_t cb_render(const cb_err *e, const char *file, char *buf, size_t cap);   /* exact E8154 text, no allocation */
typedef struct cb_str { const char *p; uint32_t n; } cb_str;                   /* into the caller's bytes; not NUL-terminated */
typedef struct cb_row { const uint8_t *p; uint32_t n; } cb_row;

/* per data-mode value (kinds 0, 2, 3) */
typedef struct <p>_<v> { cb_file f; } <p>_<v>;                                /* 56 B on LP64, 44 B on ILP32 */
bool     <p>_<v>_open(<p>_<v> *v, const uint8_t *bytes, size_t len, cb_err *err);   /* validates all; false + err */
uint32_t <p>_<v>_len(const <p>_<v> *v);
bool     <p>_<v>_find(const <p>_<v> *v, const char *key, size_t len, uint32_t *row); /* String keys */
bool     <p>_<v>_find_code(const <p>_<v> *v, int64_t code, uint32_t *row);          /* coded / integer keys */
cb_str   <p>_<v>_key(const <p>_<v> *v, uint32_t row);         /* or <p>_<Id> for a coded table */
bool     <p>_<v>_retired(const <p>_<v> *v, uint32_t row);
void     <p>_<v>_get(const <p>_<v> *v, uint32_t row, <p>_<T> *out);  /* materialize; cannot fail */
void     <p>_<v>_value(const <p>_<v> *v, <p>_<T> *out);              /* kind 0 */
/* a package's values together (R7): heads first, then rows, cross-file refs checked */
bool     <p>_snapshot_open(<p>_snapshot *s, const <p>_snapshot_bytes *in, cb_err *err);
```

**`<p>_<T>`, the materialized row:**
- **Fields:** ordered by alignment. Scalars are narrowed to their declared width; an enum is its ordinal in the
  smallest unsigned type; a `Duration` is `int64` ms; a `String` is a `cb_str`.
- **Presence and Bools:** `uint8_t bits[]` is the row's bit area, read through generated
  `<p>_<T>_has_<f>(const <p>_<T>*)` and Bool macros. One source of truth: the file's bits.
- **Variants and dependent values:** an ordinal (or arm) plus a union.
- **Bits lists:** a mask.
- **Nested lists, maps and nested tables:** a `{ptr, count}` view with a generated iterator, because the reader never
  allocates.
- **Refs:** stay keys or codes; `<p>_<v>_find` resolves them in O(log R).

**What C does differently from C++ (R3, R5 and DECISIONS 401):**
- **It keeps the caller's bytes (R5):** the caller must keep them alive and unchanged while the context lives, as
  TypeScript does.
- **Rows have no address:** a row index, or a `cb_row` into the bytes, is stable for the bytes' lifetime.
- **Rows are copies:** a materialized struct is a copy of the row, not the row itself.

## 9. Further rules

- **Errors.**
  - **Values:** every function returns `bool` and takes the caller's `cb_err`. There is no `errno`, no global and no
    abort.
  - **Text:** `code` names the `E8154` variant (a C enum), and `offset` is §6's offset. The arguments are numbers or
    text; text points into the bytes or at static strings, so the caller renders while the bytes live.
    `cb_render` writes the exact text of `canon decode`/C++/Go, with `{file}` the label the caller passes
    (`<value>.cbin` by convention for bytes).
  - **Embedded:** a build can drop the templates (`-DCB_NO_TEXT`, a proposed build switch) and keep code + offset,
    which saves about 4.6 KB of rodata.
  - **API misuse** (scratch too small, §9 Duplicate keys) is a separate return, never an `E8154`.
- **Endianness and alignment.**
  - Every integer is composed byte by byte (`cb_le*`). A float is `memcpy` of the composed integer into the
    `double`/`float` (§6.6).
  - There is no pointer cast on file bytes, no wide load and no host-order fast path.
  - The runtime compiles `-Werror`-clean for powerpc (big-endian) and armv7m (strict alignment) but was not run there.
- **`size_t` and 32-bit.**
  - The length is compared as `uint64_t` with 2^30 before anything else.
  - Offsets are `uint32_t` (every one is below 2^30, so the sum of two fits). Head arithmetic is in `uint64_t`.
  - Counts are checked against the bytes left before use, and nothing is ever sized by a count, since the reader does
    not allocate.
  - `cb_file` is 44 B on ILP32.
- **Limits (§7).** Depth is counted per cursor (`cb_enter`), the 16,777,215 count limit is enforced, and lookups are
  capped at 8,192 cells (`cells`). The `n × S` allocation bound holds trivially, because the reader allocates 0 B. The
  driver's alloc mode would assert 0 with a malloc interposer (§12, C-BINDRIVE).
- **Duplicate keys (O(n log n), no hash) against "no allocation".** §7 requires duplicate keys in a nested map, a
  nested table or a keyed-list field to be found in O(n log n), and that needs O(n) memory.
  - **Rule:**
    - Enum- and Bool-keyed maps use a bitset on the stack (⌈members/8⌉ B).
    - A value whose type holds a String- or integer-keyed nested collection takes caller scratch in its `open`
      (`uint32_t *scratch, uint32_t cap`). Scratch needs 4 B per key of the largest such collection;
      4 × (the largest row's length) is always enough.
    - The prototype (`vec_c.c`, V6) heapsorts key offsets with ties broken by position. On a key that fails to read,
      it first reports an earlier repeat. It agrees with `canon decode` on all 800 V6 mutants.
  - **Scope:** `Item` and `GameText` have no such collection, so they need no scratch. The generator decides
    statically which values take the scratch argument.
- **Schema evolution.**
  - The identifier is compiled into the reader. Any shape change changes `$schema`, and open refuses it with `schema`
    (both identifiers in the text, CB_SCHEMA).
  - There is no compatibility mode: rebuild the data or the reader.
  - A new format version gives `version`.
- **Thread safety.**
  - The context is immutable after `open`, every read takes `const`, and the generated tables are `static const`.
    There is no global and no lazy state.
  - TSan is clean with 8 threads on one context.
  - (The prototype's V6 duplicate sort uses a file-static comparator base, a shortcut that production code passes as
    an argument.)
- **Formulas in C that take data rows.** `const <p>_<T> *` (the materialized row) suits them: no allocation, plain
  fields. Nested collections reach them as views with iterators. A formula needing a ref's target calls
  `<p>_<v>_find`.

## 10. Writing from C (an encoder): what it would take

A `canon-bin/1` encoder must write the canonical form of §8. In C that means:

- **Rows:** varints and zigzag; a bit area per record; fields in declaration order; `-0.0` written as `+0.0`; the
  literal-union rule; bits masks.
- **Refusals:** NaN, bad UTF-8, out-of-range ordinals, arms that disagree with the discriminant, and duplicate keys.
- **Chunks:** a 256-row chunk is written with a reserved `rowEnd` table that is filled in after its rows, then padded,
  then CRC'd.
- **Head:**
  - key column and order: the order needs a sort over R keys, O(R) scratch;
  - retired bits, the directory, the schema, padding and the head CRC.

**Memory:** the caller supplies the output buffer, plus O(R) scratch for the order. A size pass first, or a "need N
bytes" return, keeps it allocation-free.

**Rough size:**
- **Runtime:** about 2-3 KB of writer code (varint writers, head and section writers, a heapsort), sharing the CRC
  and UTF-8 code.
- **Per type:** about 1-1.5× the materializer, so 2.3-10 KB for the 90-field `Item`.
- **Work:** comparable to the reader's generator unit (L, opus: canonical-form checks).
- **Tests:** a round trip `encode(decode(f)) == f` over every golden `.cbin` and real file.

**The real cost is upstream.** An encoder needs owned C values for nested lists and maps, while the reader's structs
are views into file bytes. That is the "runtime values" work the roadmap puts in v0.6. **Recommendation: out of
v0.5.3; a v0.6 item, with the numbers above.**

## 11. Open points, with recommendations

1. **binwire bug (found here): `canon decode` crashes on a `$fns` row with trailing bytes.**
   - `internal/binwire/decode_chunk.go:37` passes `refuseAt(vRowLength, int64(d.cur.pos), 0)`. The untyped `0`
     becomes an `int`, and diag requires an Int `row`. Line 154 passes `int64(i)` correctly.
   - **Effect:** `canon decode` exits 3 with "internal compiler error: diag: ... E8154 rowLength argument row has no Go
     value of type Int" instead of the `rowLength` refusal.
   - **Reproducer:** `P5/repro/flow.statuses.309.cbin` (and seed 448), from vector 7.
   - **Fix:** `int64(0)`. Also add this case to the hostile set: `$fns` `rowLength` was evidently not there.
   - Generated readers never read `$fns` in data mode, so only `canon decode` and `binwire.Verdict` are affected.
2. **`noEntry` against `unknownValue` across a package's own values.** For a ref from `items` into `itemTexts`
   (another value of the same package), the generated C++ snapshot reader, and this C reader, refuse a missing key with
   `noEntry`. `canon decode`, which holds `itemTexts` as a table of the checked package, refuses with `unknownValue`, at
   the same offset. BINARY.md §6's exception sentence (DECISIONS 688) names only the case "where binwire *accepts*".
   Recommend that the orchestrator check the sentence covers this case, or state it. The C reader follows C++.
3. **Spec text C needs.**
   - **§6.4** lists C among whole readers: "validated whole at open, rows read on demand from the caller's bytes".
   - **D-BINRUNTIME** needs a C clause:
     - R3: C builds nothing, and a read decodes validated bytes and cannot fail;
     - R5: C keeps the caller's bytes;
     - R6: whole.
   - **CODEGEN** gets a C reader section, and **DECISIONS 401** a C reading (an index or a view, not an address).
4. **Scratch for duplicate keys** (§9). Rule the `open` signature for values whose types hold String- or integer-keyed
   nested collections. Recommended: a scratch pointer and capacity, with a generated
   `<p>_<v>_scratch_needed(bytes, len)` that reads the chunks' row ends. Survey which Sovereign data values need it,
   which was not measured here.
5. **Validator stack.** `v_Item` uses 1,808 B at `-O2` (each inlined field block keeps its locals, and refusal
   arguments are passed by value). For embedded targets, mark the refusal paths `cold`/`noinline` and pass refusal
   arguments by pointer. Measure that the stack drops below 1 KB.
6. **Per-field getters.** Not generated by default. If a consumer has a one-field hot scan over a 90-field row, a
   generated `<p>_<T>_<f>(cb_row, *out)` for chosen fields (an emit option) costs 7-22 ns for early fields. Defer until
   asked.
7. **CRC for small targets.** Offer slicing-by-8 (8 KB of tables, 2.4 GB/s) by default, and the nibble table (64 B,
   193 MB/s, 8.8× slower) behind a define. A 1 KB byte table is the middle option and was not measured.
8. **Coded `Get(id)`.** Without memory, a coded id resolves by binary search over the order (38-47 ns). A position
   table per id (D-CODEINDEX's direct form) would be static `const` data the generator can emit when the 8N rule says
   direct. Recommend reusing D-CODEINDEX as is.

## 12. Units (house style, ADR-0028 §15)

| Unit | Package | Tier and why | After | Size | Acceptance |
|---|---|---|---|---|---|
| C-BINRT | `internal/gen/c/runtime` (new) | opus: hostile-byte primitives, §6.1's total order, byte order, the memoryless order check, the stamp | the C target's types unit; BIN-TEXTS (templates from `diag`) | M | `canon_bin.{h,c}` text generated from `diag` (`diaggen -runtime` checks the templates); the vectors and the §9.6 hostile set give the `binwire` verdicts; ASan+UBSan clean; compiles `-Werror` for x86-64, i386, powerpc, armv7m and riscv32; the CRC check value `e3069283` |
| IR-CPLAN | `internal/ir` | sonnet: names, reserved words, plan names, E8005 txtars | the C target's IR plan | S | C plan names judged by CODEGEN §7.9's rule; txtars pass |
| C-BINREAD | `internal/gen/c` | opus: hostile bytes, the total order, whole validation without allocation, coded ids, refs, snapshots (R7), scratch for duplicates, materializers | C-BINRT, IR-CPLAN, BIN-ENCODE (`binwire.Plan`/`PlanOf`, `SiteOf`) | L | data goldens for the C emit; every example's `.cbin` opens; `<v>_get` equals the verdict dump on every row; stack and `.text` budgets recorded |
| C-BINDRIVE | `internal/gen/c` (test output) | opus: joins the differential, making it five readers | C-BINREAD | M | `DriverSource` for C: verdict dump, `walk`, `alloc` (asserts 0 bytes with a malloc interposer), addresses (`find(key) == row i`); 0 differences against `binwire.Verdict(Strict, held)` on the hostile set and mutants; `TestHostileCoverage` |
| FUZZ-C-READER | Makefile + `internal/gen/c` tests | sonnet: wiring | C-BINDRIVE | S | libFuzzer under ASan+UBSan on the acceptance package's C reader, CRCs resealed for half the inputs, every accepted input read through `<v>_get`; corpus replayed through the differential (`make fuzz-binary`) |
| BENCH-C | `make bench-binary` | sonnet | C-BINREAD | S | C rows beside C++/Go/TS: open, open + 1 row, walk, memory (`Private_Dirty` 0 above the bytes) |
| BIN-FNSROWLEN | `internal/binwire` | sonnet: a one-token fix and a hostile file | none | S | `$fns` `rowLength` refuses with the text, not an internal error; the hostile file is in `testdata/vectors/hostile/` |
| SPEC-CREAD | orchestrator (spec text) | the orchestrator | before C-BINREAD | S | §11 item 3's sentences in BINARY.md §6.4, D-BINRUNTIME and CODEGEN |

## 13. What could not be verified

- **No big-endian or strict-alignment host and no 32-bit run.** There is no qemu and no multilib. The code was only
  cross-compiled, clean, and reviewed against §6.6. UBSan's alignment check ran on x86-64.
- **No embedded hardware.** The ROM case was measured as a `const` array in a Linux process: RAM 56 B plus stack.
  Cortex-M4 timings are not measured; only code sizes are.
- **No instruction counts:** `perf` is disallowed here.
  - **CPU times** are minima on a loaded machine (load 15-20). Between runs, single values varied by 30-50%; the
    minima over 5 runs were stable to about 15%.
  - **The C++ baseline** is canon's generated reader compiled with g++ `-O2` and timed the same way. Its 3.39 ms
    differs from ADR-0028 §2's 2.0 ms, which came from another machine state and the prototype layout.
- **The real-file oracle for 9,800 mutants is the generated C++ reader, not `binwire` directly.** `canon decode` costs
  8-34 s per real file here, so only 44 were cross-checked with decode itself.
- **The canonical form of accepted mutants was not re-encoded:** there is no C encoder. The values were compared
  instead.
- **`cardTitles` and `cardTitleItems` were read and compared on their unmutated files only.** Coded checks under
  mutation were run on vectors 8-10.
- **Snapshot open (R7) was prototyped only as `items_items_open(…, texts)`** (refs into `itemTexts` checked). A
  multi-file snapshot API was not written.
- **Not prototyped:** the dependent-map key, `noneArg` and lookup-over-integer-domain paths. Sovereign's `Item` has none
  of them; the vectors cover the lookup and `$fns` domains.
