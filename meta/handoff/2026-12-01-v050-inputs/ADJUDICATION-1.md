# Adjudication 1 (orchestrator, 2026-12-01): the format and the surface, after wave 1

Wave 1's reports are in `/var/tmp/canon-050-plan/reports/` (P1 format, P6 ids, P7 pipeline, P8 fit, P9a, P9b).
Where they disagree, these rulings bind. Wave 2 designs and prototypes against P1's `spec/BINARY.md` text
(`reports/P1.md` §7) as amended here.

## Rulings

A1. **The format is P1's `canon-bin/1`**: rows, inline strings (no string table), minimal LEB128 varints (zigzag when
    signed), IEEE floats little-endian, a leading bit area per record, ordinals for members, cases and dependent arms,
    a head (24-byte header, `$schema`, chunk directory with a CRC-32C per chunk, key column, order permutation, retired
    bits, optional `$fns` block, head CRC) and chunks of exactly 256 rows, every section 8-aligned. The roadmap's string
    table, widths from refinements and lock case codes are refused by P1's measurements and reasons; refinements are
    checked by readers after decoding (CODEGEN §5.15).

A2. **One file per value; chunks are byte ranges of that file** (P1, P8). P7's separate chunk files, the chunk-file
    names `<v>.<n>.cbin`, stale-chunk removal (P7 3.4), the family rule of P7 3.6 and the chunk part of P7 3.5 are
    dropped. A browser reads the head and one chunk by HTTP Range; a deploy step may split a file by the directory.
    The directory keeps CRC-32C per chunk; there is no SHA-256 per chunk (P7's request 3 is declined: integrity is the
    CRC plus every structural rule; content addressing is the deploy step's, from `canon build --format json`'s
    `sha256` of the file).

A3. **File name `<value>.cbin`** (P7); the version string is **`canon-bin/1`** (P1); `canon version` prints
    `formats canon-fp v2, canon-bin/1, canon-vm/1, canon.lock v1` (fp v2: see A5).

A4. **One schema id.** A binary file carries the same `$schema` as the JSON file of the same value, byte for byte (P1's
    D-BINSCHEMA). `ir.Value.BinSchema` (P7 5.4) is NOT added; readers and `canon decode` compare `ir.Value.Schema`.
    P7's request 1 is met by P1's argument: the encoding reads no fact the fingerprint leaves out.

A5. **Coded tables (P6) are in.** A `stable table` whose record has exactly one `@stable` integer field has a coded id.
    The coded id set (keys and codes, in code order) joins the fingerprint: **`canon-fp v2`** (P6 owns the id block;
    every `$schema` changes at the upgrade). JSON wire unchanged: a ref is its key. **In binary, a ref into a coded
    table, a coded table's key column, and a nested coded row's identity are the code** (uvarint for an unsigned
    `@stable` type, zigzag for a signed one); a coded table's keys are not repeated in the file (readers and
    `canon decode` take the key of a code from the generated id table or the project). Refs into non-coded tables stay
    keys (P1 decision 9). Head key column for a coded table: the i64 form holding codes; the order permutation sorts
    by code. P1 writes the BINARY.md addendum and the vectors for it.

A6. **Diagnostics numbering (tentative until assembly):** `E8154` is `canon decode`'s and the readers' refusal family
    (P7); P1's limits are **`E8155`** (`fileSize`, `count`, `depth`, `schema`); `E8151` `zeroSize` as P1 wrote.

A7. **JSON data-mode loaders are removed** (P7 1.4; flagged for Louis, default yes): `data` mode reads only binary.
    Consequences for P8's and P5's designs: no test, bench or gate may call a "JSON data loader". Equivalence is
    proven by (a) `canon decode <v>.cbin` equal byte for byte to `emit json`'s `<v>.json` for the same value, and
    (b) each target's generated reader walking every field of every row and matching a canonical dump text written by
    `binwire` (P1's `DumpValue`), plus the `types`-mode decoders where a package also has them. Bench baselines are the
    `types`-mode `Parse`/`Decode` of the same value's JSON text (P8's 294 ms C++, 1.4 s Go, 0.73 s TS on propItem are
    exactly those).

A8. **Byte order.** Generated readers never depend on host byte order: every multi-byte read composes bytes by shifts
    (never a reinterpreting cast or a typed-array view whose order is the host's, unless guarded by a little-endian
    check with a portable fallback that is the one tested path). P9a line 16: s390x is big-endian, and no hardware is
    available to test it, so there must be exactly one code path and it must be host-independent by construction.

A9. **Dependent values and dependent maps:** `binwire` encodes and decodes them (P1 D-BINDEP, the member tag). The
    generated data-mode readers keep exactly today's data-mode refusals (`E8017`, `E8019`, `E8013`, `E8014`): v0.5
    lifts none unless a reader pass shows the lift is free and safe. `emit bin` may write any value with a wire form,
    as `emit json` does; a `data`-mode code emit selects only what it could select before.

A10. **Modes.** `types` keeps JSON decoders only. `embedded` stays as it is (Go/C++ `E8019 unbuilt`, TS baked). `baked`
    is untouched except P2's "views of baked data" and presence-bit layout decisions, which P2 owns under DECISIONS
    323, 401, 432 and ADR-0026 §6.

A11. **Runtime loading contract:** P7's R1-R7 bind (bytes-first `Open`, `Load(path)` in Go and C++, checked at open,
    a chunk validated whole before any row of it is readable, errors as values with the same texts in every target and
    in `canon decode`, lifetime, partial tables only in TS, `Reload`). Within them P2-P4 choose materialised rows
    versus views, under DECISIONS 401 (one address per row for the owner's lifetime) and P8's thresholds B2-B6
    (`reports/P8.md` §5.4). Chunk attach in TS: the caller supplies bytes for a range the reader asks for (a fetch
    hook the tests stub).

A12. **Several emits of one code target** (P7 D-COPYMODE) bind as written; `values` may differ (flagged for Louis).
    P6's requests to P7 are accepted: `open:` may name a coded table's let; `@cpp(defines:)` on a coded table's let.

A13. **Language version: unchanged, `canon: "0.2"`** (P6, P7: nothing changes the meaning of existing source).

A14. Tag clash: P7's D-BINVERSION (language) is renamed D-BINLANG; P1's D-BINVERSION (format version) keeps the name.

A15. Speed thresholds (P8 D-BINBENCH) stand as a release gate (flagged for Louis, default yes), with A7's baselines.

## Addendum (after P1's addendum, `reports/P1-addendum.md`, which amends `reports/P1.md` §7 and binds)

A16. P1's addendum is accepted whole: BINARY.md blocks for coded tables (BIN-08, BIN-10, BIN-13, BIN-17, BIN-20, BIN-24,
     BIN-25, BIN-26, BIN-27), ten vectors under canon-fp v2, D-BINCODED, the dependent member computed as the verifier
     does through `ir.Package.Entry` (BIN-IR-ENTRY replaces BIN-IR-MEMBER), `$schema` capped at 486 bytes.
A17. A5 is corrected: there is no nested coded table (`E6003`); a coded table's row keeps its `@stable` field and the
     key column repeats it, checked (BIN-26 rule 14). P6's "once per row" is declined.
A18. A `local` coded table (no generated id, P6 D12) prints `table(T)` and `ref(String)`; its refs stay keys in binary.
A19. P7's `binwire` API follows P1: `binwire.Decode(file, value, fns)`; `binwire.Plan` (bit allocation and field order,
     no widths); `binwire.Listing` is the annotated golden companion (`.dump`), `DumpValue`/`DumpNode` the canonical
     equivalence text.
A20. The head is read by one request of the first 65,536 bytes plus one more only when the head is longer (P1 §7, P8
     item 1); P4 owns the exact constant and API; P8's "index plus one chunk" becomes "the head (one request when at most
     64 KiB) and exactly one chunk".
A21. BINARY §6's byte-order paragraph is normative for every generated reader (A8): no `memcpy` of file bytes into an
     integer, no typed arrays over file bytes, one path.
