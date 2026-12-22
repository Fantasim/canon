# Stable tables

An id that leaves the project (a database column, a save file, a network packet) must never
change meaning. A `stable table` makes its keys permanent; a `@stable` field makes a number or
a string on each entry permanent. `canon.lock` remembers both, and `canon build` and
`canon edit` refuse to break it (LOCK.md §1). Everything else (plain tables, plain enums,
variants) may change freely.

## Stable tables

What: a table whose entry keys are forever. Add entries, retire them, never remove, rename or
reuse a key.
When: the key is stored outside the project, or other data refers to it by key and must keep
working. Not for tuning data that only the project reads: use `table`.

```canon blog/blog.canon
/// Post lifecycle statuses, stored in a database by number.
package blog

/// One status of a post.
record Status {
  /// The number stored in the database. It is never reused.
  code: UInt16 @stable
  /// Shown label.
  label: String(1..)
  /// Statuses a post may move to.
  next: [ref statuses] = []
}

/// Every status. The keys are permanent: retire a status, never remove or rename it.
let statuses: stable table Status = {
  draft { code: 1, label: "Draft", next: [review] }
  review { code: 2, label: "In review", next: [published] }
  published { code: 3, label: "Published" }
  retired hidden { code: 4, label: "Hidden" }
}
```

A stable table may also grow by entry files, one entry per file (`canon guide data`):

```canon blog/archived.canon
package blog

entry statuses.archived {
  code: 5
  label: "Archived"
}
```

`canon build` writes `canon.lock` next to the package: one line per key and per `@stable`
value ever seen, sorted. Commit it.

```text out/blog/canon.lock
# canon.lock v1
field  blog.statuses.code  1  draft
field  blog.statuses.code  2  review
field  blog.statuses.code  3  published
field  blog.statuses.code  4  hidden
field  blog.statuses.code  5  archived
table  blog.statuses  archived
table  blog.statuses  draft
table  blog.statuses  hidden  retired
table  blog.statuses  published
table  blog.statuses  review
```

- `stable table T` is the whole type of a top-level `let`, public or `local`.
- Retired entries stay in the source, the data files, the lock and the generated id type. The
  table's iteration keeps them, `.active()` skips them, a `ref` to one is `E3502` outside a
  retired entry or a `past ref` slot (`canon guide data`, `canon guide recipes`).
- The element may not declare `id` or `retired` (`E2105`): the key is the entry's `.id`.
- A new key needs nothing: `canon build` appends it to the lock.

## `@stable` fields

What: a field of the element whose value on each entry is locked too: the number the database
stores, a short code a client sends. The key says which entry; the `@stable` field is the
persistent name for it.
When: an id whose stored form is not the key. One `@stable` field per stored form.

- The field is an integer type or `String`, not optional (`E6003` otherwise), on a record that
  is the element of a stable table (`E6003` on a plain table: the lock cannot hold it).
- Its values are unique across all entries, retired ones included (`E3102`). A value never
  changes (`E6002`) and is never reused by another entry (`E6002`, `value 1 of code belongs to
  draft`).
- The lock holds a `field` line per entry; a `String` value is JSON-quoted.
- Mistake: storing an entry's position (`Position()`, `ToPosition`, the number of a positional
  id). It changes when entries are added. Store the `@stable` value, or the key.

## What is generated

Go, C++ and TypeScript get the table, an id type for its keys (retired included), and a
lookup per `@stable` field (names from the field: `code` gives `FindByCode`).

- `FindByCode` finds retired entries too: stored data still names them. Check `Retired()`.
  In TypeScript it is `findByCode(code)`, which returns the row or `null`.
- What the id holds depends on the table. A table with no `@stable` integer field has a
  positional id: in `baked` and `embedded` mode Go's opaque `struct{ position uintN }`, C++'s
  `enum class` and TypeScript's key union, in `data` and `types` modes a string (the key).
  (`embedded` is refused by `check` in this release: `canon guide emit`.) A table with one has a
  coded id, in every mode (the next section: `blog.statuses` is one).
- An entry's position (the literal first, then entry files by path) changes when entries are
  added: never persist it; persist the key or the `@stable` value.
- `types` mode writes no `let` value (DECISIONS 349): a number the code needs at compile time is
  a `const`, and the table entry reads it; a `const` cannot read a `let`.

## Coded tables

What: a stable table whose element has a `@stable` field of an integer type. That field is the
entry's code, and the generated id carries it. One declaration, `founder { code: 1, ... }`,
gives the key, the code, the row and a typed id, in Go, C++ and TypeScript, in every mode. The
source and the JSON wire are unchanged: a `ref` is written and stored by its key.
When: an entity is stored by number and also has data. Do not declare a `@codes` enum for the
numbers beside a table for the rows and keep the two in step by hand: the table is both.

A Go emit needs the module path of the root that holds its output (`go_module`, `canon guide emit`):
this project maps the directory `features` to one.

```canon project.canon
project guide {
  canon: "0.2"
  languages: [en, fr]
  roots {
    features: "features"
  }
  go_module {
    features: "example.com/features"
  }
}
```

```canon features/ids/ids.canon
/// One declaration per id (LOCK.md §1, CODEGEN.md §5.3): a stable table whose record has a
/// @stable integer field is coded. Each entry declares its key, its code and its row once.
package features.ids

/// A guild badge. The database and the packets store `code`.
record Badge {
  /// The number stored and sent; never renumbered or reused (canon.lock).
  code: UInt16 @stable
  /// Shown name.
  label: String(1..)
  /// Fame needed to earn it.
  fame: Int(0..) = 0
}

/// Codes 1, 2, 3 and 7: a hole at 4-6, so code to id reads a direct table.
@cpp(defines: "BADGE_")
let badges: stable table Badge = {
  founder { code: 1, label: "Founder" }
  veteran { code: 2, label: "Veteran", fame: 500 }
  retired pioneer { code: 3, label: "Pioneer" }
  champion { code: 7, label: "Champion", fame: 5_000 }
}

/// A reward grants a badge, held as the badge's id.
record Reward {
  /// The badge granted.
  badge: ref badges
  /// How many.
  count: Int(1..) = 1
}

/// A season's rewards.
let rewards: [Reward] = [{ badge: founder }, { badge: champion, count: 2 }]

emit go { out: "out/go/ids/", mode: baked }
emit cpp { out: "out/cpp/ids/", namespace: "features::ids" }
emit c { out: "out/c/ids/" }
emit ts { out: "out/ts/ids.ts" }
emit json { out: "out/data/" }
```

The lock holds the keys and the codes, as for any stable table:

```text out/features/ids/canon.lock
# canon.lock v1
field  features.ids.badges.code  1  founder
field  features.ids.badges.code  2  veteran
field  features.ids.badges.code  3  pioneer
field  features.ids.badges.code  7  champion
table  features.ids.badges  champion
table  features.ids.badges  founder
table  features.ids.badges  pioneer  retired
table  features.ids.badges  veteran
```

The id of `badges`, as the three targets write it (shortened):

```text
// Go: opaque, so no integer converts to or from it; the zero value is the first entry
type BadgeID struct{ position uint8 }
var BadgeIDFounder = BadgeID{0}                  // one per entry, retired ones included
const BadgeIDCount = 4
func (self BadgeID) Code() uint16
func BadgeIDFromCode(code uint16) (BadgeID, bool)   // false when no entry holds code
func BadgeIDMembers() iter.Seq[BadgeID]             // retired ones included
func BadgeIDLiveMembers() iter.Seq[BadgeID]         // the entries not retired
// and String, MarshalText, UnmarshalText (the key), ParseBadgeID, Retired, Position

// C++: the underlying value is the code
enum class BadgeId : uint16_t { founder = 1, veteran = 2, pioneer = 3, champion = 7 };
std::optional<BadgeId> BadgeIdFromCode(uint16_t code);
std::optional<BadgeId> BadgeIdFromWire(std::string_view key);
std::string_view ToWire(BadgeId v);              // the key
inline constexpr size_t ToPosition(BadgeId v);   // an array index for this build

// TypeScript
export type BadgeId = "founder" | "veteran" | "pioneer" | "champion";
export const BadgeIdCodes: Readonly<Record<BadgeId, number>>;
export const badgeIdFromCode: (code: number) => BadgeId | null;
```

`Get(id)` is in every mode that has a container (`baked` and `data`), and
`FindByCode(code)` is `Get` of `BadgeIDFromCode(code)`: there is no row for a code no entry holds.
`@cpp(defines: "BADGE_")` writes a `#define` per entry (`BADGE_founder 1`), retired ones
included, valued with its code:

```text out/features/ids/out/cpp/ids/ids.defines.gen.h
// GENERATED by canon from features/ids/. DO NOT EDIT.
#pragma once
#define BADGE_founder 1
#define BADGE_veteran 2
#define BADGE_pioneer 3
#define BADGE_champion 7
```

- A code finds its id in constant time unless the codes are sparse (a binary search then). In Go
  and C++ the generator chooses from the codes alone and builds nothing at run time; TypeScript
  builds one `Map` from `<Id>Codes`, once, on the first `<id>FromCode`.
- A position is an array index for one build: never store it. Store the code (or the key), and
  turn it back with `BadgeIDFromCode`.
- The ids are the build's own and closed in every mode. A data file that adds an entry must come
  with the program built from it: `$schema` (the fingerprint, which holds the coded ids) refuses
  any other, and a binary file naming a code no entry holds is refused by its reader. A `types`
  decoder refuses a key the id lacks (`unknown value <key>`), as it does an enum member. The
  ways out: `open` on a `types` emit (below), or a table with no `@stable` integer field, whose
  ids are strings.
- An element has at most one `@stable` integer field (`E6003`, `codes`): a second number is a
  stable table of its own, which a `ref` names. A `@stable String` field is never a code.
- A table stays coded once locked: removing the field or its `@stable` is `E6001`.
- A `stable table` is only the whole type of a top-level `let`, so a coded table cannot be nested
  (`E6003`, `table`). A `local` coded table has no id: a `ref` to it holds its key as a string.

### Refs, in another package and from data

A `ref` into a coded table, in the same package or another, is held as that table's id in every
mode. The holding package needs an emit of the same target for the table's package (`E8004`,
`noEmit`). In `data` mode the binary file holds the code, and the reader turns it into the id;
the JSON wire holds the key. `canon guide binary` moves a package to `data` mode and loads its files.

```canon features/ids/loaded/loaded.canon
/// Coded tables read from data (CODEGEN.md §5.3, BINARY.md §11): a coded key column of its own
/// (medals, a sparse code set searched) and coded refs into another package's coded table
/// (grants.badge into features.ids badges). Rows are a table, never a list: data mode emits tables.
package features.ids.loaded

import features.ids { badges }

/// A medal. The database stores `code`.
record Medal {
  /// The number stored and sent; never renumbered or reused (canon.lock).
  code: UInt32 @stable
  /// Shown name.
  label: String(1..)
}

/// Codes 10, 1000 and 100000: too sparse for a direct table, so code to id searches.
let medals: stable table Medal = {
  bronze { code: 10, label: "Bronze" }
  silver { code: 1_000, label: "Silver" }
  gold { code: 100_000, label: "Gold" }
}

/// A grant pairs a badge of another package with a medal.
record Grant {
  /// The badge granted.
  badge: ref badges
  /// The medal granted.
  medal: ref medals
}

/// What was granted.
let grants: table Grant = {
  first { badge: founder, medal: gold }
  second { badge: champion, medal: bronze }
}

emit go { out: "out/go/loaded/", mode: data }
emit cpp { out: "out/cpp/loaded/", namespace: "features::ids::loaded", mode: data }
emit ts { out: "out/ts/loaded.ts", mode: data }
emit json { out: "out/data/" }
emit bin { out: "out/data/" }
```

A reader refuses a key-column code outside the code type or that no entry holds, a repeated code,
an entry with no row, a row whose `code` field differs from its key-column code, and a coded ref
whose code is outside the code type or that no entry holds (`E8154`).

### Open ids

A `types` emit may name a public coded table's `let` in `open`: the id then holds the key, so a
key or code the build lacks is kept, not refused (`Known()` is false for it), as for an open
`@codes` enum. Name the `let`, never the record or the id. `open` on a table that is not coded is
`E8009` (`openTable`): its ids are strings that accept any key already.

```canon features/ids/peer/peer.canon
/// Coded ids on the wire (CODEGEN.md §5.3): a message names a tier of its own package, whose codes
/// start below zero, and a badge of another package. Types mode, tiers open: an unknown tier is
/// kept and reports Known() false; an unknown badge is refused.
package features.ids.peer

import features.ids { badges }

/// A tier. The packets store `code`.
record Tier {
  /// The number sent; negative, so code to id reads an offset table.
  code: Int8 @stable
}

/// Codes -1, 0 and 1.
let tiers: stable table Tier = {
  low { code: -1 }
  mid { code: 0 }
  high { code: 1 }
}

/// A packet's body.
record Message {
  /// Its tier.
  tier: ref tiers
  /// Its badge.
  badge: ref badges
}

emit go { out: "out/go/peer/", mode: types, open: [tiers] }
emit cpp { out: "out/cpp/peer/", namespace: "features::ids::peer", mode: types, open: [tiers] }
emit ts { out: "out/ts/peer.ts", mode: types, open: [tiers] }
```

Another package's emit that holds an opened id must be in `types` mode (`E8019`).

## From a `@codes` enum and a table to a coded table

A project that stores an entity by number and also carries its data has two declarations, a
`@codes` enum (the stored number, locked) and a table or rows (the data), kept in step by hand:
binding checks, "has no row" checks, a refined type "the ids that have a row". A coded table
replaces both. Do it one family at a time, in one reviewed commit:

1. Make the rows a `stable table` keyed by the enum's member names, with the code as a field,
   `code: <T> @stable`, `<T>` the enum's code type. A row field that was called `id` usually
   disappears: its value becomes the entry's key and its number the `code`. A field named `id` is
   `E2105` (reserved on entries); `code: <T> @stable @json("id")` keeps the wire name `"id"`.
2. Turn the enum's retired members into `retired` entries; a defaults record (`...defaults`)
   fills their required fields.
3. Delete the enum, and its `enum` lines of `canon.lock` by hand, in the same commit. Compare the
   codes first: the table's `field` lines, which `canon build` appends, must hold the same numbers
   the `enum` lines held (LOCK.md §4.6, deliberate forgetting: a hand edit that the diff makes
   visible).
4. Retype every `XId` field as `ref t`, and every "live" refinement of it as `ref t`: a
   `ref` to a retired entry is already `E3502` outside a retired entry or a `past ref` slot.
5. The generated names change. The id is named after the table's record, `<Record>ID` in Go and
   `<Record>Id` in C++ and TypeScript: name the record so that `<Record>Id` is the enum's name. For
   an enum `MonsterId` and a record `Monster`:
   - Go: `type MonsterId uint16`, `ParseMonsterId` and `Wire()` become `type MonsterID struct{…}`,
     `ParseMonsterID` and one `var` per entry (`MonsterIDRat`); `Wire()` is gone (`String()` is
     the key).
   - C++: `ToName` becomes `ToWire`; the underlying value stays the code.
   - TypeScript: the enum's `MonsterIdNames` disappears.
   - Go's package, C++'s namespace and TypeScript's module become the table's, when the table
     lives in another package than the enum.
6. In Go the id is opaque: integer conversions stop compiling, on purpose. Store `Code()` and
   read it back with `<Id>FromCode`.
7. The rows' data file changes shape: where `"id": "rat"` named a row of a list, a table's file
   holds rows with `"$id"`.

An enum whose members have no row stays an enum, unless rows are added. Coded ids are closed: the
data and the program that reads it are built together (above).

## Mistakes

| Mistake | Result |
|---|---|
| renaming a key (`draft` to `start`) | `E6001`: the old key was removed, the new one holds its value; retire and add |
| deleting an entry | `E6001`: add `retired` in front of the key instead |
| reusing a code or putting a locked one on another entry | `E6002` (`E3102` in the same table) |
| removing `retired` from an entry | `E6002`: retirement is one-way |
| `@stable` on a plain `table` | `E6003` |
| a second integer `@stable` field on one element | `E6003` (`codes`): give the second number a stable table of its own |
| storing a coded id's position instead of its code | a stored number that names another entry after the next build: store `Code()` and read it back with `<Id>FromCode` |
| a `types` decoder meeting a key the coded id lacks | `unknown value <key>`: rebuild with the data, or `open` the table on that emit |
| deleting `canon.lock` lines to make an error go away | no error: and the guarantee is gone; the history of the lock must only gain lines |

Retire with `canon edit` (`{"op": "retire", ...}`) so the lock and the sources change together
(`canon guide recipes`). Delete a lock line only in a reviewed commit that means to forget an id.

## Positions are not ids

An entry's position (`Position()`, `[#n]`, an index) changes when entries are added or entry
files move. Keys and `@stable` fields name entries; a position names none. A number or text made
from one that reaches an output is `W8031`, and an amend path `[#n]` is `W1912`. Write
`positional(…)` around the value when a position is wanted on purpose.
