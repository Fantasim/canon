# Types

## Scalars

| Type | Values | Notes |
|---|---|---|
| `Bool` | `true` `false` | |
| `Int` | 64-bit signed | overflow is `E4101`, never a wrap |
| `Int8` `Int16` `Int32` `UInt8` `UInt16` `UInt32` `UInt64` | sized | `Int` in expressions; range checked when stored (`E3201`) |
| `Float` `Float32` | IEEE 754 | NaN and infinities invalid (`E3202`) |
| `String` | UTF-8 | length refinements count bytes |
| `Duration` | milliseconds | `250ms`, `1h30m`; no `Int` conversion: `n * 1s`, `Int(d / 1ms)` |

No implicit `Int`/`Float` conversion: an integer literal is accepted as a `Float`, an integer
expression is not (`E3311`); write `Float(i)`, `Float32(i)`, `Int(f)` (truncates), `round(f)`.

`Float32` is binary32: an operation on two `Float32` values (`+ - * /`, unary `-`, `abs`, `min`,
`max`, `clamp`, `sqrt`, `sum`) is one binary32 operation, rounded to nearest-even, as C++ `float`
does. A `Float32` with a `Float` widens exactly and computes in `Float`. A position that expects
a `Float32` rounds a `Float` to it (`E3202` on overflow, a binary32 overflow in an operation is
`E4104`), and a literal there is a binary32 literal (`f32 == 0.1` is true for a `Float32` holding
`0.1`). The bounds of a `Float32` refinement are `Float32` values too: `Float32(0.0..=0.05) = 0.05`
is accepted. See `canon guide changes` for what this changed in 0.4.

## Refinements

```canon fragment
Int(0..=100)                  // inclusive; 0..100 is half-open; Int(1..) lower bound only
Float(0.0..=1.0)
Duration(1s..=10m)
String(1..=64)                // byte length
[Item](1..=64)                // element count of a list or map
String(/^II_[A-Z0-9_]+$/)     // RE2, matches anywhere: anchor with ^ and $
Int(0..) where it % 2 == 0    // `where` takes any Bool expression over `it`; `it` exists only there (`E2109`)
```

One range or regex per type (`Int(0..)(..=5)` is `E1103`; add `where`). Refinements are checked
when a value is stored: `let`, field, element, argument, return, loaded or amended value.
Failures: `E3204` range or length, `E3205` regex, `E3206` `where`. A literal that breaks a range
or regex is a static error, so a test cannot `expect` it to fail.

## Declarations

```canon types/types.canon
package types

/// A weekday; members are data, named freely.
enum Day { Mon, Tue, Wed }

/// `ordered` enables < <= > >= by declaration order; `= "..."` sets a member's wire value.
enum Grade ordered { low, mid, high = "top" }

/// Numeric codes, stable forever: retire members, never remove or renumber them.
enum Element @codes(UInt8) { FIRE = 1, WATER = 2, retired WIND = 3 }

/// Gold, never negative.
type Price = Int(0..)

/// A time of day.
record TimeOfDay {
  /// 0 to 23.
  hour: Int(0..=23)
  /// 0 to 59.
  minute: Int(0..=59) = 0

  fn minutes(self) -> Int { return hour * 60 + minute }
}

/// What a quest gives: exactly one case, each with its own fields.
variant Reward @json(tag: "type") {
  gold {
    /// Coins given.
    amount: Int(1..)
  }
  item {
    /// Item given.
    name: String(1..)
    /// How many.
    count: Int(1..) = 1
  }
  nothing
}

/// A quest players take.
record Quest {
  /// Opening time.
  opens: TimeOfDay
  /// Days it runs.
  days: [Day] = []
  /// What it gives.
  reward: Reward = nothing
  /// Entry cost; none is free.
  fee: Price?
  /// Quest unlocked next.
  next: ref quests?
}

/// The quests, keyed by identifier.
let quests: table Quest = {
  intro { opens: { hour: 8 }, reward: gold { amount: 10 }, next: hunt }
  hunt { opens: TimeOfDay { hour: 20, minute: 30 }, days: [Mon, Wed], reward: item { name: "Bow" } }
}

/// A map with enum keys, written bare.
let weights: {Element: Int} = { FIRE: 2, WATER: 1 }
```

- Records: a field is required unless it has a default or is optional (`E3302` when missing).
  Records are closed (`E3301` for an unknown field) and nominal. Inside the body, fields are in
  scope by name and `self` is the value. A default may use constants, earlier fields and the stdlib.
  A `table` element may not declare `id` or `retired` (`E2105`): entries have `.id`, `.retired`.
- Enum members: `Day.Mon`, or bare (`Mon`) where the type is expected; `.name`, `.index`,
  `.wire`, `.retired`, and `.code` with `@codes`; `E.typeName` is its unqualified name;
  `E.members` lists them in declaration order (retired ones included, `.retired` tells them
  apart). `E.named(s)` is the `E?` whose `.name` is `s` (case-sensitive, retired included, else
  `none`), one step whatever the size: scanning `E.members` by name is `W3002`. `members`,
  `typeName` and `named` are reserved on enums (`E2105`). A retired member stays for `match`; using it is `E3506` outside a `past` slot (see History).
- Without `@codes`, `.index` is a declaration position, not an id: it changes when members move.
  Generated code never writes it out: Go hides it behind `Position()`, nlohmann refuses the C++
  enum, TypeScript exports no `<E>Index` (C++ casts stay legal; `canon guide emit`, Generated
  enums). Persist `.wire` or a `@codes` code.
- Variant literal: `gold { amount: 10 }`, `Reward.gold { ... }`; a case whose fields all have
  defaults may be bare (`item` needs `name`: `E3302`). `v.kind` is the case; `v is gold` tests
  it. Case fields are readable only on a narrowed value: `match`, `if v is gold { v.amount }`
  (else `E3003`). Wire form: `{"type": "gold", "amount": 10}` (tag default `kind`).
- Contextual names: a bare identifier is first resolved against the expected type (enum member,
  variant case, key of the expected `ref`'s collection), then against scope.

## Optionals

`T?` is `T` or `none`. Strict: a `T?` is never accepted where `T` is (`E3403`), and `.f`, calls,
`[ ]`, iteration and arithmetic on a `T?` are `E3402`. Prove presence:

| Form | Meaning |
|---|---|
| `if x != none { x.f }` | narrowing: also after `and`, in `while`, after `if x == none { return ... }` |
| `x ?? fallback` | `x` when present, else `fallback` |
| `x?.f`, `x?.m()` | `none` if `x` is `none`, and so is the rest of the chain |
| `x!` | `x` as `T`; `E4001` at evaluation if `none` |

An optional field defaults to `none`: `x: T? = none` is warning `W3001` and `canon fmt` removes it.
Where a `ref C` is expected and C's keys are not known statically (loaded, computed, keyed
lists), a name in scope is that name, whatever its type: a `ref C?` is `E3403`, a ref into
another collection `E3002` (`E3309` in a comparison), any other type `E3027`; write the key as a
string (`"n"`), or for an integer key as a literal (`write the key as a literal of type Int`).
Only an unresolved name becomes a key. Against a table literal's static keys, a bare name naming
an entry is that entry, before any name in scope, in a key position too (`xs[shield]`); another
name in scope is that name, `E3027` if of another type that is no ref. The same `E3027` for a
map-literal key of another type than the key type: for an enum key type, write a member of it.

Narrowing works on stable paths (locals, params, fields, `self.f.g`), never on indexes or calls:
`let t = tiers.get(k)` first. `!`, `?.`, `??` on a value that is never `none` is `W3401`.

## Collections

| Type | Access |
|---|---|
| `[T]` | `xs[i]` position from 0, negative from the end; `xs.get(i)` is `T?` |
| `{K: V}` | `m[k]`, `m.get(k)`; `K` is `String`, an integer, an enum or a `ref`; `m.k` is `E3003` |
| `table T` | keys are identifiers: `t.axe`, `t[axe]`, `t.get(axe)` (`T?`), `t.at(0)` by position |
| `stable table T` | a table whose keys are permanent (`data` topic) |
| `[T] keyed by f` | field `f` is unique (`E3102`): `xs[k]`, `xs.k`, `xs.get(k)`, `xs.at(i)` |

A missing key or index is `E4002`. Duplicate keys: `E3101` table, `E3102` keyed list.

## References

`ref T` holds the key of an entry. `ref items` names a collection; `ref Item` finds the one
collection of `Item` (enclosing record's collection fields, then the package, then imports;
none or several is `E2103`). A ref behaves like its entry (`q.next.opens`, `r.id` is the key),
an entry converts to a ref when it belongs to the target (`E3503` otherwise). Unknown key:
`E2102` when the collection's keys are written in source, `E3501` when loaded or computed.
A ref to a retired entry is `E3502` in every stored value, except inside a retired entry or a
`past ref T` slot (see History). Wire form: the key.

## History: `past`

Retired means "no new use", not "unnameable". A slot that describes the past (a ledger of old
rows) is typed `past E` or `past ref T`: it may hold retired members, cases or entries, where
`E3506` and `E3502` would refuse them. `past X` is `X` everywhere else (members, `match`,
assignability) and every target emits plain `X`; the lock is unchanged. Only that slot's own enum,
variant or ref is lifted: fields of a `past V` case keep their rules.

```canon fragment
record Sale { kind: past GrantKind, item: past ref items }
let history: [past ref items] = [oldSword]
let kinds: [past Member(column.values)]       // a type function whose branches are all enums
```

`past X` takes an enum, a variant, a `ref T`, or a type-function application or `match` type whose
every branch is one of those (the selected branch is past). Anything else is `E3024`: a list
(`past [E]`: write `[past E]`), a case type, a record.

## Special types

| Type | Meaning |
|---|---|
| `A \| "lit"` | an `A` or exactly the string `"lit"`; `A` has a string wire form. No other union: a later alternative that is a type (`"x"?`, `["x"]`, `Int`) is `E3028`; a choice of types is a `variant` |
| `Never` | no values; `Never?` accepts only `none` |
| `Range` | value of `a..b`: `.start`, `.end`, `.len()`, `.contains(x)`; never in emitted data (`E8151`) |
| `asset("@root/dir", ext: [png, dds])` | a file name under that root; the file must exist, exact case (`E3701`) |

## Dependent types

```canon types/dependent.canon
package types

/// What an objective counts.
enum Goal { kill, collect, visit }

/// What an objective aims at, chosen by its goal.
type Target(g: Goal) = match g {
  kill => String(1..)
  collect => Int(1..)
  visit => Never
}

/// A daily objective.
record Objective {
  /// What it counts.
  goal: Goal
  /// Typed by the earlier field `goal`; none when the goal aims at nothing.
  target: Target(goal)?
}
```

- A field type may use earlier fields; `match` over an enum or `Bool` must be exhaustive.
- `F(a).members` and `F(a).typeName` work in values when every branch of the type function `F`
  is an enum (`E3804` otherwise; `E3806` on a bad argument).
- `{e in coll: T(e)}` is a map keyed by `ref coll` whose value type depends on the key.
- A value that does not fit its computed type is `E3802`; a required field computed as `Never`
  is `E3801`. In expressions a dependent value supports `==`, `!= none`, interpolation, `match`.

### Kept dependent maps

A map `{x in coll: T(x)}` is *kept* when `T` reads the key `x` and every type argument in it is `x`
(or the binder of a dependent map inside it). A kept map has its own type wherever it is read
(a name, a field, an element, a map value, a call's result), and a literal typed against it binds
`x` to each of its keys, so `==`, `!=` and `union` check each value against `T` applied to its key.

```canon types/depmap.canon
package types

/// What a node holds.
enum NodeKind { num, sub }

/// A node of the graph.
record Node {
  /// What it holds.
  kind: NodeKind
  /// The limit a sub-node starts with.
  max: Int = 5
}

/// The nodes.
let nodes: table Node = {
  a { kind: sub }
  d { kind: sub, max: 7 }
  n { kind: num }
}

/// A sub-node's state, started from its node.
record SubState(e: Node) {
  /// Current limit.
  lim: Int = e.max
}

/// The state of one node: a number, or a sub-state.
type State(e: Node) = match e.kind {
  num => Int
  sub => SubState(e)
}

/// A snapshot: one state per node.
record Snapshot {
  /// State by node.
  by: {x in nodes: State(x)} = {}
}

/// A snapshot with a sub-state for `a` and a number for `n`.
let snaps: [Snapshot] = [{ by: { a: {}, n: 1 } }]

/// `union` keeps the type: `d` is checked against `State(d)`.
let merged: {x in nodes: State(x)} = snaps[0].by.union({ d: {}, n: 2 })

test "a kept map compares and merges" {
  expect snaps[0].by == { a: {}, n: 1 }
  expect snaps[0].by != { a: { lim: 4 }, n: 1 }
  expect merged.len() == 3
}
```

- `union` on a kept map takes and returns its type; a value that does not fit `State(key)` is
  `E3802`. Other map methods keep their signatures and return no dependent map.
- A map whose value reads anything else (an earlier field, a parameter) is not kept: it reads as
  its static view `{ref nodes: …}`, away from its instance its values cannot be judged, and
  `union` or a literal against it stays `E3804`. The way out is a kept map, or a `var` loop that
  copies the entries.
- An amend path enters any dependent map, kept or not (`canon guide layers`).
