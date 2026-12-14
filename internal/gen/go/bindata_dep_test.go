package gogen_test

// The Canon sources of the dependent-type and define data-mode run tests: each is a package whose emits write json, bin and Go in data mode into the project's out root.
const (
	// depSource is a table Thing whose p field is a dependent type P(k), the discriminant k an earlier field of the same record (CODEGEN.md §5.6); three has no branch (a Never arm).
	depSource = `/// A dependent value read from an earlier field.
package dep

/// A kind.
enum K { one, two, three }

/// An arm per kind; three holds nothing.
type P(k: K) = match k {
  one => Int
  two => String
  three => Never
}

/// A thing.
record Thing {
  /// The discriminant.
  k: K
  /// Its dependent value.
  p: P(k)
}

/// The things.
let things: table Thing = {
  a { k: one, p: 42 }
  b { k: two, p: "hi" }
}
` + "\nemit json { out: \"@out/json/dep/\" }\nemit bin { out: \"@out/bin/dep/\" }\nemit go { out: \"@out/go/dep\", package: \"dep\", mode: data }\n"

	// depShapesSource holds each shape of a dependent value (CODEGEN.md §5.6): a list sharing its field's discriminant, a Bool one, a match path through a record, an argument through two fields, and a Never arm.
	depShapesSource = `/// Every shape of a dependent value.
package deps

/// A kind.
enum K { one, two, three }

/// An event.
record Ev {
  /// Its kind.
  k: K
}

/// An arm per kind; three holds nothing.
type P(k: K) = match k {
  one => Int
  two => String
  three => Never
}

/// An arm per Bool.
type Q(b: Bool) = match b {
  false => Float
  true => String
}

/// A wildcard arm.
type R(e: Ev) = match e.k {
  one => Int32
  _ => String
}

/// A thing.
record Thing {
  /// The discriminant.
  k: K
  /// A Bool.
  on: Bool
  /// An event.
  ev: Ev
  /// A list sharing k.
  ps: [P(k)]
  /// A Bool's arm.
  q: Q(on)
  /// A match through a record.
  r: R(ev)
  /// An argument through two fields.
  s: P(ev.k)?
}

/// The things.
let things: table Thing = {
  a { k: one, on: true, ev: { k: one }, ps: [1, 2], q: "yes", r: 7, s: 9 }
  b { k: two, on: false, ev: { k: three }, ps: ["p"], q: 2.5, r: "y" }
}
` + "\nemit json { out: \"@out/json/deps/\" }\nemit bin { out: \"@out/bin/deps/\" }\nemit go { out: \"@out/go/deps\", package: \"deps\", mode: data }\n"

	// depDefineSource is depSource whose branch two refs the load.defines table monsters (DECISIONS 298).
	depDefineSource = `/// A dependent define branch.
package dep

local let monsters = load.defines("monsters.h", prefix: "MI_")

/// A kind.
enum K { one, two, three }

/// An arm per kind; three holds nothing.
type P(k: K) = match k {
  one => Int
  two => ref monsters
  three => Never
}

/// A thing.
record Thing {
  /// The discriminant.
  k: K
  /// Its dependent value.
  p: P(k)
}

/// The things.
let things: table Thing = {
  a { k: one, p: 42 }
  b { k: two, p: MI_B }
}
` + "\nemit json { out: \"@out/json/dep/\" }\nemit bin { out: \"@out/bin/dep/\" }\nemit go { out: \"@out/go/dep\", package: \"dep\", mode: data }\n"

	// definesSource is a table hits of Hit refing the define table monsters four ways (CODEGEN.md §5.8).
	definesSource = `/// Refs into a define table.
package defsdata

local let monsters = load.defines("monsters.h", prefix: "MI_")

/// A hit.
record Hit {
  /// A define ref.
  monster: ref monsters
  /// An optional one.
  alt: ref monsters?
  /// A list of them.
  all: [ref monsters]
  /// An optional list.
  maybe: [ref monsters]?
}

/// The hits.
let hits: table Hit = {
  a { monster: MI_A, alt: MI_B, all: [MI_A, MI_B] }
  b { monster: MI_B, all: [], maybe: [MI_A] }
}
` + "\nemit json { out: \"@out/json/defsdata/\" }\nemit bin { out: \"@out/bin/defsdata/\" }\nemit go { out: \"@out/go/defsdata\", package: \"defsdata\", mode: data }\n"

	monstersHeader = "#define MI_A 7\n#define MI_B 9\n"
)

// mapFieldSource is a table of Boards holding map fields of every key kind a data reader reads: an enum, an enum with @codes, a String, an integer and a sized one, a literal union, a ref into its own table and into a keyed list, nested maps, list and record values, and the stored fns' maps (CODEGEN.md §5.9, BINARY.md §4.8).
const mapFieldSource = `/// Maps of every key kind.
package genmapdata

/// An element.
enum Element { fire, water }

/// A rank, keyed by code.
enum Rank @codes(UInt8) { low = 1, high = 200 }

/// A tone.
enum Tone { plain, series1 }

/// A node.
record Node {
  /// Its key.
  id: Int
  /// Its name.
  name: String
}

/// The nodes.
let nodes: [Node] keyed by id = [{ id: -2, name: "x" }, { id: 5, name: "y" }]

/// A slot.
record Slot {
  /// How many.
  n: Int
  /// The board it is on.
  home: ref boards
}

/// A board.
record Board {
  /// The power by element.
  power: {Element: Int}
  /// The names by key.
  names: {String: String}
  /// The levels by number.
  levels: {Int: String}
  /// The members by group.
  groups: {String: [Int]}
  /// The slots by name.
  slots: {String: Slot}
  /// Extra counts, if any.
  extra: {String: Int}?
  /// The counts by rank.
  ranks: {Rank: Int}
  /// The counts by tone or all.
  tones: {Tone | "all": Int}
  /// The slots by tone or all.
  byLit: {Tone | "all": Slot}
  /// The tones by name, or all.
  moods: {String: Tone | "all"}
  /// The names by small number.
  small: {Int8: String}
  /// The counts by board.
  byBoard: {ref boards: Int}
  /// The names by node.
  byNode: {ref nodes: String}
  /// Nested maps.
  deep: {String: {Int: String}}
  /// The slots by rank.
  rankSlots: {Rank: Slot}
  /// The slots by element.
  elemSlots: {Element: Slot}
  /// The totals by name.
  export fn totals(self) -> {String: Int} { return { "z": 1, "a": 2 } }
  /// The totals by board.
  export fn byBoardTotals(self) -> {ref boards: Int} { return { b2: 7, b1: 8 } }
  /// The counts by board, per tone.
  export fn perTone(self, t: Tone) -> {ref boards: Int} {
    return match t {
      plain => { b1: 1 }
      series1 => { b2: 2, b1: 3 }
    }
  }
}

/// The boards.
let boards: table Board = {
  b1 {
    power: { water: 2, fire: 5 }, names: { "z": "Z", "a": "A" }, levels: { 10: "ten", -3: "minus", 2: "two" }
    groups: { "b": [1, 2], "a": [] }, slots: { "y": { n: 1, home: b2 }, "x": { n: 2, home: b1 } }
    ranks: { high: 1, low: 2 }, tones: { series1: 3, "all": 4, plain: 5 }, byLit: { "all": { n: 5, home: b2 } }
    moods: { "a": "all", "b": series1 }, small: { -5: "m", 7: "p" }, byBoard: { b2: 1, b1: 2 }, byNode: { -2: "x", 5: "y" }
    deep: { "q": { 9: "n", 1: "o" }, "p": {} }, rankSlots: { high: { n: 3, home: b1 } }, elemSlots: { water: { n: 4, home: b2 } }
    extra: { "k": 7 }
  }
  b2 {
    power: {}, names: {}, levels: {}, groups: {}, slots: {}, ranks: {}, tones: {}, byLit: {}, moods: {}, small: {}
    byBoard: {}, byNode: {}, deep: {}, rankSlots: {}, elemSlots: {}
  }
}

/// A board of empty maps.
let lone: table Board = {
  l1 {
    power: {}, names: {}, levels: {}, groups: {}, slots: {}, ranks: {}, tones: {}, byLit: {}, moods: {}, small: {}
    byBoard: {}, byNode: {}, deep: {}, rankSlots: {}, elemSlots: {}
  }
}
` + "\nemit json { out: \"@out/json/genmapdata/\" }\nemit bin { out: \"@out/bin/genmapdata/\" }\nemit go { out: \"@out/go/genmapdata\", package: \"genmapdata\", mode: data }\n"
