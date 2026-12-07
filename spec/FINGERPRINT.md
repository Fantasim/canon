# Canon schema fingerprint

Status: **normative** companion of [SPEC.md](../SPEC.md) v0.1 (§14.4). Defines the `$schema`
identifier of every data file, the canonical shape serialization `canon-fp v2` it is hashed from,
and test vectors.

Owned AUDIT items: EMT-01, EMT-02, NFR-03 (fingerprint versioning), GEN-01 (the fingerprint in the
goldens).

Related documents: [WIRE.md](WIRE.md) (the wire mapping the fingerprint describes, and the JSON
string encoding used below), CODEGEN.md (loaders compile the identifier in and compare it),
TYPES.md (aliases, dependent types, parameterised records).

---

## 1. Purpose

A generated loader must refuse a data file written for another shape: a renamed wire key, a changed
unit or a new field would otherwise load silently wrong. The fingerprint is a hash of everything
that decides how the data wire (WIRE.md §5) of one value must be decoded, and of nothing else.
Values never affect it.

A binary data file (BINARY.md) carries the same identifier and is refused on the same comparison:
the fingerprint covers every fact its encoding reads (BINARY.md §2), so there is no second
fingerprint.

---

## 2. The `$schema` identifier

### 2.1 Format

```
<name>@<hash>
```

- `<hash>` is the first 8 characters of the lower-case hexadecimal SHA-256 of the value's
  `canon-fp v2` text (§4), taken over its UTF-8 bytes.
- `<name>` is defined in §2.2.
- The whole identifier matches `^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+@[0-9a-f]{8}$`
  (the JSON marker of WIRE.md §8.4).

Example: `pipeline.Potion@4a455977`.

### 2.2 The name part

Let `T` be the declared type of the emitted value, aliases expanded.

1. If `T` is `U?`, let `T = U`.
2. If `T` is `[U]`, `[U] keyed by f`, `table U` or `stable table U`, let `T = U`; then if `T` is
   `V?`, let `T = V`. (One level only: `[[Reward]]` stops at `[Reward]`.)
3. If `T` is a record (a parameterised record counts, by its name), a variant or an enum, `<name>`
   is its package-qualified Canon name: `pipeline.Potion`, `teamboard.Status`,
   `sovcommon.roles.Role` (for `let assigneeMinRole: Role` in package `teamboard`).
4. Otherwise `<name>` is `<emitting package>.<value name>`: `let anchors: [Int]` in
   `balance.parity` gives `balance.parity.anchors`.

The name part is for people reading the file. The hash is computed without any Canon type name.

### 2.3 Comparison

A generated loader has the full identifier of its value compiled in and compares it byte for byte
with the file's `$schema` before reading anything else. On a mismatch it refuses the file and names
both identifiers (CODEGEN.md). Two consequences:

- renaming a record type changes the identifier (through its name part) and so requires the
  runtime to be rebuilt, which it must be anyway since the generated class name changed;
- two values with the same shape and the same name part share an identifier, which is correct:
  one loader reads both.

---

## 3. What the fingerprint covers (EMT-01, EMT-02)

| Included | Excluded |
|---|---|
| the value's container: list, keyed list (and the key field's wire path), table, map, optional | Canon names of fields, cases, members, types and values (EMT-02: wire names only) |
| for each record and case field, in declaration order: its wire key path, its type, optionality, `none` encoding, `inline`, the templates and slot count of `@json(pairs:)`, the wire unit of its `Duration`s, `@json(int)` / `@json(bits)` | doc comments, `@since`, `@deprecated` (a deprecated field is still covered as a field) |
| scalar types exactly (`Int` vs `Int32`, `Float` vs `Float32`) | refinements, ranges, regexes, `where` predicates (except the slot count a `@json(pairs:)` list takes from its upper length bound) |
| enum members' wire values, in declaration order, retired included; `@codes` codes and code type; whether the wire holds codes (`@json(codes)`) | defaults (every default is written in data files) |
| variant tag key and cases' wire names, in order, retired included, with their fields | `retired` flags of members, cases and entries; table entries and their keys (data), except a coded table's keys and codes (below, left) |
| `$` keys of export functions and the wire type of their results (and argument domains, as map keys) | translated export functions and every function body |
| `$fns` of the package, in the file that carries it | `input` fields (not on the wire); record and package `check`s and `warn`s |
| dependent types: every argument the application gives, which of them the branch depends on, the discriminant path, and each branch's wire type; a type function without a `match`: its expansion, and the arguments it gives that can read `none` (§4.4) | `stable` (a stable table has the same wire as a table), `ordered`, `@reload`, `@cpp`, `@go`, `@ts`, `@files`, views, translations |
| key types of maps and refs (`String`, `Int`, an enum, a coded table's id) | the target collection of a `ref` (only its key's wire type matters to the decoder), except a coded table's id (left) |
| record parameters (their count) and how each application binds them | asset roots and extensions (an asset is a `String` on the wire) |
| types of other packages reached from the value (visited like local ones) | the data of other packages (for example which event has which `param`) (a binary file carries each dependent value's arm, BINARY.md §4.11; only a `types` decoder holds it, CODEGEN.md §5.13) |
| a coded table's id (LOCK.md §1): its entries' keys and codes, retired included, in code order, and the code's integer type, for the table and for every `ref` into it (DECISIONS 621) | entry order, and the keys of a `local` coded table (it has no id) |

The fingerprint is **structural**: it is computed from the type graph reachable from the value,
across packages, with recursive types handled by numbering (§4.3).

---

## 4. The serialization `canon-fp v2`

### 4.1 Text

- UTF-8. Each line ends with LF (`\n`), the last one included. No blank lines, no trailing spaces.
- Indentation is exactly 2 spaces per level.
- `<jstr>` is a JSON string encoded as in WIRE.md §7.3 (`"dwID"`, `"series-1"`, `"$isStrong"`).
- `<path>` is a JSON array of `<jstr>` written with no spaces: `["dwID"]`, `["legacy","reqMp"]`.
- Integers are canonical decimal.

### 4.2 Grammar

```
fp        = "canon-fp v2" LF
            "root " type LF
            { "fn " jstr " " type LF }                      (* package $fns, §4.5 *)
            { block } ;

block     = "type @" N " " ( recordHead | variantHead | enumHead | idHead ) LF { line } ;
recordHead  = "record params=" N ;
variantHead = "variant tag=" jstr ;
enumHead    = "enum wire=" ( "string" | "code" ) " codes=" ( "-" | intType ) ;
idHead      = "id codes=" intType ;                         (* a coded table's id, §4.5 *)

line      = "  " field                                      (* in a record block *)
          | "  " fnLine                                     (* in a record block *)
          | "  case " jstr LF { "    " field | "    " fnLine }   (* in a variant block *)
          | "  member " jstr " code=" ( "-" | integer ) LF ; (* in an enum or id block; an id block's code is an integer *)

compactJson = (* the marker's JSON, compact form of WIRE.md §7.4 *) ;
field     = "field " ( path | "inline" | pairs ) " " type
            " opt=" ( "0" | "1" )
            " none=" ( "-" | "null" | compactJson )
            " unit=" ( "-" | "ms" | "s" | "m" | "h" | "d" )
            " enc=" ( "-" | "int" | "bits" ) LF ;
fnLine    = "fn " jstr " " type LF ;
pairs     = "pairs(" jstr "," jstr "," N ")" ;               (* @json(pairs:), §4.5 *)

type      = scalar
          | "@" N [ "<" source { "," source } ">" ]         (* named type, with parameter bindings *)
          | "list(" type ")"
          | "keyed(" path "," type ")"
          | "table(" type [ "," "@" N ] ")"                 (* the second: a coded table's id block, §4.4 *)
          | "map(" type "," type ")"
          | "opt(" type ")"
          | "ref(" type ")"                                 (* ref(@N): a ref into a coded table, @N its id block *)
          | "union(" type { "," jstr } ")"
          | "dep(" source { "," source } ";" "param" N [ path ] { "," jstr "=" type } ")"   (* the application's arguments; after ";" the scrutinee and the arms, where "param" N is the type function's parameter N, §4.4 *)
          | "nn(" source { "," source } ";" type ")"        (* a type function without a match given arguments that can read none: those arguments, then its expansion, §4.4 *)
          | "never" ;
source    = "field" path | ( "param" N | "key(" N ")" ) [ path ] ;   (* key(N): a dependent map's key, by depth; the path read down from it, written only when non-empty, §4.4 *)
scalar    = "Bool" | "Int" | "Int8" | "Int16" | "Int32" | "UInt8" | "UInt16" | "UInt32" | "UInt64"
          | "Float" | "Float32" | "String" | "Duration" ;
intType   = "Int8" | "Int16" | "Int32" | "Int" | "UInt8" | "UInt16" | "UInt32" | "UInt64" ;
N         = "0" | nonZeroDigit { digit } ;
```

Single spaces separate every token shown with a space; there are no other spaces, except inside
JSON strings.

### 4.3 Numbering (recursive and cross-package types)

Named types (records, parameterised records, variants, enums) and the ids of coded tables are replaced by `@N`. Numbers are
given by a depth-first **pre-order** walk:

```
next = 0
walk(type):                       # left to right through the type expression
  named type R:
    if R has no number: number[R] = next; next = next + 1; walkBody(R)
  table(T,@N) of a coded table C: walk(T); then the id of C, as below
  ref(@N) into a coded table C, or the id of C:
    if the id of C has no number: number[id C] = next; next = next + 1; walkBody(id C)
  otherwise: walk each sub-type, left to right (map key before value, union base before literals,
             dep branches in order, parameter bindings are not types)
walkBody(record):  for each field (non-input, declaration order): walk(field type)
                   for each $ function (declaration order): walk(its wire type, §4.5)
walkBody(variant): for each case in order: its fields, then its $ functions
walkBody(enum):    nothing
walkBody(id):      nothing
```

The walk starts with the `root` type, then each package `fn` line's type, in order. Blocks are
printed in increasing `N`, after the `root` and `fn` lines. A type met again (recursion, or a second
use) is only referenced. Aliases are expanded first and never numbered. Types of other packages are
numbered like local ones. A coded table's id is one block, numbered at its first meeting, whether that is the table itself or a ref into it; every later meeting references it.

### 4.4 Types

| Canon | `type` |
|---|---|
| `Bool`, `Int`, sized integers, `Float`, `Float32`, `String`, `Duration` | the scalar name; refinements dropped (`Int(1..=100_000)` → `Int`, `UInt32(1..)` → `UInt32`) |
| alias | its expansion (`type Penya = Int(0..)` → `Int`; `type Layout = String(/…/)` → `String`) |
| a type function without a `match` applied to arguments (`SK(k)`) | its expansion (TYPES.md §11.4, §13.1), each source in it that reads one of the function's parameters written as the argument the application gives that parameter: the argument's source, then the argument's path followed by the path read in the expansion (`{w in ws: F(w.ev)}` with `type F(e: Ev) = [U(e.x)]` reads `key(0)["ev","x"]`), a key's depth counting also the expansion's dependent maps that hold the source (`{e in evs: G(e)}` with `type G(p: Ev) = {i in ins: T(p)}` reads `key(1)`). When the application gives arguments that can read `none` (a path ending on an optional field, TYPES.md §11.1), it is `nn(<s0>,…;T)`: those arguments' sources in parameter order, written as above, the application's own before those of the application its expansion is, then the expansion `T`, which `none` in one of them makes `Never` (TYPES.md §11.6, DECISIONS 685): `w: P(o)?` with `type P(k: Ko) = Int` and `o: ref outs?` is `nn(field["o"];Int)`, where `o: ref outs` gives `Int` |
| asset | `String` |
| record, variant, enum | `@N` |
| a case of a variant used as a type (`Shape.box`) | `case(@N,"<case wire tag>")`: the variant's number and the case's wire tag (DECISIONS 219) |
| parameterised record applied to arguments | `@N<s1,…>`, one `source` per parameter: `field<path>` when the argument is an earlier field of the enclosing record, `param<i>` when it is the enclosing record's `i`-th parameter (from 0), `key(<d>)` when it is the key of a dependent map: `d` counts the dependent maps between the argument and that map, `0` when it is the innermost dependent map holding the argument. An argument read down a path from a parameter or a key writes that wire path after its source: `param0["x"]`, `key(0)["x"]` for `R(e.x)`; an argument that is the parameter or key itself writes none |
| `[T]` | `list(T)` |
| `[T] keyed by f` | `keyed(<wire path of f>,T)` |
| `table T`, `stable table T` | `table(T)`; a coded table (LOCK.md §1) `table(T,@N)`, `@N` its id block (§4.5); a `local` coded table `table(T)` |
| `{K: V}` | `map(K,V)` |
| `{e in c: T(e)}` | `map(R,T')`: `R` what `ref c` gives (below), `T'` reading `e` as `key(0)`; inside nested dependent maps, a value that reads the binder of the `d`-th map out from the innermost holding it writes `key(d)` (TYPES.md §11.5): `{e in evs: {i in ins: T(e)}}` is `map(ref(String),map(ref(String),T'))` with `T'` reading `key(1)`, `T(i)` would read `key(0)`. A binder's name is never written: renaming one changes nothing (TYPES.md §11.6) |
| `T?` nested in a type | `opt(T)`; a field's own outer `?` is written `opt=1` instead |
| `ref c` | `ref(K)`: `K` is `String` for tables and define tables; for a keyed list, the key field's type (`ref(Int)` for `nodes: [TalentNode] keyed by id` with `id: Int(0..)`). When that key type is an enum, it is walked and numbered like any named type (`ref(@N)`, with its block): its wire values decide how the key decodes. A ref into a coded table is `ref(@N)`, `@N` the table's id block (§4.5), wherever it stands (a field, a list element, a map key or value, a dependent map's domain, a lookup's domain, a dependent arm, a key field); a ref into a `local` coded table is `ref(String)` |
| `A \| "lit1" \| "lit2"` | `union(A,"lit1","lit2")`, literals in source order |
| dependent type, e.g. `Param(eventType)` | `dep(<s0>,<s1>,…;param<d><path>,"<m1>"=T1,…)`: first every argument the application gives, in parameter order, each a `source` written as in a parameterised record's bindings (`field["eventType"]`, `param0`, `key(0)`, `key(1)["x"]` for `T(e.x)` inside `{e in evs: {i in ins: …}}`); after `;` the type function's own scope, where `param<i>` is its `i`-th parameter (from 0), the `i`-th argument before `;`, in every source (the scrutinee, a parameterised record's bindings and a nested `dep`'s arguments in an arm, whose own `;` opens its function's scope): first the scrutinee, `param<d>` the parameter it is rooted at, then the wire path from that parameter to the discriminant, written only when non-empty (`param0["param"]` for `match e.param`; `param0` when the parameter itself is the discriminant); then one arm per member of the discriminant's enum in declaration order (retired included), keyed by the member's wire value (`"false"`, `"true"` for a `Bool` discriminant); a `Never` arm is `never`. With `type T(e: Ev) = match e.k { one => Int, two => String }` and `type F(a: Ev, b: Ev) = match a.k { one => T(b), two => String }`, `F(e, i)` inside `{e in evs: {i in ins: …}}` is `dep(key(1),key(0);param0["k"],"one"=dep(param1;param0["k"],"one"=Int,"two"=String),"two"=String)`. A parameter's name is never written: renaming one changes nothing |
| `Never` | `never` |
| `Define` (element of `load.defines`) | none: refused (§8) |

### 4.5 Fields, members and `$` functions

- **Field line**: `path` is the field's wire key path (one element, or several with `@json(path:)`),
  or the word `inline` for a `@json(inline)` field, or `pairs("<k template>","<v template>",N)`
  for a `@json(pairs:)` field (WIRE.md §5.14): the two templates as written, `{i}` included, and
  the number of slots `N`. `type` is its type without the outer `?`; for a `pairs` field it is
  `list(@M)`, and the element record's block is printed as usual (its fields' `unit=` and `enc=`
  decide how slot values are read; their own key names are printed but unused by this field).
- `opt=1` when the field's type is optional (outer `?`), else `0`.
- `none=` is `-` when `opt=0`; else `null`, or the compact JSON of the `@json(none:)` marker
  (WIRE.md §7.4): `none=-1`, `none=""`, `none={}`, `none=0`.
- `unit=` is `-` when the field's type holds no `Duration` outside named types; else the wire unit,
  **explicitly `ms` by default** (so adding `@json(unit: ms)` changes nothing).
- `enc=` is `int` for `@json(int)`, `bits` for `@json(bits)`, else `-`.
- **Enum**: `wire=code` with `@json(codes)`, else `wire=string`; `codes=` the `@codes` integer type
  or `-`; one `member` line per member, in declaration order, retired included: its wire string and
  its code (or `-`).
- **Id** (a coded table, LOCK.md §1): `codes=` the code field's integer type (aliases expanded, refinements dropped); one `member` line per entry, retired included, in ascending code order (never entry order): its key, as `$id` writes it, and its code in canonical decimal.
- **Variant**: `tag=` the tag key (`"kind"` by default); one `case` line per case with its wire name,
  its field lines and `fn` lines indented 4 spaces.
- **`$` functions** (WIRE.md §5.11): one `fn` line per non-translated export function of the record
  or case, in declaration order, after its fields: the JSON key (`"$isStrong"`) and the wire type of
  what is stored: the result type for no parameters, and `map(A1,map(A2,…R))` with one `map` level
  per finite parameter (the parameter's type as the key type; an integer parameter's type is printed without its range, as §3 leaves refinements out) otherwise.
- **Package functions**: when the value's data file carries `$fns`, one `fn` line per package
  export function after the `root` line, keyed by the function's Canon name (the key it has in
  `$fns`), with the same wire type rule.

### 4.6 Hash

`hash = lower-case hex of SHA-256(UTF-8 bytes of the whole text, final LF included)`, truncated to
its first 8 characters. 32 bits are enough: the question a loader asks is "is this the shape I was
built for", not "which of millions of shapes is this".

---

## 5. What changes the hash

| Edit | Hash changes? |
|---|---|
| rename a field that has `@json("…")` | no |
| rename a field without `@json`, or add `@json(case: snake)` to its record | yes (its wire name changes) |
| rename a record, variant or enum | no (the name part of `$schema` changes) |
| reorder fields, add or remove a field, change a field's type | yes |
| `Int(1..=100)` → `Int(0..)`, change a regex or a `where` | no, unless it moves its function between lookup and translation (SPEC §9.4): a `$` key comes or goes |
| `Int` → `Int32`, `Float` → `Float32` | yes |
| `T` → `T?`, or change `@json(none:)` | yes |
| `@json(unit: s)` → `@json(unit: ms)` | yes |
| add `@json(unit: ms)` to a `Duration` field that had none | no |
| change a default, a doc comment, a check, a view, a translation | no |
| add an enum member or variant case | yes |
| retire an enum member, a case or a table entry | no |
| add a table entry | no; yes for a coded table (its id block gains a member) |
| add an `export fn isX(self) -> Bool` | yes (a new `$` key) |
| add a translated `export fn`, or change any function body | no |
| a function's finite parameters cross 8 192 combinations | yes: its class changes (SPEC §9.4) and its `$` key comes or goes |
| change a `ref items` into a `ref monsters` (both keyed by strings) | no, unless either table is coded |
| rename the binder of a dependent map | no |
| make a value nested in dependent maps read another map's binder (`T(e)` → `T(i)` in `{e in evs: {i in ins: …}}`) | yes |
| make a value read another argument through a type function without a `match` (`SK(a)` → `SK(b)` in `R(a, b)`) | yes |
| write a type function without a `match` given an argument that can read `none` in place of its expansion (`w: Int?` → `w: P(o)?` with `o: ref outs?`) | yes |
| change the path a type argument reads down from a parameter or a key (`T(e)` → `T(e.x)`) | yes |
| change which value a dependent type's non-discriminant argument reads (`F(e, i)` → `F(e, e)` in `{e in evs: {i in ins: …}}`, `F(a, b)` → `F(a, a)` in `R(a, b)`) | yes |
| add an `input` field | no |
| `table` → `stable table`, add `@reload` | no, unless the table becomes coded |
| change a `@json(pairs:)` template, or the list's upper length bound (the slot count) | yes |
| add `@stable` to an integer field of a stable table's record (the table becomes coded) | yes |
| change a coded table's code type (`UInt8` → `UInt16`) | yes |
| move an entry of a coded table to another file, or reorder its entries | no (its id lists members in code order) |

A refinement is outside the hash: a file built before a refinement narrowed keeps a matching `$schema`, and its loader refuses each value outside the narrower refinement at its path and accepts the rest (CODEGEN.md §5.15); widening one keeps every older file valid.

---

## 6. Versioning (NFR-03)

- The first line names the algorithm: `canon-fp v2`. Any change to this document that changes the text for some type, and any change to WIRE.md that changes the data wire for an unchanged shape, requires a new version line (`canon-fp v3`). Every hash then changes, so every runtime refuses every data file until rebuilt: such a change ships only in a major compiler release, or in a minor one while the major is 0.
- `canon-fp v1` was the text of compilers 0.1 to 0.4. `canon-fp v2` (compiler 0.5, DECISIONS 621, 682, 683, 685) adds a coded table's id block (§4.2-§4.5), writes the key of a dependent map with its depth, `key(N)` where v1 wrote `key`, writes the path a type argument reads down from a parameter or a key after its source (§4.4), and writes every argument of a dependent type's application, then its scrutinee as the type function's parameter and path (`dep(<s0>,…;param<d><path>,…)` where v1 wrote `dep(<source>,<path>,…)`, §4.2, §4.4), and writes a type function without a `match` given arguments that can read `none` as `nn(<sources>;T)` (§4.4); for a shape that reaches no coded table, reads no dependent map's key, reads no type argument down a path from a parameter, applies no dependent type and gives no type function without a `match` an argument that can read `none`, its text is v1's with the first line `canon-fp v2`.
- A compiler implements exactly one fingerprint version.
- The binary encoding has its own version, `canon-bin/N` (BINARY.md §10). A change to it does not
  change the fingerprint version, and a new fingerprint version refuses binary files as it refuses
  JSON ones.
- The view model has its own format identifier (`canon-vm/N`, VIEWMODEL.md), unrelated to this one.

---

## 7. Test vectors

Each vector gives the Canon source it comes from, the exact serialization (every line ends with LF,
including the last), its full SHA-256 and the resulting `$schema`. The hashes were computed with
`sha256sum` over the exact bytes shown. Vector 1, reproducible from a shell:

```
printf 'canon-fp v2\nroot keyed(["dwID"],@0)\ntype @0 record params=0\n  field ["dwID"] String opt=0 none=- unit=- enc=-\n  field ["szName"] String opt=0 none=- unit=- enc=-\n  field ["nHeal"] Int opt=0 none=- unit=- enc=-\n  field ["dwCooldownMs"] Duration opt=0 none=- unit=ms enc=-\n  field ["nStack"] Int opt=0 none=- unit=- enc=-\n  fn "$isStrong" Bool\n' | sha256sum
4a455977bd4a4e2478d8781de21f587b6d47125ed4ea7ebf370f0e8b9629c1b2  -
```

### Vector 1: Pipeline potions

`let potions: [Potion] keyed by id` in `examples/pipeline/potion.canon`. `id`, `name` and `heal`
lose their refinements; `cooldown` has unit `ms`; `stack`'s default is not covered; `isStrong` is a
`$` key; `healFor` is translated and not covered.

```
canon-fp v2
root keyed(["dwID"],@0)
type @0 record params=0
  field ["dwID"] String opt=0 none=- unit=- enc=-
  field ["szName"] String opt=0 none=- unit=- enc=-
  field ["nHeal"] Int opt=0 none=- unit=- enc=-
  field ["dwCooldownMs"] Duration opt=0 none=- unit=ms enc=-
  field ["nStack"] Int opt=0 none=- unit=- enc=-
  fn "$isStrong" Bool
```

- 342 bytes, SHA-256 `4a455977bd4a4e2478d8781de21f587b6d47125ed4ea7ebf370f0e8b9629c1b2`
- `$schema`: `pipeline.Potion@4a455977`

### Vector 2: Teamboard statuses

`let statuses: stable table Status` in `examples/teamboard/taxonomy.canon`. `Tone` comes from
`sovcommon.ui` and is covered by its wire values (`series-1`…); `next` is `[ref Status]`, a list of
string keys; `by: Actor?`. The package functions (`canTransition`…) are not in this file's
`$fns` (they go to the first emitted value).

```
canon-fp v2
root table(@0)
type @0 record params=0
  field ["tone"] @1 opt=0 none=- unit=- enc=-
  field ["label"] String opt=0 none=- unit=- enc=-
  field ["terminal"] Bool opt=0 none=- unit=- enc=-
  field ["next"] list(ref(String)) opt=0 none=- unit=- enc=-
  field ["requires"] list(@2) opt=0 none=- unit=- enc=-
  field ["optional"] list(@2) opt=0 none=- unit=- enc=-
  field ["by"] @3 opt=1 none=null unit=- enc=-
type @1 enum wire=string codes=-
  member "warning" code=-
  member "info" code=-
  member "accent" code=-
  member "success" code=-
  member "neutral" code=-
  member "danger" code=-
  member "series-1" code=-
  member "series-2" code=-
  member "series-3" code=-
  member "series-4" code=-
  member "series-5" code=-
  member "series-6" code=-
type @2 enum wire=string codes=-
  member "assignee" code=-
  member "fixed_in" code=-
  member "reason" code=-
  member "duplicate_of" code=-
type @3 enum wire=string codes=-
  member "reporter" code=-
  member "triager" code=-
  member "reporter_or_triager" code=-
```

- 1033 bytes, SHA-256 `a6f7545a229a9abd0d8b0a2c16b8e59d2f0a525cad104b6bfe1b51caa68ea2c7`
- `$schema`: `teamboard.Status@a6f7545a`

### Vector 3: Event config (inline variant, units, cross-package record)

`let eventConfig: EventConfig` in `examples/resource/events/event.canon`. `kind: EventKind
@json(inline)` with tag `"type"`; `ItemCount` expands to `list(Int)`; `Window`, `Weekday` and
`TimeOfDay` come from `sovcommon.time`; the `ref monsters` / `ref items` define tables are
`ref(String)`.

```
canon-fp v2
root @0
type @0 record params=0
  field ["version"] Int opt=0 none=- unit=- enc=-
  field ["events"] keyed(["id"],@1) opt=0 none=- unit=- enc=-
type @1 record params=0
  field ["id"] String opt=0 none=- unit=- enc=-
  field ["worldId"] UInt32 opt=0 none=- unit=- enc=-
  field ["targetCount"] Int opt=0 none=- unit=- enc=-
  field inline @2 opt=0 none=- unit=- enc=-
  field ["schedule"] list(@4) opt=0 none=- unit=- enc=-
  field ["rollMode"] @7 opt=0 none=- unit=- enc=-
type @2 variant tag="type"
  case "spawn_monster"
    field ["monsterId"] ref(String) opt=0 none=- unit=- enc=-
    field ["spawnRegion"] @3 opt=0 none=- unit=- enc=-
    field ["monsterLifetimeSec"] Duration opt=1 none=null unit=s enc=-
  case "spawn_item"
    field ["itemId"] ref(String) opt=0 none=- unit=- enc=-
    field ["itemCount"] list(Int) opt=0 none=- unit=- enc=-
    field ["spawnRegion"] @3 opt=0 none=- unit=- enc=-
    field ["groundLifetimeSec"] Duration opt=1 none=null unit=s enc=-
  case "monster_drop_inject"
    field ["itemId"] ref(String) opt=0 none=- unit=- enc=-
    field ["itemCount"] list(Int) opt=0 none=- unit=- enc=-
    field ["levelMin"] Int opt=0 none=- unit=- enc=-
    field ["levelMax"] Int opt=0 none=- unit=- enc=-
type @3 record params=0
  field ["left"] Float opt=0 none=- unit=- enc=-
  field ["top"] Float opt=0 none=- unit=- enc=-
  field ["right"] Float opt=0 none=- unit=- enc=-
  field ["bottom"] Float opt=0 none=- unit=- enc=-
type @4 record params=0
  field ["day"] @5 opt=0 none=- unit=- enc=-
  field ["startUtc"] @6 opt=0 none=- unit=- enc=-
  field ["endUtc"] @6 opt=0 none=- unit=- enc=-
type @5 enum wire=string codes=-
  member "Sun" code=-
  member "Mon" code=-
  member "Tue" code=-
  member "Wed" code=-
  member "Thu" code=-
  member "Fri" code=-
  member "Sat" code=-
type @6 record params=0
  field ["hour"] Int opt=0 none=- unit=- enc=-
  field ["minute"] Int opt=0 none=- unit=- enc=-
type @7 enum wire=string codes=-
  member "authoritative" code=-
  member "local_budget" code=-
```

- 2033 bytes, SHA-256 `3d726fd6543c348993f81b76ded2dc4b7afe3be920529d9b911e697e5991d2e3`
- `$schema`: `resource.events.EventConfig@3d726fd6`

### Vector 4: Heistia (dependent type, `none` marker)

`let heistia: HeistiaConfig` in `examples/resource/heistia/heistia.canon`. `filterParam:
Param(eventType)? @json(none: "")`: the branch is chosen by the `param` of the entry that the
earlier field `eventType` refers to; arms follow `ParamKind` in declaration order. `eventType` is a ref into the coded table `resource.vocab.eventTypes` (`code: UInt16 @stable`), so it is `ref(@2)`, with the table's id block.

```
canon-fp v2
root @0
type @0 record params=0
  field ["version"] Int opt=0 none=- unit=- enc=-
  field ["tasks"] list(@1) opt=0 none=- unit=- enc=-
  field ["rewardPools"] list(list(@5)) opt=0 none=- unit=- enc=-
  field ["buffPool"] list(@6) opt=0 none=- unit=- enc=-
type @1 record params=0
  field ["eventType"] ref(@2) opt=0 none=- unit=- enc=-
  field ["filterParam"] dep(field["eventType"];param0["param"],"none_"=never,"monster"=ref(String),"item"=ref(String),"dungeon"=ref(String),"element"=@3,"stat"=never,"upgradeType"=ref(String),"gameMode"=String,"questStyle"=@4) opt=1 none="" unit=- enc=-
  field ["targetPerPlayer"] Int opt=0 none=- unit=- enc=-
  field ["maxDurationMin"] Duration opt=0 none=- unit=m enc=-
  field ["description"] String opt=0 none=- unit=- enc=-
type @2 id codes=UInt16
  member "COMBAT_KILL_MONSTER" code=0
  member "COMBAT_KILL_GIANT" code=1
  member "COMBAT_KILL_BOSS" code=2
  member "COMBAT_KILL_WORLD_BOSS" code=3
  member "COMBAT_KILL_BY_ELEMENT" code=5
  member "COMBAT_DAMAGE_PVE" code=10
  member "COMBAT_DAMAGE_PVP_EVENT" code=12
  member "COMBAT_KILL_FFA" code=30
  member "COMBAT_KILL_GUILD_SIEGE" code=31
  member "COMBAT_KILL_TDM" code=32
  member "COMBAT_GAME_MODE_START" code=50
  member "ECONOMY_DROP_PENYAS" code=1000
  member "ECONOMY_DROP_ITEM" code=1001
  member "ECONOMY_SPEND_VOTE_POINTS" code=1031
  member "ECONOMY_CONSUME_ITEM" code=1050
  member "PROGRESSION_COLLECT_MONSTER" code=2030
  member "PROGRESSION_COLLECT_ITEM" code=2031
  member "PROGRESSION_CARD_DRAWN" code=2090
  member "CONTENT_COMPLETE_DUNGEON" code=4000
  member "CONTENT_COMPLETE_ADVENTURE_QUEST" code=4010
  member "CONTENT_WHEEL_OF_FORTUNE" code=4050
  member "CONTENT_LOTTERY_BUY_TICKETS" code=4080
  member "ITEMS_CRAFTED" code=5000
  member "ITEMS_RECYCLED" code=5001
  member "ITEMS_PERFORM_UPGRADE" code=5010
  member "MISC_ACTIVE_PLAYTIME" code=8000
  member "MISC_STATS_SNAPSHOT" code=8100
type @3 enum wire=string codes=UInt8
  member "FIRE" code=1
  member "WATER" code=2
  member "ELECTRICITY" code=3
  member "WIND" code=4
  member "EARTH" code=5
type @4 enum wire=string codes=UInt8
  member "daily" code=1
  member "weekly" code=2
  member "forever" code=3
  member "season_pass" code=4
  member "pvp" code=5
  member "azure" code=6
type @5 record params=0
  field ["itemId"] ref(String) opt=0 none=- unit=- enc=-
  field ["quantity"] Int opt=0 none=- unit=- enc=-
  field ["weight"] Int opt=0 none=- unit=- enc=-
type @6 record params=0
  field ["buffResId"] Int opt=0 none=- unit=- enc=-
  field ["durationSec"] Duration opt=0 none=- unit=s enc=-
  field ["weight"] Int opt=0 none=- unit=- enc=-
```

- 2643 bytes, SHA-256 `09daa6f5c9b95982a8f5ace8aec1cf0d72903fb41782b331a9e5773a5ccd0448`
- `$schema`: `resource.heistia.HeistiaConfig@09daa6f5`

### Vector 5: Sweep plan (maps with enum keys, nested lists)

`let plan: Plan` in `examples/balance/parity/sweep_plan.canon`, the value its `emit json` writes.

```
canon-fp v2
root @0
type @0 record params=0
  field ["charName"] String opt=0 none=- unit=- enc=-
  field ["hitsPerBlock"] Int opt=0 none=- unit=- enc=-
  field ["actionDelayMs"] Duration opt=0 none=- unit=ms enc=-
  field ["totemIndex"] map(@1,Int) opt=0 none=- unit=- enc=-
  field ["combos"] list(@2) opt=0 none=- unit=- enc=-
type @1 enum wire=string codes=-
  member "pve" code=-
  member "pvp" code=-
type @2 record params=0
  field ["job"] String opt=0 none=- unit=- enc=-
  field ["jobToken"] String opt=0 none=- unit=- enc=-
  field ["level"] Int opt=0 none=- unit=- enc=-
  field ["weapon"] String opt=0 none=- unit=- enc=-
  field ["weaponId"] Int opt=0 none=- unit=- enc=-
  field ["weaponKind"] String opt=0 none=- unit=- enc=-
  field ["ranged"] Bool opt=0 none=- unit=- enc=-
  field ["profiles"] list(@1) opt=0 none=- unit=- enc=-
  field ["skills"] list(@3) opt=0 none=- unit=- enc=-
type @3 record params=0
  field ["slot"] Int opt=0 none=- unit=- enc=-
  field ["id"] Int opt=0 none=- unit=- enc=-
  field ["mp"] Int opt=0 none=- unit=- enc=-
```

- 1062 bytes, SHA-256 `223ee7f93809b8e0755d81a9d14753f166db7bab374d801a875cdb8f5f942202`
- `$schema`: `balance.parity.Plan@223ee7f9`

### Vector 6: Legacy encodings (path, marker, codes on the wire, bits, int, union, snake case)

`let skills: [Skill] keyed by id` in the `fpdemo` package of WIRE.md §8.3. `Element` has
`@json(codes)` and a retired member (still covered); `Flag` is a `@codes` enum written as bits;
`Skill` is `@json(case: snake)`, so `castTime` is `"cast_time"`.

```
canon-fp v2
root keyed(["dwID"],@0)
type @0 record params=0
  field ["dwID"] String opt=0 none=- unit=- enc=-
  field ["legacy","reqMp"] Int opt=0 none=- unit=- enc=-
  field ["legacy","reqFp"] Int opt=0 none=- unit=- enc=-
  field ["element"] @1 opt=1 none=0 unit=- enc=-
  field ["flags"] list(@2) opt=0 none=- unit=- enc=bits
  field ["bTwoHanded"] Bool opt=0 none=- unit=- enc=int
  field ["side"] union(@3,"both") opt=0 none=- unit=- enc=-
  field ["cast_time"] Duration opt=1 none=null unit=s enc=-
  field ["weights"] map(@1,Float) opt=0 none=- unit=- enc=-
  fn "$isFree" Bool
type @1 enum wire=code codes=UInt8
  member "FIRE" code=1
  member "WATER" code=2
  member "WIND" code=3
type @2 enum wire=string codes=UInt32
  member "tradable" code=1
  member "droppable" code=2
  member "soulbound" code=4
type @3 enum wire=string codes=-
  member "left" code=-
  member "RIGHT" code=-
```

- 891 bytes, SHA-256 `d2d373e5b58713e25e6d1a7835a013e730ee3cc19cfd7d23ef81b0cc8e49ba4c`
- `$schema`: `fpdemo.Skill@d2d373e5`

### Vector 7: Teamboard deck (a record value)

`let deck: Deck` in taxonomy.canon; `Layout` is an alias of `String(/^[1-9]:[1-9]$/)`.

```
canon-fp v2
root @0
type @0 record params=0
  field ["layouts"] list(String) opt=0 none=- unit=- enc=-
  field ["maxHidden"] Int opt=0 none=- unit=- enc=-
```

- 155 bytes, SHA-256 `76c0f00feba605bce0308a0a558ab5a236c2a61f74844369dde0fc02cd979211`
- `$schema`: `teamboard.Deck@76c0f00f`

### Vector 8: A scalar value of another package's enum

`let assigneeMinRole: Role` in package `teamboard`; the name part is the enum's own package.
`ordered` is not covered.

```
canon-fp v2
root @0
type @0 enum wire=string codes=-
  member "member" code=-
  member "gm_junior" code=-
  member "gm_senior" code=-
  member "maintainer" code=-
  member "owner" code=-
  member "admin" code=-
```

- 211 bytes, SHA-256 `0866d8d5ecf711821503cbddbb1a6965eb5841226e94bf672993a49604efc743`
- `$schema`: `sovcommon.roles.Role@0866d8d5`

### Vector 9: Package functions in `$fns`

`let statuses: stable table Status` in the `flow` package of WIRE.md §8.3, the first emitted value
of its package, so it carries `$fns` with `canTransition`.

```
canon-fp v2
root table(@0)
fn "canTransition" map(ref(String),map(ref(String),Bool))
type @0 record params=0
  field ["label"] String opt=0 none=- unit=- enc=-
  field ["next"] list(ref(String)) opt=0 none=- unit=- enc=-
  fn "$isTerminal" Bool
```

- 245 bytes, SHA-256 `ef8c2811406e12dcaf86f25a2561555aa7c5e1c11e1d8cc1703fa4758472626c`
- `$schema`: `flow.Status@ef8c2811`

### Vector 10: Adventure quests (parameterised record, dependent map, dependent keys, literal union)

`let adventureQuests: AdventureQuestConfig` in
`examples/resource/adventurequest/adventurequest.canon`. `hourlyTargets: {e in eventTypes:
HourlyTarget(e)}` binds `HourlyTarget`'s parameter to the map's key, `key(0)` (the innermost dependent map holding it); inside it, `SpecificKey(e) =
Param(e) | "default"` reads its discriminant from `param0`. `LevelDiff` keeps camelCase: `case:
snake` does not propagate. `Element` is first met inside the dependent arms. `uniquePerBatch`, `taskWeights`, `overrides`, `rateAmplifiers`, `taskFilters` and the domain of `hourlyTargets` are refs into the coded table `resource.vocab.eventTypes`: `ref(@3)`, numbered where `uniquePerBatch` first meets it.

```
canon-fp v2
root @0
type @0 record params=0
  field ["version"] Int opt=0 none=- unit=- enc=-
  field ["global"] @1 opt=0 none=- unit=- enc=-
  field ["unique_per_batch"] list(ref(@3)) opt=0 none=- unit=- enc=-
  field ["styles"] map(@4,@5) opt=0 none=- unit=- enc=-
  field ["target_multipliers"] map(@9,@10) opt=0 none=- unit=- enc=-
  field ["hourly_targets"] map(ref(@3),@11<key(0)>) opt=0 none=- unit=- enc=-
  field ["rate_amplifiers"] map(ref(@3),list(@13)) opt=0 none=- unit=- enc=-
  field ["task_filters"] map(ref(@3),@15) opt=0 none=- unit=- enc=-
type @1 record params=0
  field ["min_level"] Int opt=1 none=null unit=- enc=-
  field ["max_quests_per_style"] Int opt=1 none=null unit=- enc=-
  field ["completion_reroll_cooldown_sec"] Duration opt=0 none=- unit=s enc=-
  field ["levelDiff"] @2 opt=0 none=- unit=- enc=-
type @2 record params=0
  field ["minMob"] Int opt=0 none=- unit=- enc=-
  field ["maxMob"] Int opt=0 none=- unit=- enc=-
  field ["minGiant"] Int opt=0 none=- unit=- enc=-
  field ["maxGiant"] Int opt=0 none=- unit=- enc=-
type @3 id codes=UInt16
  member "COMBAT_KILL_MONSTER" code=0
  member "COMBAT_KILL_GIANT" code=1
  member "COMBAT_KILL_BOSS" code=2
  member "COMBAT_KILL_WORLD_BOSS" code=3
  member "COMBAT_KILL_BY_ELEMENT" code=5
  member "COMBAT_DAMAGE_PVE" code=10
  member "COMBAT_DAMAGE_PVP_EVENT" code=12
  member "COMBAT_KILL_FFA" code=30
  member "COMBAT_KILL_GUILD_SIEGE" code=31
  member "COMBAT_KILL_TDM" code=32
  member "COMBAT_GAME_MODE_START" code=50
  member "ECONOMY_DROP_PENYAS" code=1000
  member "ECONOMY_DROP_ITEM" code=1001
  member "ECONOMY_SPEND_VOTE_POINTS" code=1031
  member "ECONOMY_CONSUME_ITEM" code=1050
  member "PROGRESSION_COLLECT_MONSTER" code=2030
  member "PROGRESSION_COLLECT_ITEM" code=2031
  member "PROGRESSION_CARD_DRAWN" code=2090
  member "CONTENT_COMPLETE_DUNGEON" code=4000
  member "CONTENT_COMPLETE_ADVENTURE_QUEST" code=4010
  member "CONTENT_WHEEL_OF_FORTUNE" code=4050
  member "CONTENT_LOTTERY_BUY_TICKETS" code=4080
  member "ITEMS_CRAFTED" code=5000
  member "ITEMS_RECYCLED" code=5001
  member "ITEMS_PERFORM_UPGRADE" code=5010
  member "MISC_ACTIVE_PLAYTIME" code=8000
  member "MISC_STATS_SNAPSHOT" code=8100
type @4 enum wire=string codes=UInt8
  member "daily" code=1
  member "weekly" code=2
  member "forever" code=3
  member "season_pass" code=4
  member "pvp" code=5
  member "azure" code=6
type @5 record params=0
  field ["reroll_time_sec"] Duration opt=1 none=null unit=s enc=-
  field ["target_time_sec"] Duration opt=0 none=- unit=s enc=-
  field ["max_target_days"] Int opt=0 none=- unit=- enc=-
  field ["task_slot_weights"] list(Int) opt=0 none=- unit=- enc=-
  field ["task_weights"] map(ref(@3),Int) opt=0 none=- unit=- enc=-
  field ["rewards"] @6 opt=1 none={} unit=- enc=-
type @6 record params=0
  field ["type"] @7 opt=0 none=- unit=- enc=-
  field ["amounts"] map(@8,Int) opt=0 none=- unit=- enc=-
type @7 enum wire=string codes=UInt8
  member "activity_points" code=1
  member "season_pass_exp" code=2
type @8 enum wire=string codes=UInt16
  member "Stage_1" code=100
  member "Stage_2" code=101
  member "Stage_3" code=102
type @9 enum wire=string codes=-
  member "2_tasks" code=-
  member "3_tasks" code=-
type @10 record params=0
  field ["default"] Float opt=0 none=- unit=- enc=-
  field ["overrides"] map(ref(@3),Float) opt=0 none=- unit=- enc=-
type @11 record params=1
  field ["rates"] map(@8,Int) opt=1 none=null unit=- enc=-
  field ["rates_by_specific"] map(union(dep(param0;param0["param"],"none_"=never,"monster"=ref(String),"item"=ref(String),"dungeon"=ref(String),"element"=@12,"stat"=never,"upgradeType"=ref(String),"gameMode"=String,"questStyle"=@4),"default"),map(@8,Int)) opt=1 none=null unit=- enc=-
  field ["daily_max_by_specific"] map(union(dep(param0;param0["param"],"none_"=never,"monster"=ref(String),"item"=ref(String),"dungeon"=ref(String),"element"=@12,"stat"=never,"upgradeType"=ref(String),"gameMode"=String,"questStyle"=@4),"default"),Int) opt=1 none=null unit=- enc=-
  field ["is_daily_flat"] Bool opt=0 none=- unit=- enc=-
type @12 enum wire=string codes=UInt8
  member "FIRE" code=1
  member "WATER" code=2
  member "ELECTRICITY" code=3
  member "WIND" code=4
  member "EARTH" code=5
type @13 record params=0
  field ["condition"] @14 opt=0 none=- unit=- enc=-
  field ["priority"] Int opt=1 none=null unit=- enc=-
  field ["min_value"] Int opt=0 none=- unit=- enc=-
  field ["max_value"] Int opt=0 none=- unit=- enc=-
  field ["bonus_min"] Float opt=0 none=- unit=- enc=-
  field ["bonus_max"] Float opt=0 none=- unit=- enc=-
type @14 enum wire=string codes=-
  member "net_worth" code=-
  member "level" code=-
type @15 record params=0
  field ["level"] @16 opt=0 none=- unit=- enc=-
type @16 record params=0
  field ["min"] Int opt=0 none=- unit=- enc=-
  field ["max"] Int opt=0 none=- unit=- enc=-
```

- 4862 bytes, SHA-256 `4a148aee4be63fc1029f4d1d2bfd0da3ceadabcd7b9baa2d7306a492b464a038`
- `$schema`: `resource.adventurequest.AdventureQuestConfig@4a148aee`

### Vector 11: A coded table

`let badges: stable table Badge` in `examples/features/ids/ids.canon` (the same text as
`internal/ir/testdata/schemas/ids.txtar`). `code: UInt16 @stable` makes `badges` coded: its
id block lists the four entries by code, the retired `pioneer` included. `label: String(1..)` and `fame: Int(0..) = 0`
lose their refinement and default.

```
canon-fp v2
root table(@0,@1)
type @0 record params=0
  field ["code"] UInt16 opt=0 none=- unit=- enc=-
  field ["label"] String opt=0 none=- unit=- enc=-
  field ["fame"] Int opt=0 none=- unit=- enc=-
type @1 id codes=UInt16
  member "founder" code=1
  member "veteran" code=2
  member "pioneer" code=3
  member "champion" code=7
```

- 331 bytes, SHA-256 `df51d334917fd26581f848d16ba98d9ae523d1460d275c67a3b29cc344864542`
- `$schema`: `features.ids.Badge@df51d334`

### Vector 12: Refs into a coded table

`let rewards: [Reward]` in the same package. `Reward.badge: ref badges` is `ref(@1)`, with the id block of Vector 11.

```
canon-fp v2
root list(@0)
type @0 record params=0
  field ["badge"] ref(@1) opt=0 none=- unit=- enc=-
  field ["count"] Int opt=0 none=- unit=- enc=-
type @1 id codes=UInt16
  member "founder" code=1
  member "veteran" code=2
  member "pioneer" code=3
  member "champion" code=7
```

- 279 bytes, SHA-256 `798c3e6676e6b535a411b29a217cd62b6cb3ecf2c92b57398c9441d6d180acf2`
- `$schema`: `features.ids.Reward@798c3e66`

---

## 8. Diagnostics

This document defines no diagnostic of its own. The fingerprint is always computable for a type
that has a wire form, except `Define` (below); types without one are rejected by WIRE.md (`E8151`,
`E7116`). The `Define` record of `load.defines`, and so a define table, has no form in
`canon-fp v2` (§4.4): a value that holds one is refused wherever a fingerprint is needed, by `emit json`
(`E8151`) and by a `data` or `embedded` code emit (`E8012`, CODEGEN.md §4.4). A `ref` into a define
table is `ref(String)`. A mismatch at run time is reported by the generated loader as an error
value (CODEGEN.md), not as a Canon finding.
