# Canon binary data format (`canon-bin/1`)

Status: **normative** companion of [SPEC.md](../SPEC.md). Defines the binary encoding of Canon values,
the layout of a binary data file, what a reader checks, and test vectors.

Owned rules: BIN-01..BIN-28; NFR-03 (binary part).

Related documents:

| Document | What this document assumes from it |
|---|---|
| [FINGERPRINT.md](FINGERPRINT.md) | the `$schema` identifier and the `canon-fp v2` text whose types (§4.4), id blocks and package function lines (§4.5) this document encodes |
| [WIRE.md](WIRE.md) | the meaning of every value on the data wire (§5); a binary file and the JSON data file of one value hold the same value; `emit bin`, the file name and the `$fns` carrier (§8.6); the identifier pattern (§8.4) |
| TYPES.md | integer and `Duration` ranges (§7.2), floats (§7.3), map keys (§9.2), stable tables (§9.3), literal unions (§13.2) |
| LOCK.md | coded tables and their `@stable` field (§1), retired entries (§7) |
| CODEGEN.md | the readers generated for binary files (§5.9), the TypeScript reader (§8.3); dependent types and the key-to-branch tables a binary reader does not hold (§5.6); refinement checks after decoding (§5.15) |
| CONFORMANCE.md | how a reader is checked against this document: verdicts, the verdict dump, the vector files (§9) |
| [ERRORS.md](ERRORS.md) | `E8151`, `E8154`, `E8155` |

Words: **must** and **is refused** are requirements. "Writer" is `canon build`; "reader" is any
generated or hand-written reader of the file.

---

## 1. Terms

| Term | Meaning |
|---|---|
| **shape** | the `canon-fp v2` text of the value's type (FINGERPRINT.md §4); every type named below is a `type` of its grammar |
| **row** | one value encoded on its own: an element of a list, keyed list or table, or the whole value of a value document |
| **chunk** | a byte range of the file holding up to 256 consecutive rows |
| **head** | the bytes before the first chunk |
| **coded table** | a `stable table` whose record has a `@stable` integer field, its **code** field (LOCK.md §1); its shape is `table(T,@N)` and a ref into it `ref(@N)`, where `@N` is its **id block** (FINGERPRINT.md §4.4, §4.5): the code type, and each entry's key and code, retired ones included |
| **uvarint**, **svarint**, **bit set**, **padding**, **CRC** | §3 |
| **ordinal** | a member's or case's position in declaration order, from 0, retired ones included |
| **item** | the smallest encoded unit a check of §6 judges: a varint, a fixed-width number, a `Bool` or presence byte, a string's length, a string's bytes, a bit set |
| **level** | how deep a value lies in a row (§7) |
| **chain's leaf** | for a ref whose key is itself a ref, the key at the end of that chain: the first key that is not a ref |
| **`bigint` position** | an integer position a TypeScript reader holds as a `bigint` (`@ts(bigint)`, CODEGEN.md §4.1) |

---

## 2. One encoding (BIN-01)

The bytes of a binary data file are a function of the value's shape, of the value, and of nothing
else: no clock, host, path, environment, compiler version or map iteration order. Two correct
writers produce the same bytes. A reader refuses every byte sequence that is not the encoding of
some value of the shape (§8).

A binary data file and the JSON data file (WIRE.md §8) of one value hold the same value: every
reader of either form returns the same thing. Where the JSON wire loses information (the sign of
`0.0`, the order of a `@json(bits)` list), the binary form loses the same.

The encoding reads only what `canon-fp v2` covers. What the fingerprint leaves out never shapes the
bytes: refinements (readers check them after decoding, CODEGEN.md §5.15), defaults (every field is
written), retired flags and the keys of a table that is not coded (written as data), the domain of
an integer parameter (written, §4.12). A coded table's keys and codes are in the fingerprint (its id
block); the file writes the codes and never those keys (§4.9, §5.5).

---

## 3. Primitives (BIN-02)

- **Byte order.** Every fixed-width integer and float is little-endian.
- **uvarint.** Unsigned LEB128: seven bits per byte, the least significant group first, the high
  bit set on every byte but the last. At most 10 bytes; the value is below 2^64. Minimal: the last
  byte is not `00` unless it is the only byte (a tenth byte is `01`).
- **svarint.** A signed integer `n` as the uvarint of `2n` when `n ≥ 0`, else of `−2n − 1` (zigzag).
- **Bit set** of `n` bits: `⌈n/8⌉` bytes; bit `i` is in byte `⌊i/8⌋` at weight `2^(i mod 8)`. Bits
  past `n` in the last byte are 0. Zero bits take zero bytes.
- **Padding.** Zero bytes from the end of a section to the next offset, counted from the start of
  the file, that is a multiple of 8; none when the section already ends there.
- **CRC.** CRC-32C (Castagnoli): reflected polynomial `0x82F63B78`, initial value `0xFFFFFFFF`, final
  XOR `0xFFFFFFFF`; the CRC of the nine ASCII bytes `123456789` is `0xE3069283`. Written as a u32.

---

## 4. Values

Each rule gives the encoding of a value of one `canon-fp v2` type. Aliases are expanded; refinements
are ignored.

### 4.1 Scalars (BIN-03)

| Type | Bytes |
|---|---|
| `Bool` | in a record's bit area, one bit (§4.5); as an element of `[Bool]`, a map value or a lookup cell of type `Bool`, one bit of a bit set (§4.7); anywhere else, a present element of `[Bool?]` included, one byte, `00` false or `01` true |
| `Int`, `Int8`, `Int16`, `Int32` | svarint; the value must fit the type (TYPES.md §7.2) |
| `UInt8`, `UInt16`, `UInt32`, `UInt64` | uvarint; the value must fit the type, `UInt64` at most 2^63 − 1 |
| `Duration` | svarint of the milliseconds, at most ±9,223,372,036,854; `@json(unit:)` does not apply |
| `Float` | 8 bytes, IEEE 754 binary64 |
| `Float32` | 4 bytes, IEEE 754 binary32 |
| `String`, asset | uvarint byte length, then that many bytes of valid UTF-8 (no surrogate code point, no overlong form) |

NaN and infinities are refused. Negative zero (`80 00 00 00 00 00 00 00`, `80 00 00 00`) is refused:
a writer writes `-0.0` as `+0.0`, as the JSON wire writes `0` (WIRE.md §7.2).

### 4.2 Enums (BIN-04)

An enum value is the uvarint of its member's ordinal, below the member count. `@codes` and
`@json(codes)` change nothing.

A field with `enc=bits` (`@json(bits)`) is the uvarint of the bitwise OR of its members' codes, the
integer WIRE.md §5.3 writes, at most 2^63 − 1. It decodes as WIRE.md §5.3 decodes that integer:
every set bit belongs to a member's code, and the list holds the members whose code is set, in
ascending code order.

### 4.3 Optional values (BIN-05)

- A record field or stored result whose type is optional (`opt=1`, or a result `opt(T)`) has a
  presence bit in the record's bit area (§4.5); when it is `none`, the body has nothing for it.
- `opt(T)` as a list element, map value or lookup cell: a presence bit set (§4.7).
- `opt(T)` anywhere else (the whole value of a value document, a package function's result): one
  byte, `00` for `none`, or `01` followed by the `T` value.

### 4.4 Strings, assets and keys

A `String` (and an asset, which is a `String` on the wire) is always written in place (§4.1). No
string is shared between two places of a file.

### 4.5 Records and case fields (BIN-06)

A record value, or the fields of a case, is written as:

1. **The bit area**, a bit set whose bits are given, in this order:
   - for each non-input field, in declaration order: a presence bit when the field is optional,
     then a value bit when its type (its outer `?` removed) is `Bool`;
   - then for each stored export function without a parameter (WIRE.md §5.11), in declaration
     order: a presence bit when its result is optional, then a value bit when its result (its
     outer `?` removed) is `Bool`.

   A presence bit is 1 when the value is not `none`. A value bit is the `Bool`; it is 0 when its
   field or result is `none`. A `Never?` field's or stored result's presence bit is always 0; a
   reader refuses a 1 (`neverPresent`, §6.3).
2. **The fields**: each non-input field in declaration order, except `Bool` fields and fields that
   are `none`, as its type's value (an `enc=bits` field per §4.2).
3. **The stored functions**: each one in declaration order, except those wholly in the bit area: a
   result without parameter that is not `Bool` and not `none` as its type's value; a lookup per
   §4.12.

Every field is written, defaulted or not: a reader never fills a default. Wire names, `@json(case:)`,
`@json(path:)`, `@json(pairs:)` (a list), `@json(inline)`, `@json(none:)`, `@json(unit:)` and
`@json(int)` change nothing.

### 4.6 Variants and case types (BIN-07)

A value of a variant is the uvarint of its case's ordinal, then the case's fields per §4.5. A value of
a case type `case(@N,"c")` is the case's fields per §4.5, with no ordinal. `@json(tag:)` and
`@json(inline)` change nothing.

### 4.7 Lists, keyed lists and nested tables (BIN-08)

- **`list(T)` and `keyed(path,T)`**: the uvarint count `n`, then the elements in order: for `T` =
  `opt(U)`, a bit set of `n` presence bits, then each present element as a value of `U` written
  anywhere else (§4.1): a present element of `[Bool?]` is one byte; for `T` = `Bool`, a bit set of
  `n` values; otherwise `n` values of `T`. A keyed list's elements carry their key field; their
  keys are distinct.
- **`table(T)`** inside a value (the top level of a file is §5): the uvarint count `n`, a bit set of
  `n` retired bits (1 for a retired entry), the `n` entry keys as `String`s, then the `n` records per
  §4.5, all in entry order. Keys are distinct. A table inside a value is never coded: a coded table is
  a `stable table`, which only the whole type of a top-level `let` can be (TYPES.md §9.3, `E6003`). A
  record of a coded table's type held elsewhere (a field, a list element, a map value) is a record:
  its code field is written as any field.
- A list whose element type is **zero-size** has no binary form (`E8151` `zeroSize`), wherever the
  encoding would write it: a field, an element, a map key or value, a dependent arm, a stored result,
  a package function's result. A record or case type is zero-size when each of its non-input fields
  and each of its stored results is non-optional, not `Bool` and of a zero-size type; a lookup with a ref or an integer
  parameter writes that parameter's count (§4.12) and so always has a size, and one with no cell and
  neither writes nothing (a record with no field and no stored function is one; DECISIONS 694).

### 4.8 Maps and dependent maps (BIN-09)

The uvarint count `n`, then the `n` keys in insertion order, each as its key type's value (§4.1,
§4.2, §4.9, §4.10, §4.11), then the `n` values as list elements of the value type (§4.7). Keys are
distinct. A dependent map is a map whose values are dependent values (§4.11).

### 4.9 References (BIN-10)

A `ref(K)` value is its key as a value of `K`: a `String`, an integer, or an enum's ordinal; a key that
is itself a ref is written at its chain's leaf.

A ref into a coded table, `ref(@N)` where `@N` is an `id` block (FINGERPRINT.md §4.4, §4.5), is the
entry's **code**: the svarint of the code when the id block's code type is signed (`Int`, `Int8`,
`Int16`, `Int32`), else its uvarint. The entry's key is not written: a reader takes it from the id
block, which its generated code holds and the `$schema` comparison makes equal to the writer's
(§5.3). This holds wherever a ref stands: a field, a list element, a map key or value, a lookup
domain (§4.12), a dependent arm (§4.11), a keyed list's key field (§5.5).

A `local` coded table has no generated id: its shape is `table(T)` and a ref into it is
`ref(String)` (FINGERPRINT.md §4.4), so it is written as a table that is not coded, and a ref into it
as its key.

A ref is never an entry's position: a file names another collection's entries only by keys or codes,
which the shape or the data fixes, never by a position one build chose.

### 4.10 Literal unions (BIN-11)

A `union(A,"l1",…,"lk")` value is a uvarint selector `s` (at most `k`): `0`, then a value of `A`; or
`s ≥ 1` for the literal `ls`, with nothing after it. A value of `A` whose JSON wire is a string equal
to a literal is written as that literal (TYPES.md §13.2: on the wire the literal wins).

### 4.11 Dependent types (BIN-12)

A `dep(…)` value is the uvarint of the discriminant's member ordinal `m` (an enum member's ordinal;
`0` for `false`, `1` for `true`), then the value as the type of arm `m`. Arm `m` must not be `never`:
a `never` arm admits only `none`, which is written as absence. A reader refuses an `m` that differs
from the member its discriminant reads when the discriminant's path does not leave the record
holding the value; when the path crosses a ref, `m` is the value's arm and no reader consults a
key-to-branch table (DECISIONS 636).
The encoder follows a discriminant path through records and refs, a `@reload` let and a let path included
(DECISIONS 606, 686). `emit bin` refuses at stage E, at the value, only a present dependent value whose
discriminant path crosses a ref into a table field of an enclosing record, whose target differs per enclosing
value (`E8019` `DependentEnclosingTable`). A record parameter, a dependent map's key and an optional argument
are decided at build time.

### 4.12 Stored functions (BIN-13)

A lookup (a stored export function with parameters) is written as:

1. for each parameter in order: nothing for an enum parameter (its domain: every member, in
   declaration order, retired ones included) or a `Bool` parameter (`false`, `true`); the svarint
   of the first value and the uvarint count for an integer parameter (its domain: that many
   consecutive values); the uvarint count, then the keys in increasing key order (§5.5's order),
   each written as §4.9 writes a ref (a code for a coded table), for a ref parameter;
2. the cells, as list elements (§4.7) of the result type, one per combination of the domains, the
   first parameter varying slowest. There are at most 8,192 cells (SPEC §9.4).

An integer domain's values fit the parameter's type.

### 4.13 Types with no binary form (BIN-14)

`Range`, function types, `Pair`, a variant kind, the `Define` record and the types that hold them
have no binary form, as in WIRE.md §5.9 (`E8151`); so has a list of a zero-size type (§4.7).

---

## 5. The file

### 5.1 Kinds (BIN-15)

A binary data file of value `v` is named `<v>.cbin` (WIRE.md §8.6). One value is one file; its
chunks are byte ranges of that file (§5.4), never files of their own.

| Kind | Declared type of the value | Rows |
|---|---|---|
| 0, value | anything not below (a record, a map, an optional, …) | one: the value |
| 1, list | `[T]` | its elements |
| 2, keyed list | `[T] keyed by f` | its elements |
| 3, table | `table T`, `stable table T` | its entries' records, without their keys |

A row of kind 1 or 2 is one value of the element type written as §4.1 writes a value anywhere else, not packed as §4.7's list elements are: a `Bool` row is one byte, `00` or `01`, and an optional row is a presence byte, `00` for `none`, or `01` followed by the value (§4.3). A row's bytes never share a bit set with another row's.

### 5.2 Layout (BIN-16)

| Section | When |
|---|---|
| fixed header (24 bytes) | always |
| schema | always |
| directory | always |
| key column, then order | kinds 2 and 3 |
| retired bits | kind 3 |
| package functions | flag bit 0 |
| head checksum (8 bytes) | always |
| chunk 0, chunk 1, … | one per 256 rows; one for kind 0 |

The head is every section before the first chunk. Every section starts at a multiple of 8 and ends
with its padding; there is no byte between sections.

Fixed header:

| Offset | Size | Field |
|---|---|---|
| 0 | 8 | magic `89 43 4E 42 0D 0A 1A 0A` |
| 8 | 4 | format version, u32: `1` |
| 12 | 1 | kind (§5.1) |
| 13 | 1 | flags: bit 0 set exactly when the file carries package functions (§5.7), which its identifier then covers (FINGERPRINT.md §3); other bits 0 |
| 14 | 2 | `00 00` |
| 16 | 4 | head size `H`, u32, a multiple of 8 |
| 20 | 4 | row count `R`, u32; 1 for kind 0 |

The magic's `0D 0A` and `1A` reveal a file that a text transfer or checkout has rewritten.

### 5.3 Schema (BIN-17)

At offset 24: a u16 length `L` (1 to 486), then `L` bytes: the value's `$schema` identifier
(FINGERPRINT.md §2), the same as its JSON data file's; then padding. A reader compares these bytes
with the identifier it was built for, byte for byte. With `L` at most 486, the magic, the version and
the identifier lie within the first 512 bytes of every file (§9). A value whose identifier is longer
has no binary file (`E8155` `schema`); its JSON file is unaffected.

### 5.4 Directory and chunks (BIN-18, BIN-19)

**Directory (BIN-18).** The chunk count `C` is 1 for kind 0, else `⌈R / 256⌉` (0 when `R` is 0).
Chunk `i` holds rows `256·i` to `min(256·(i+1), R) − 1`.

The directory is `C` entries, each a u32 `end` (the file offset where the chunk ends) and a u32 CRC
of the chunk's bytes, its padding included; then padding. Chunk 0 starts at `H`, chunk `i` at the
previous entry's `end`. The ends increase strictly, are multiples of 8, and the last is the file's
length (the file is `H` bytes when `C` is 0).

**Chunks (BIN-19).** A chunk of `n` rows is `n` u32 `rowEnd` values, then the rows' bytes, then
padding. Row `j` spans the bytes from `rowEnd[j−1]` (0 for `j` = 0) to `rowEnd[j]`, counted from the
end of the `rowEnd` table. Each row is exactly one value of the row type (§5.1) per §4. A chunk's
bytes depend on its rows alone: no chunk refers to the head or to another chunk, so a chunk can be
fetched, stored or checked on its own (against its CRC in the directory).

### 5.5 Key column and order (BIN-20)

Kinds 2 and 3 carry the key of each row, in row order:

- a table that is not coded (`table(T)`): its entry ids, as `String` keys;
- a coded table (`table(T,@N)`): its entries' **codes**, as integer keys; the file holds no key of
  a coded table: a reader takes keys from the id block (§4.9);
- a keyed list: its key field's value as §4.9 writes it at its chain's leaf: a `String`, an integer,
  an enum ordinal, or a code when the leaf is a ref into a coded table.

The column's form follows the key's kind:

- `String` keys: `R` u32 `keyEnd` values (the end of each key's bytes, counted from the first key
  byte), then the keys' UTF-8 bytes, then padding;
- integer keys and codes: `R` i64 values;
- enum keys: `R` u32 ordinals, then padding.

A non-coded table's rows do not repeat their key. A keyed list's row `i` holds its key field, and a
coded table's row `i` holds its code field (its `@stable` field); each equals key `i`.

The **order** follows: `R` u32 row numbers, the rows sorted by key in ascending order (strings by
bytes, a prefix first; integers and codes by value; enum keys by ordinal), then padding. Keys are
distinct, so along the order they increase strictly and the order is unique. A reader finds a key or
a code by binary search over the order.

A coded table has exactly one row per member of its id block: `R` is the id block's member count,
retired members included, and every code in the column is a member's code. Its rows stay in entry
order; only the order is sorted by code.

### 5.6 Retired bits (BIN-21)

Kind 3: a bit set of `R` bits, bit `i` set when entry `i` is retired (LOCK.md §7); then padding.

### 5.7 Package functions (BIN-22)

When flag bit 0 is set: a block of one row laid out as a chunk without a checksum (§5.4): the row
holds each stored package export function in declaration order, a result without parameter as a
value of its type (§4.1, §4.3), a lookup per §4.12. Flag bit 0 is set, and the block present,
exactly in the file of the package's `$fns` carrier (WIRE.md §8.6, DECISIONS 611): the first
value of the package's `emit json`, else of its `emit bin`. That value's identifier covers the
package's stored functions: its `canon-fp v2` text holds their `fn` lines (FINGERPRINT.md §3,
§4.5). No other file of the package carries them.

### 5.8 Head checksum (BIN-23)

The last 8 bytes of the head: the u32 CRC of bytes 0 to `H − 9`, then `00 00 00 00`.

---

## 6. Reading (BIN-24)

A reader reads a file in the order of this section and stops at the first failure. Each reader's
verdict equals `binwire.Verdict` in its mode (TypeScript's per §6.4) with its held set (§6.3): for
the same mode and the same held set, every reader, generated or not, meets the same first failure on
the same bytes and reports it with the same text (§6.5), save one refusal of the Go and C++ readers, and of the C reader across a snapshot's values: one that resolves a ref into another package's keyed list (Go and C++), or across a snapshot's values (Go, C++ and C), refuses a key that list or value lacks with `noEntry` where `binwire` accepts the key; `canon decode`, which holds the non-coded tables of the checked packages and no keyed list, accepts a key a keyed list lacks and refuses one a table lacks with `unknownValue` (DECISIONS 688, 774; CODEGEN.md §2.8, §5.9, §8a.12). For a snapshot's reader `binwire.Verdict` gives that refusal too when its `Reader.Across` names the other values with their keys: a ref is looked up in the value it names itself, never in the one its chain ends at, wherever it stands and right after its `held` check (§6.3; DECISIONS 788). Each step names its `E8154` variant (ERRORS.md); `offset` is the byte offset, from the start
of the file, of the first byte of the smallest encoded item whose rule fails, as each step says.

### 6.1 The head

With `n` the file's length:

1. `n` is at most 2^30, else `length`. A reader given a path learns `n` from the file's size before
   reading it and reads nothing of a longer file, or, where its language has no portable file size (C++
   `ReadFile`, CODEGEN.md §7.5a), keeps at most 2^30 bytes and counts the rest without keeping them; a reader
   given bytes checks their count.
2. `n` is at least 32 and the file starts with the magic, else `notData`.
3. The version is 1, else `version`.
4. `n` is a multiple of 8, else `length`.
5. `H` is a multiple of 8, at least 32 and at most `n`, else `headSize`.
6. The CRC of bytes 0 to `H − 9` equals the u32 at `H − 8`, then the u32 at `H − 4` is 0, else
   `headChecksum` (offset `H − 8`).
7. `L` is from 1 to 486 and `26 + L` is at most `H − 8`, else `schemaLength`; the `L` bytes match
   the identifier pattern of WIRE.md §8.4, else `schemaForm`; they equal the reader's identifier,
   else `schema`. (`canon decode` picks here the value whose identifier they equal: none is
   `noValue`.)
8. The kind is the value's (§5.1), else `kind`.
9. Flag bit 0 is set exactly when the reader's identifier covers `$fns` (§5.7) and no other flag bit
   is set, else `flags`; bytes 14 and 15 are 0, else `reserved` (offset: the first non-zero one).
10. `R` is 1 for kind 0 and at most 16,777,215, else `rowCount`.
11. The schema's padding is zero, else `padding` (offset: the first non-zero byte).
12. Then each section of §5.2 present, in order. A section first fits: its size, which `R`, `L` and
    the lengths it holds give, padding included, ends at most at `H − 8`, else `section` naming it
    (offset: its first byte). The lengths it holds are read as written, before any check of their
    own: for the key column of `String` keys, its size is `4R + keyEnd[R − 1]` (0 when `R` is 0), once
    the `4R` bytes of its `keyEnd` values lie before `H − 8`; for the package functions, `4 + rowEnd[0]`,
    once the four bytes of `rowEnd[0]` lie before `H − 8`; either guard failing is `section`.
    Then its content:
    - **directory**: entry `i` in order, its `end` greater than the previous end (`H` for the
      first), a multiple of 8 and at most `n`, else `chunkEnd` (offset: the entry); then the last
      end (`H` when there is no chunk) equals `n`, else `trailing` (offset: that end);
    - **key column**: key `i` in row order: a `String` key's `keyEnd` at least the previous one
      (0 for the first) and its bytes ending at most at `H − 8`, else `keyEnd` (offset: the `keyEnd`), then its bytes UTF-8, else `keyText`
      (offset: its first byte); an integer key within its key type, an enum key below its member
      count, a code within its code type, else `keyRange` (offset: the key); then a code held by a
      member of the id block, else `keyCode` (offset: the key); then the padding;
    - **order**: entry `i` below `R` and not seen before, else `order`; the key of entry `i − 1`
      different from entry `i`'s, else `keyTwice`, then smaller, else `keySort` (offset: entry
      `i`); then the padding; then, for a coded table, `R` equal to the id block's member count,
      else `noRow` naming the first member, in code order, that has no row;
    - **retired bits**: no bit past `R` set, else `bitSet`; then the padding;
    - **package functions**: a chunk of one row without a checksum, from its first byte `s`: its
      padding, from `s + 4 + rowEnd[0]` to the next multiple of 8, is zero, else `padding`; then its
      row is read as §6.2 step 4 reads a row (a value, then `rowLength`), the row holding the
      package functions in declaration order; a `rowLength` there has `row` 0, the one row of this chunk of one row (it is not a table's first row).
13. The last section ends at `H − 8`, else `headEnd`.
14. `R` is within the value's count refinement (the rows of a top-level list or keyed list,
    CODEGEN.md §5.15), else `elementCount` (offset 20; site: the value's name). Every reader checks it
    when it opens the file, before any chunk.

Every offset in a file is below 2^30 (step 1), so the sum of two fits in 32 unsigned bits; a reader
checks each offset against the length of what holds it before using it.

### 6.2 A chunk

Chunk `c` starts at `s` (`H` for chunk 0, else the previous end) and ends at `e`; it holds `m` rows.

1. Its CRC equals its directory entry's, else `chunkChecksum` (offset `s`).
2. `e − s` is at least `4m`, else `rowEnd` for its first row (offset `s`); then `rowEnd[j]`, in
   order, is at least `rowEnd[j − 1]` and `4m + rowEnd[j]` is at most `e − s`, else `rowEnd`
   (offset: the entry).
3. `e` is `s + 4m + rowEnd[m − 1]` rounded up to a multiple of 8, else `chunkLength` (offset: that
   rounded end); then the padding is zero, else `padding`.
4. Each row in order is read as a value (§6.3). Then no byte of it is left, else `rowLength`
   (offset: the first byte left); a keyed list's row key field equals its key, else `keyField`, and
   a coded table's code field equals its code, else `codeField` (offset: the row's first byte).

### 6.3 A value

A value is read in its encoding's order (§4), item by item (§1). Each item is checked in three
steps:

- first, its bytes lie within its row, else `truncated`;
- then its form: the tenth byte of a varint, when there is one, is `01`, else `varintLong`; the last
  byte of a varint is not `00` unless it is its only byte, else `varintPadded`; a `Bool` or presence
  byte is `00` or `01`, else `boolByte`; a float is finite and not negative zero, else `float`; a
  string's bytes are UTF-8, else `utf8`; a bit set's bits past its `n` are 0, else `bitSet`;
- then its range: an integer or `Duration` within its type, else `intRange`; an ordinal below its
  count, else `member`, `case`, `selector` or `arm` (an arm also not `never`); a `bits` mask at most
  2^63 − 1 and every bit some member's code, else `bitsMask`; a coded ref's code within its code
  type (the id block's `codes=`), else `intRange`, then held by a member, else `unknownValue`.

In every case the offset is the item's first byte. A string is two items: its length, a varint
checked as above and then against the bytes left in its row (`truncated`, offset: the length's
first byte), then its bytes (`utf8`, offset: the length's first byte).

Then:

- **A record**: the bit area within the row (`truncated`), no bit past it set (`bitSet`), then no
  absent `Bool`'s value bit set (`absentBit`), a `Never?` field's or result's presence bit set
  (`neverPresent`), all at the bit area's first byte, before any field;
  then fields and stored functions (§4.5); then, in field order, each value of a type application a
  field holds (the field itself, or an element, map key or value or lookup cell inside it, in encoding
  order): first, when one of its arguments (a `dep`'s, or an `nn(…)`'s sources, FINGERPRINT.md §4.4)
  whose path does not leave this record (a type-function parameter the enclosing dependent's argument
  binds to a path in this record is followed to it) reads `none`, the value is `noneArg` (offset: its
  first byte, a dependent value's tag; a `Bool` in a bit area or a bit set, that area's or set's first
  byte; a value of no byte, the byte after where it stands), as its type computes `Never` (TYPES.md §11.6, DECISIONS 685); then a dependent value whose
  discriminant's path does not leave this record: its tag equals the member it reads, else
  `armMismatch` (offset: the tag). A tag whose discriminant crosses a ref, or is a record parameter
  bound outside the record, is the value's arm: a reader consults no key-to-branch table
  (CODEGEN.md §5.6).
- **A count** (a list, keyed list, nested table or map, or a ref domain's key count): at most
  16,777,215 and at most the bytes left in its row, times 8 only for a list or keyed list whose
  elements are `Bool` or optional (×1 for a map, a nested table and a ref domain), else `count`
  (offset: the count). A reader allocates by a count only after this check. An integer domain's
  count is no such count: it is bounded by `cells` and `domain` below.
- **A map**: its keys, each read, then its refinement (CODEGEN.md §5.15), then different from the
  earlier keys, else `keyRepeat` (offset: the key); then its values. A nested table: its retired
  bits, its keys (each different from the earlier, else `keyRepeat`), its records. A keyed list:
  each element is read whole, then its key field is different from the earlier elements', else
  `keyRepeat` (offset: the element).
- **A lookup**: its domains in parameter order (an integer domain's first value and count are read
  as a svarint and a uvarint, not judged against the parameter's type; a ref domain's keys are not
  looked up as refs: no `noEntry` and no `held` check, a coded key only range- and
  membership-checked as a coded ref); then the product of their
  counts, computed without overflow, at most 8,192, else `cells` (offset: the lookup's first byte);
  then, for each parameter in order: an integer domain's first value and count equal the reader's
  domain for that parameter, else `domain` (offset: its first value); a ref domain's keys strictly
  increasing, else `domainOrder` (offset: the first key out of place), then equal to the reader's
  domain for that parameter (the target's entries, retired ones included), else `domain` (offset:
  the domain's count); then its cells.
- **A literal union**: its selector, then its base value; a base value whose wire is a string equal
  to one of the literals is `literal` (offset: the selector).
- **A ref**: a coded ref as above (a ref whose chain ends at a coded table's id is one), and then,
  coded or not: a ref whose chain ends at a table whose closed id the reader holds (its target's
  `baked` or `embedded` copy of that table; a ref into such a table is one), or, where a Go or C++
  loader or a C reader reads the define's value, a ref into a load.defines table whose values the reader holds (every Go,
  C++ and C reader; no TypeScript one; a define ref is looked up where it is a record or case field whose type, without its
  outer `?`, is `ref D` or a non-keyed list `[ref D]` of non-optional refs, or a dependent arm of type `ref D`, at any depth,
  wherever the record stands; a `[ref D?]` list holds keys only: CODEGEN.md §5.8, §5.6, §8a.12): the reader's `held` set, names a key of it (a member of that id, or a define name),
  else `unknownValue`; only then does a ref into the value the file holds (its key column) name a key
  there, else `noEntry`: the order a coded ref has (DECISIONS 689). The file's own value is never
  looked up in `held`: its key column holds its keys. Any other ref is a key and is not looked up. A
  key of the file's own list held as a closed id that names no member is compared, before its row is
  refused, as the wire text read (its place in the key column's order, `keyTwice` and `keySort`). `binwire.Decode` looks up the tables
  its `held` argument names (nil: none); `binwire.Verdict` passes the reader's `Reader.Held`, and
  `canon decode` every non-coded table and every load.defines table of the checked packages (those the value's refs and the package's
  functions can name suffice: no other is looked up).
- **Nesting**: on entering a value at level 513 (§7), before its first item, `depth`
  (offset: its first byte). A value with no byte of its own (a `Bool` in a bit area or bit set, an
  absent optional) is not judged.
- **A value outside its range or length refinement** (CODEGEN.md §5.15) is `value`, `byteLength` or
  `elementCount` (offset: its first byte, a collection's count), judged after its own rules above
  and, for a collection, after its elements, keys and duplicates.
- **A TypeScript reader** refuses an integer outside ±(2^53 − 1) at a position that is not a
  `bigint` position (§1) with `tsUnsafe`, right after its range. A lookup's integer domain (its first
  value and count) is no such position: it is judged against the reader's own domain (`domain`).

### 6.4 Whole, lazy and prefix reads

A reader that loads a whole file (Go and C++ `Open` and `Load`, C `Open`, `canon decode`) reads the head, then
every chunk in ascending order. A lazy reader (TypeScript) reads the head when it opens the file and
a chunk when it is attached; a chunk's failure is the first one §6.2-§6.3 meet in that chunk. No
reader returns a value from a chunk before the whole chunk is read; a refusal never leaves a partial
container. A C reader checks a whole file so at `Open` and builds nothing: it keeps the bytes it was given and reads a row from them on demand, without a check, since every byte was checked at `Open` (CODEGEN.md §8a.12).

A TypeScript reader opens a table or keyed list from a prefix of its file (CODEGEN.md §8.3), a
multiple of 8 bytes long, and learns the file's length from its directory. In it, `n` is the number
of bytes given to `open`: in §6.1's step 5, `H` a multiple of 8 and at least 32 is judged first
(`headSize`), then an `H` past `n` is `headShort`; in §6.1's step 12 a directory `end` is checked
against 2^30 instead of `n`, a last end below `n` is still `trailing`, and a chunk that does not end
within `n` is not held; an integer key or code of the key column outside ±(2^53 − 1), where the key
is not a `bigint` position, is `tsUnsafe` right after `keyRange` (offset: the key; site: the value's
name). After §6.1's step 14, a file of kind 0 or 1 whose chunk is not held is `wholeFile` (only a table or
keyed list is read from a prefix, CODEGEN.md §8.3; `data` mode emits no list and no kind-0 value other
than a record, `E8015`, so the oracle alone meets those). A read of a table or keyed list that needs
a chunk not held is `notAttached`; bytes given to `attach` that are not exactly the
chunk's range are `attachLength`, before §6.2's steps; `canonFetchHead` refuses a response of
another length than it asked for (`fetchLength`). Given the whole file and read row by row in
ascending order, a TypeScript reader gives the verdict of `binwire.Verdict`'s TypeScript mode,
which applies these readings and `tsUnsafe`. The arguments: `headShort`'s `size` is `H` and its `got` is `n`; `wholeFile`'s `size` is the end of the directory's last chunk and its `got` is `n`; `notAttached`'s `chunk` is the chunk's number, `start` and `end` its byte range, `end` exclusive.

### 6.5 Texts

A failure is the `E8154` variant named above, rendered with `file`: the path given to a `Load`;
`<v>.cbin` (§5.1) for an `Open` from bytes, in every target but C, whose caller gives the label; the display path in `canon decode`.
`site` names, statically, the declaration whose rule fails: `<Record>.<field>` (a case field
`<Variant>.<case>.<field>`; a stored function `<Record>.$<fn>`, a lookup cell
`<Record>.$<fn>()`), then one site step per step into its type: `[]` for an element of a list or
keyed list or an entry of a nested table, `{key}` and `{value}` for a map's; a value's row in a file
of a non-record type is the value's name (`scores[]`); a package function is `$<fn>` (a lookup cell
`$<fn>()`). An optional, a literal union's base and a dependent arm add no site step. A `got` read
as a uvarint (an ordinal, case, selector or tag) is its unsigned decimal, up to 2^64 − 1; a `key`
in `noEntry` or `unknownValue` is the key's wire text (WIRE.md), as `held` names it.

### 6.6 Byte order

A reader computes every multi-byte integer from its bytes by shifts and ORs, least
significant byte first (`b[0] | b[1] << 8 | …`), or through an accessor that names little-endian
explicitly (Go `binary.LittleEndian`; TypeScript `DataView` getters with `littleEndian` `true`). It
never reads a multi-byte value through a pointer cast, a `memcpy` of file bytes into an integer or a
float, or a typed array over the file's bytes (`Uint32Array`, `Float64Array`, `BigInt64Array`), all
of which take the host's order. A float is the integer of its width assembled so, then reinterpreted
bitwise (Go `math.Float64frombits`; C++ `std::memcpy` of that integer into the float; C a byte-by-byte
copy of that integer's object representation into the float; TypeScript `DataView.getFloat64(…, true)`). A reader has exactly one path for this, the same on every host, and
it is the path its tests run; a fast path chosen by the host's byte order is forbidden, since no
big-endian host is available to test it. Sections are 8-aligned (§5.2), but no reader may depend on
alignment.

---

## 7. Limits (BIN-25)

| Limit | Value | Checked |
|---|---|---|
| file size | 1,073,741,824 bytes (2^30) | `E8155` `fileSize`; readers refuse a longer file |
| elements of one list, keyed list, table or map; rows of a file | 16,777,215 | `E8155` `count`; readers refuse a larger count |
| nesting | 512 levels: a row is level 1, and the package-functions block's row too; one level below the value holding it are a record's or case's field, a stored result without parameter, a lookup, a lookup's domain key and cell, a list's or keyed list's element, a nested table's key and record, a map's key and value, a dependent value's arm value; a variant's case, an optional's value and a literal union's base add no level | `E8155` `depth`; readers refuse deeper data (§6.3) |
| schema identifier | 486 bytes (§5.3) | `E8155` `schema`; readers refuse a longer `L` |

A reader also refuses a count larger than the bytes left in its row, multiplied by 8 only for a
list or keyed list whose elements are `Bool` or optional (each takes at least one bit), and a lookup
of more than 8,192 cells (§6.3).

A reader sizes no allocation by a count before §6 has checked that the count's bytes are present
(times 8 only for a list or keyed list of `Bool` or optional elements, §6.3). For a file of `n` bytes it allocates at most `n × S`
bytes, plus, when it refuses, what rendering the refusal's text allocates (the text and the buffers it outgrows), where `S` is a constant of the value's type fixed when the reader is generated: the largest,
over the elements the type can hold, of an element's in-memory size (what the target's allocator
charges for it, its size classes' rounding included) divided by the fewest bytes the format writes it in, a bit counting as 1/8 byte (so 8 times the size of an element written in one
bit, an absent optional element or a `Bool`, and the size of one written in one byte, are two of its
cases). It
finds repeated keys in time `O(n log n)` (never an unseeded hash). A C reader allocates nothing (`S` is 0); a value whose rows hold a `String`-, integer-, literal-union- or (over more than 512 members) enum-keyed collection, or a recursive type, takes from its caller a scratch, whose size its `ScratchSize` computes: at most four bytes per byte of the file plus 512 times the size of one level of its recursion stack (CODEGEN.md §8a.12 CBR-08). This document fixes no bound on a reader's stack; the C reader's is CODEGEN.md §8a.12's (CBR-07). No element of the encoding takes
less than one bit, so a byte holds at most eight elements.

---

## 8. Canonical form (BIN-26)

A reader refuses a file in which:

1. the magic, version, flag bits or the zero bytes of §5.2 differ, or `L` is 0 or exceeds 486;
2. `H`, a directory end, a `rowEnd` or a `keyEnd` is out of place: decreasing (a directory end not
   increasing strictly), past what holds it, or not where the content ends;
3. a checksum differs;
4. padding is not zero, or is longer than needed to reach a multiple of 8;
5. a byte follows the last chunk, a row's value ends before or after its `rowEnd`, or a string's
   length runs past its row;
6. a varint is longer than 10 bytes, exceeds 2^64 − 1, or is not minimal;
7. an integer or `Duration` is outside its type's range, a `Bool` or presence byte is not `00` or
   `01`, a float is NaN, infinite or negative zero, a string is not UTF-8;
8. a bit past the end of a bit set is set, or a value bit of a `none` field or result is set;
9. a presence bit of a `Never?` field or result is set (`neverPresent`, §6.3);
10. an ordinal, a case ordinal, a union selector or an arm is out of range, or the arm is `never`; or
    a code, in a coded ref or a coded table's key column, that no member of the id block holds;
11. a `bits` mask has a bit no member code holds, or exceeds 2^63 − 1;
12. the file's length exceeds §7's limit, or a count exceeds §7's limits or the bytes left (§7);
13. two keys are equal in a map, a nested table, a keyed list or a key column (two equal codes
    included);
14. the order is not the permutation that sorts the keys: along it, keys and codes increase strictly;
15. a keyed list's key column differs from its rows' key fields, or a coded table's from its rows'
    code fields;
16. the kind, the schema or the row count does not fit the value its reader reads, a coded table's
    row count included: it equals its id block's member count;
17. data nests deeper than 512 levels;
18. a literal union's base value whose wire is a string equal to one of its literals;
19. an integer lookup domain outside its parameter's type, or other than the reader's; a ref
    domain whose keys do not increase strictly, or that is other than the reader's (the target's
    entries, retired ones included);
20. a dependent value whose arm differs from the member a discriminant inside its record reads
    (§4.11);
21. a schema identifier that does not match WIRE.md §8.4's pattern;
22. a present value of a type application one of whose arguments reads `none` along a path inside its
    record (`noneArg`, §6.3).

Every other byte sequence is the encoding of exactly one value: each rule of §3-§5 leaves no choice
to the writer. A `@stable` field's values are unique among its table's entries, retired ones
included (LOCK.md §1, `E3102`), so a writer never writes two equal ones: in a coded table they are
the codes (item 13); a reader checks repeats only for a coded table's codes, and in a file `canon
build` did not write, `FindBy<F>` on a repeated value of any other `@stable` field gives the first row
in file order in every target (CODEGEN.md §5.9). A reader also refuses,
after decoding, what §6.1 and §6.3 refuse beyond this list: a row count outside its refinement
(`elementCount`), a ref naming no key of the file's own key column (`noEntry`) or no key of a table
whose id the reader holds (`unknownValue`), a value outside a refinement (CODEGEN.md §5.15), and, in TypeScript, an integer
outside ±(2^53 − 1) at a position that is not `bigint` (`tsUnsafe`) and the prefix readings of §6.4
(`headShort`, `wholeFile`, `notAttached`, `attachLength`, `fetchLength`).

---

## 9. The generated-file marker (BIN-27)

The marker of a binary data file is its first `26 + L` bytes, all within its first 512: the magic
(offset 0), the version (offset 8, any value), and at offset 24 the u16 `L` (1 to 486) followed by
`L` bytes matching the identifier pattern of WIRE.md §8.4. `canon build` overwrites an existing
`<v>.cbin` only when it carries this marker; otherwise the write is refused with `E8001`. A file
carrying the marker that no emit writes is a stray (CODEGEN.md §2.4, `E8029`, `W8030`); the package
a marker names is its identifier's. A reader of markers reads at most 512 bytes.

---

## 10. Versioning (BIN-28, NFR-03)

This document is format version 1, written `canon-bin/1` (`canon version` prints
`formats canon-fp v2, canon-bin/1, canon-vm/1, canon.lock v1`). A compiler writes exactly one
version, and its readers read only that one: a change to this document that
changes the bytes of some value of an unchanged shape is a new version, and every reader refuses the
other version's files until rebuilt. The fingerprint version is independent: `canon-fp` names the
shape, `canon-bin` the encoding; a new `canon-fp` changes every `$schema` and so refuses binary files
too.

---

## 11. Test vectors

Each vector is a file `canon build` writes for one value; offsets are hexadecimal; the files' SHA-256
are given. Identifiers are under `canon-fp v2` (FINGERPRINT.md §6): for a shape that reaches no coded
table, reads no dependent map's key, reads no type argument down a path from a parameter and applies
no dependent type, the v2 text is the v1 text with its first line `canon-fp v2`; Vectors 8-10 print their texts. The
source's packages are named `vec`, `flow` and `coded`, which the identifiers' name parts hold; each
package writes every value with `emit bin` and with `emit json`, in declaration order, so that
`flow.statuses`, the first value of its package's `emit json`, carries the package functions (§5.7).

```
package vec

enum Element @codes(UInt8) { FIRE = 1, WATER = 2, retired WIND = 3 }
enum Flag @codes(UInt32) { tradable = 1, droppable = 2, soulbound = 4 }
enum Side { left, right = "RIGHT" }

record Scalars { b: Bool  i: Int  i8: Int8  u16: UInt16  u64: UInt64  f: Float  f32: Float32  s: String  d: Duration  e: Element }
let scalars: Scalars = { b: true, i: -3, i8: -128, u16: 300, u64: 9223372036854775807, f: 0.1, f32: 1.5, s: "é", d: 90s, e: WATER }

record Opts {
  name: String
  hp: Int?
  alive: Bool?
  tags: [String?] = []
  flags: [Flag] where it.isUnique() = [] @json(bits)
  export fn hasHp(self) -> Bool { return hp != none }
}
let opts: Opts = { name: "a", hp: 7, tags: ["x", none], flags: [soulbound, tradable] }

variant Reward { item { id: String, count: Int = 1 }  gold { amount: Int }  nothing }
record Drop { main: Reward  alt: Reward? }
let drop: Drop = { main: item { id: "sword" }, alt: gold { amount: 50 } }

record Status {
  label: String
  next: [ref Status] = []
  export fn isTerminal(self) -> Bool { return next.isEmpty() }
  export fn weight(self, e: Element) -> Int { return e.code + next.len() }
}
let statuses: table Status = {
  open { label: "Open", next: [closed] }
  closed { label: "Closed" }
  retired stale { label: "Stale" }
}

record Cell { n: Int  sq: Int? }
let cells: table Cell = load("cells.json")   // c000 … c299: n = 0 … 299; sq = n² when n is a multiple of 3

record Misc { weights: {Element: Float32}  side: Side | "both" = "both"  sub: table Cell = {}  span: Duration? }
let misc: Misc = { weights: { FIRE: 0.5, WATER: 1.25 }, sub: { a { n: 1 }, b { n: -1, sq: 1 } }, span: 2s }

package flow                                  // WIRE.md §8.3
record Status {
  label: String
  next:  [ref Status] = []
  export fn isTerminal(self) -> Bool { return next.isEmpty() }
}
let statuses: stable table Status = {
  open   { label: "Open", next: [closed] }
  closed { label: "Closed" }
  retired stale { label: "Stale" }
}
export fn canTransition(from: ref Status, to: ref Status) -> Bool { return from.next.contains(to) }

package coded
record Badge  { code: UInt16 @stable  label: String }
let badges: stable table Badge = {
  founder { code: 1, label: "Founder" }  veteran { code: 2, label: "Veteran" }
  retired legacy { code: 3, label: "Legacy" }  champion { code: 7, label: "Champion" }
}
record Stream { index: Int32(0..) @stable }
let streams: stable table Stream = { main { index: 0 }  side { index: 5 } }
record Reward { badge: ref badges  extra: [ref badges] = []  stream: ref streams? }
let rewards: [Reward] = [ { badge: champion, extra: [founder, veteran], stream: side }, { badge: veteran } ]
```

### Vector 1: scalars (104 bytes, SHA-256 `155a3296b3c8025deb9b9ef2f4c61a0506951ead160a523ec0b4edddb579ae26`)

```
000000  89 43 4e 42 0d 0a 1a 0a                    magic
000008  01 00 00 00                                version 1
00000c  00 00 00 00                                kind 0 (value), flags 0, zero
000010  40 00 00 00                                head size 64
000014  01 00 00 00                                1 row
000018  14 00                                      schema length 20
00001a  76 65 63 2e 53 63 61 6c 61 72 73 40 61 31 38 37 34 63 66 37    "vec.Scalars@a1874cf7"
00002e  00 00                                      padding
000030  68 00 00 00  e3 23 76 0b                   directory: chunk 0 ends at 104, its CRC
000038  35 fa 42 19  00 00 00 00                   head CRC of bytes 00..37, zero
000040  22 00 00 00                                row 0 ends 34 bytes after the rowEnd table
000044  01                                         bit area: b = true
000045  05                                         i = -3 (svarint 5)
000046  ff 01                                      i8 = -128 (svarint 255)
000048  ac 02                                      u16 = 300
00004a  ff ff ff ff ff ff ff ff 7f                 u64 = 9223372036854775807
000053  9a 99 99 99 99 99 b9 3f                    f = 0.1
00005b  00 00 c0 3f                                f32 = 1.5
00005f  02 c3 a9                                   s = "é"
000062  a0 fe 0a                                   d = 90 000 ms (svarint 180 000)
000065  01                                         e = WATER (ordinal 1)
000066  00 00                                      padding
```

### Vector 2: a record with optionals, a bits list and a stored Bool (80 bytes, SHA-256 `a855311240d3833dcc0162318ae4a099afac435f6e3e6fd814bb4815dfe02bea`)

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00 00 00 00 00 40 00 00 00 01 00 00 00    header: kind 0, head 64, 1 row
000018  11 00 76 65 63 2e 4f 70 74 73 40 38 64 34 62 32 37 32 31 00 00 00 00 00    "vec.Opts@8d4b2721", padding
000030  50 00 00 00  e7 21 98 a7                   chunk 0 ends at 80, CRC
000038  a2 7b b0 99  00 00 00 00                   head CRC
000040  09 00 00 00                                row 0: 9 bytes
000044  09                                         bit area: bit 0 hp present, bit 1 alive present (0),
                                                   bit 2 alive's value (0), bit 3 $hasHp = true
000045  01 61                                      name = "a"
000047  0e                                         hp = 7
000048  02 01 01 78                                tags: 2 elements, presence bits 0b01, "x"
00004c  05                                         flags: tradable (1) | soulbound (4)
00004d  00 00 00                                   padding
```

### Vector 3: variants (80 bytes, SHA-256 `7ccbd269dcf4791a35dea1c97a0ee397d75841f64151f737046fc75eb9a69637`)

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00 00 00 00 00 40 00 00 00 01 00 00 00    header
000018  11 00 76 65 63 2e 44 72 6f 70 40 36 31 31 37 64 62 36 30 00 00 00 00 00    "vec.Drop@6117db60", padding
000030  50 00 00 00  18 ac a1 a3                   chunk 0 ends at 80, CRC
000038  fe 84 82 3d  00 00 00 00                   head CRC
000040  0b 00 00 00                                row 0: 11 bytes
000044  01                                         bit area: alt present
000045  00                                         main: case 0 (item); item has an empty bit area
000046  05 73 77 6f 72 64                          id = "sword"
00004c  02                                         count = 1 (the default, written)
00004d  01                                         alt: case 1 (gold)
00004e  64                                         amount = 50
00004f  00                                         padding
```

### Vector 4: a table with keys, a retired entry, a stored Bool and a lookup (176 bytes, SHA-256 `76ba13968c56601137f6903c24ccdb395d0145898789b5643ca4e08447b4c8ef`)

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00        magic, version
00000c  03 00 00 00                                kind 3 (table), flags 0
000010  78 00 00 00                                head size 120
000014  03 00 00 00                                3 rows
000018  13 00 76 65 63 2e 53 74 61 74 75 73 40 31 36 35 30 30 39 66 33 00 00 00    "vec.Status@165009f3", padding
000030  b0 00 00 00  1d e0 41 48                   chunk 0 ends at 176, CRC
000038  04 00 00 00  0a 00 00 00  0f 00 00 00      key ends 4, 10, 15
000044  6f 70 65 6e 63 6c 6f 73 65 64 73 74 61 6c 65    "open" "closed" "stale"
000053  00 00 00 00 00                             padding
000058  01 00 00 00  00 00 00 00  02 00 00 00      order: closed (row 1), open (0), stale (2)
000064  00 00 00 00                                padding
000068  04 00 00 00 00 00 00 00                    retired bits: row 2; padding
000070  c1 ba 44 21  00 00 00 00                   head CRC
000078  11 00 00 00  1d 00 00 00  28 00 00 00      row ends 17, 29, 40
000084  00                                         open: bit area, $isTerminal = false
000085  04 4f 70 65 6e                             label "Open"
00008a  01 06 63 6c 6f 73 65 64                    next: 1 key, "closed"
000092  04 06 08                                   $weight cells for FIRE, WATER, WIND: 2, 3, 4
000095  01 06 43 6c 6f 73 65 64 00 02 04 06        closed: true, "Closed", next [], 1 2 3
0000a1  01 05 53 74 61 6c 65 00 02 04 06           stale: true, "Stale", next [], 1 2 3
0000ac  00 00 00 00                                padding
```

### Vector 5: a chunked table and its index (6,016 bytes, SHA-256 `3f90dfa16f10865e68dedf02936e17358e2bb9984f928992a7b46748de924313`)

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00 03 00 00 00    magic, version, kind 3
000010  80 0e 00 00                                head size 3 712
000014  2c 01 00 00                                300 rows: 2 chunks
000018  11 00 76 65 63 2e 43 65 6c 6c 40 39 64 34 62 36 64 37 39 00 00 00 00 00    "vec.Cell@9d4b6d79", padding
000030  20 16 00 00  10 ff 3b 09                   chunk 0 (rows 0-255) ends at 0x1620, CRC
000038  80 17 00 00  ac 89 43 e5                   chunk 1 (rows 256-299) ends at 0x1780, CRC
000040  04 00 00 00  08 00 00 00  …  b0 04 00 00   300 key ends: 4, 8, …, 1200
0004f0  63 30 30 30 63 30 30 31 …  63 32 39 39     "c000" "c001" … "c299"
0009a0  00 00 00 00  01 00 00 00  …  2b 01 00 00   order 0 … 299 (keys already sorted)
000e50  00 × 38  00 00                             retired bits (none), padding
000e78  47 11 bf aa  00 00 00 00                   head CRC
000e80  03 00 00 00  05 00 00 00  07 00 00 00  0a 00 00 00 …   chunk 0: 256 row ends
001280  01 00 00 | 00 02 | 00 04 | 01 06 12 | 00 08 | …       rows 0-4: {0, sq 0} {1} {2} {3, sq 9} {4}
00161a  01 fe 03 82 f8 07                          row 255: {255, sq 65 025}; chunk 0 needs no padding
001620  03 00 00 00  06 00 00 00 …                 chunk 1: 44 row ends
0016d0  00 80 04 | 00 82 04 | 01 84 04 88 90 08 | …          rows 256-258
00177b  00 d6 04  00 00                            row 299, padding to 0x1780
```

### Vector 6: a map, a literal union, a nested table, an optional Duration (96 bytes, SHA-256 `bcd66996cd5aa8a4a3ae861a143abce372744e35848fe0b4ee0e51baf5885fb1`)

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00 00 00 00 00 40 00 00 00 01 00 00 00    header
000018  11 00 76 65 63 2e 4d 69 73 63 40 32 66 30 39 37 32 30 30 00 00 00 00 00    "vec.Misc@2f097200", padding
000030  60 00 00 00  0c 91 cb 49                   chunk 0 ends at 96, CRC
000038  ca fa 82 be  00 00 00 00                   head CRC
000040  1a 00 00 00                                row 0: 26 bytes
000044  01                                         bit area: span present
000045  02 00 01                                   weights: 2 keys, FIRE, WATER
000048  00 00 00 3f  00 00 a0 3f                   values 0.5, 1.25
000050  01                                         side: literal 1 ("both")
000051  02 00 01 61 01 62                          sub: 2 entries, no retired, keys "a", "b"
000057  00 02                                      a: sq none, n = 1
000059  01 01 02                                   b: sq present, n = -1, sq = 1
00005c  a0 1f                                      span = 2 000 ms
00005e  00 00                                      padding
```

### Vector 7: package functions, `$fns` (216 bytes, SHA-256 `5d4277ecaf8976c9febce56954d17af651b1ffdaad97c99372052cadd052c162`)

`flow.statuses`, the first value of its package's `emit json`, carries `canTransition` (`$schema`
`flow.Status@ef8c2811`; its text is FINGERPRINT.md vector 9 with the first line `canon-fp v2`). The
domains of `from` and `to` are the keys in increasing order (§4.12): `closed`, `open`, `stale`.

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00        magic, version
00000c  03 01 00 00                                kind 3 (table), flags 1: package functions
000010  a8 00 00 00                                head size 168
000014  03 00 00 00                                3 rows
000018  14 00 66 6c 6f 77 2e 53 74 61 74 75 73 40 65 66 38 63 32 38 31 31 00 00    "flow.Status@ef8c2811", padding
000030  d8 00 00 00  9e 7b f3 1b                   chunk 0 ends at 216, CRC
000038  04 00 00 00  0a 00 00 00  0f 00 00 00      key ends 4, 10, 15
000044  6f 70 65 6e 63 6c 6f 73 65 64 73 74 61 6c 65    "open" "closed" "stale"
000053  00 00 00 00 00                             padding
000058  01 00 00 00  00 00 00 00  02 00 00 00      order: closed, open, stale
000064  00 00 00 00                                padding
000068  04 00 00 00 00 00 00 00                    retired: stale; padding
000070  28 00 00 00                                package functions: one row, 40 bytes
000074  03 06 63 6c 6f 73 65 64 04 6f 70 65 6e 05 73 74 61 6c 65    canTransition, `from`: 3 keys, closed, open, stale
000087  03 06 63 6c 6f 73 65 64 04 6f 70 65 6e 05 73 74 61 6c 65    `to`: the same 3 keys
00009a  08 00                                      9 Bool cells, `from` slowest: only open→closed (cell 3: from 1, to 0)
00009c  00 00 00 00                                padding
0000a0  42 54 db cd  00 00 00 00                   head CRC
0000a8  0e 00 00 00  17 00 00 00  1f 00 00 00      row ends 14, 23, 31
0000b4  00 04 4f 70 65 6e 01 06 63 6c 6f 73 65 64  open: $isTerminal false, "Open", next ["closed"]
0000c2  01 06 43 6c 6f 73 65 64 00                 closed: true, "Closed", []
0000cb  01 05 53 74 61 6c 65 00                    stale: true, "Stale", []
0000d3  00 00 00 00 00                             padding
```

### Vector 8: a coded table with a retired entry (176 bytes, SHA-256 `fc33f7aea2db21077ceccf819a9ea9ab9d84b026b3236337068cf609851b866f`)

`coded.badges`. Its `canon-fp v2` text (283 bytes, SHA-256 `4f099d903ae5cff5130aef8000deda53460a94393a5d6022e19917cd1cd788e3`):

```
canon-fp v2
root table(@0,@1)
type @0 record params=0
  field ["code"] UInt16 opt=0 none=- unit=- enc=-
  field ["label"] String opt=0 none=- unit=- enc=-
type @1 id codes=UInt16
  member "founder" code=1
  member "veteran" code=2
  member "legacy" code=3
  member "champion" code=7
```

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00 03 00 00 00    magic, version, kind 3, flags 0
000010  78 00 00 00  04 00 00 00                   head size 120, 4 rows (= the id block's 4 members)
000018  14 00 63 6f 64 65 64 2e 42 61 64 67 65 40 34 66 30 39 39 64 39 30 00 00    "coded.Badge@4f099d90", padding
000030  b0 00 00 00  f6 86 df a4                   chunk 0 ends at 176, CRC
000038  01 00 00 00 00 00 00 00                    key column (codes, i64): 1
000040  02 00 00 00 00 00 00 00  03 00 00 00 00 00 00 00    2, 3
000050  07 00 00 00 00 00 00 00                    7; no key is written
000058  00 00 00 00  01 00 00 00  02 00 00 00  03 00 00 00    order: rows 0-3 (codes ascending)
000068  04 00 00 00 00 00 00 00                    retired: row 2 (legacy); padding
000070  2c 07 d5 32  00 00 00 00                   head CRC
000078  09 00 00 00  12 00 00 00  1a 00 00 00  24 00 00 00   row ends 9, 18, 26, 36
000088  01 07 46 6f 75 6e 64 65 72                 founder: code 1 (its @stable field), "Founder"
000091  02 07 56 65 74 65 72 61 6e                 veteran: 2, "Veteran"
00009a  03 06 4c 65 67 61 63 79                    legacy (retired): 3, "Legacy"
0000a2  07 08 43 68 61 6d 70 69 6f 6e              champion: 7, "Champion"
0000ac  00 00 00 00                                padding
```

### Vector 9: a coded table with a signed code (112 bytes, SHA-256 `740f5a45cb27416c30639cc062e47a140e76d35c7496bfc40cdbfaf15e45732b`)

`coded.streams`. `canon-fp v2` text (173 bytes, SHA-256 `3aa857e5abd8be45485f0117d0de54c8917411ff7aef2efcca4326dc80ff58dc`):

```
canon-fp v2
root table(@0,@1)
type @0 record params=0
  field ["index"] Int32 opt=0 none=- unit=- enc=-
type @1 id codes=Int32
  member "main" code=0
  member "side" code=5
```

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00 03 00 00 00    kind 3
000010  60 00 00 00  02 00 00 00                   head size 96, 2 rows
000018  15 00 63 6f 64 65 64 2e 53 74 72 65 61 6d 40 33 61 61 38 35 37 65 35 00    "coded.Stream@3aa857e5", padding
000030  70 00 00 00  b7 9b b4 4c                   chunk 0 ends at 112, CRC
000038  00 00 00 00 00 00 00 00  05 00 00 00 00 00 00 00    codes 0, 5
000048  00 00 00 00  01 00 00 00                   order 0, 1
000050  00 00 00 00 00 00 00 00                    retired: none; padding
000058  17 4f 05 4c  00 00 00 00                   head CRC
000060  01 00 00 00  02 00 00 00                   row ends 1, 2
000068  00                                         main: index 0 (svarint)
000069  0a                                         side: index 5 (svarint 10)
00006a  00 00 00 00 00 00                          padding
```

### Vector 10: refs into coded tables (88 bytes, SHA-256 `2453059abeaafcf0ef7111bb5c3db7d12e1881d1df09915c87f410ca2262dce5`)

`coded.rewards`. `canon-fp v2` text (413 bytes, SHA-256 `3e78d9de4e86d44477930a82d180314cbce66256bce1a51b0e2de3422c09a8d5`):

```
canon-fp v2
root list(@0)
type @0 record params=0
  field ["badge"] ref(@1) opt=0 none=- unit=- enc=-
  field ["extra"] list(ref(@1)) opt=0 none=- unit=- enc=-
  field ["stream"] ref(@2) opt=1 none=null unit=- enc=-
type @1 id codes=UInt16
  member "founder" code=1
  member "veteran" code=2
  member "legacy" code=3
  member "champion" code=7
type @2 id codes=Int32
  member "main" code=0
  member "side" code=5
```

```
000000  89 43 4e 42 0d 0a 1a 0a 01 00 00 00 01 00 00 00    kind 1 (list)
000010  40 00 00 00  02 00 00 00                   head size 64, 2 rows
000018  15 00 63 6f 64 65 64 2e 52 65 77 61 72 64 40 33 65 37 38 64 39 64 65 00    "coded.Reward@3e78d9de", padding
000030  58 00 00 00  22 50 08 ce                   chunk 0 ends at 88, CRC
000038  cd 87 1b ab  00 00 00 00                   head CRC
000040  06 00 00 00  09 00 00 00                   row ends 6, 9
000048  01                                         row 0 bit area: stream present
000049  07                                         badge = champion: code 7 (UInt16: uvarint)
00004a  02 01 02                                   extra: 2 refs, founder (1), veteran (2)
00004d  0a                                         stream = side: code 5 (Int32: svarint 10)
00004e  00                                         row 1 bit area: stream none
00004f  02                                         badge = veteran
000050  00                                         extra: []
000051  00 00 00 00 00 00 00                       padding
```

---

## 12. Diagnostics

| Code | Severity | Trigger |
|---|---|---|
| E8151 | error | §4.13 (`zeroSize`, and the forms WIRE.md §5.9 refuses) |
| E8154 | error | §6 (a reader's or `canon decode`'s refusal: one variant per step) |
| E8155 | error | §5.3, §7 |

Messages are defined in [ERRORS.md](ERRORS.md).
