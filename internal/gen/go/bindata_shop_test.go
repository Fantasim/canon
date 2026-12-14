package gogen_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// hashHexLen is the hexadecimal digits of a schema identifier's fingerprint.
const hashHexLen = 8

// The sources of the shop data run tests (ADR-0028 §7, the tests the switch moves): every construct data mode reads, in a Canon project the evaluator computes the stored results of: enums with and without @codes, a variant, every field form, a table, a keyed list, @reload records and a record value, refs resolved in a value and in the snapshot, stored and lookup fns, and a baked import. The JSON-only forms of the golden fixture (wire names, pairs, markers, units, an inline variant) have no binary meaning.
const (
	shopBaseSource = `/// A baked package the shop imports: an enum and a table whose ids are an enum.
package base

/// A role.
enum Role { viewer, admin }

/// A rank.
record Rank {
  /// Its label.
  label: String
}

/// The ranks.
let ranks: table Rank = {
  low { label: "Low" }
  high { label: "High" }
}

emit go { out: "@out/go/base", package: "base" }
`
	shopSource = `/// Every construct a data reader reads.
package shop

import base

/// How a message sounds.
enum Tone { warning, info, series1, retired legacy }

/// An element, by code.
enum Element @codes(UInt16) { FIRE = 1, WATER = 300 }

/// A flag, by code.
enum Flag @codes(UInt8) { a = 1, c = 4, b = 2 }

/// A point.
record Point {
  /// Across.
  x: Int16
  /// Up.
  y: Int16
}

/// What a quest gives.
variant Reward {
  /// An item, several times.
  item {
    /// The item.
    itemId: String
    /// How many.
    count: Int32
  }
  /// Gold.
  gold {
    /// How much.
    amount: UInt64
  }
  /// No reward at all.
  nothing
}

/// A thing on sale.
record Item {
  /// Its code.
  code: UInt16
  /// Its label.
  label: String
  /// Its price.
  price: Float
  /// Its weight.
  weight: Float32
  /// Whether it can be traded.
  tradable: Bool
  /// Its tone.
  tone: Tone
  /// Its element.
  element: Element
  /// How long it takes.
  delay: Duration
  /// A remark.
  note: String?
  /// A bonus.
  bonus: Int?
  /// Where it comes from.
  origin: Point?
  /// Its tags.
  tags: [String]
  /// Its path.
  path: [Point]
  /// Its reward.
  reward: Reward
  /// The shelf it stands on.
  shelf: ref shelves?
  /// A number inside a path.
  legacyMax: Int
  /// A role of the baked import.
  role: base.Role
  /// A rank of the baked import.
  rank: ref base.ranks
  /// A key a struct tag cannot hold.
  odd: String

  /// Weighs more than 10.
  export fn heavy(self) -> Bool { return weight > 10.0 }
  /// A nickname.
  export fn nick(self) -> String? { return if code == 300 { "blade" } else { none } }
  /// The item to buy instead.
  export fn best(self) -> ref items { return if code == 12 { sword } else { anvil } }
  /// Related items.
  export fn related(self) -> [ref items]? {
    return if code == 300 { [air, anvil] } else if code == 7 { none } else { [] }
  }
  /// A made-up score per tone and loudness.
  export fn score(self, tone: Tone, loud: Bool) -> Int {
    return code + tone.index * 10 + (if loud { 1 } else { 0 })
  }
  /// The label per element.
  export fn labelIn(self, delete: Element) -> String? {
    return if delete == FIRE and code == 300 { "fire" } else { none }
  }
  /// The shelf per tone.
  export fn shelfFor(self, tone: Tone) -> ref shelves? {
    return if tone == warning and code == 300 { fore } else { none }
  }
  /// The pair per tone.
  export fn pairFor(self, tone: Tone) -> ref items? {
    return if tone == warning and code == 300 { air } else if tone == info and code == 12 { sword } else { none }
  }
  /// The kin per loudness.
  export fn kin(self, loud: Bool) -> [ref items] {
    return if loud and code == 300 { [air, anvil] } else if not loud and code == 7 { [sword] } else { [] }
  }
}

/// A bonus.
record Bonus {
  /// Its stat.
  stat: Tone
  /// Its amount.
  amount: Int
}

/// A link.
record Link {
  /// Its target.
  to: ref shelves
  /// A note.
  note: Int
}

/// Where items stand.
record Shelf {
  /// Its key.
  id: String
  /// Its slots.
  slots: Int8
  /// Its items.
  items: [ref items]
  /// The shelf after this one.
  next: ref shelves?
  /// A field named like a keyword.
  delete: Int
  /// A short name.
  i: Int
  /// Its bonuses.
  bonuses: [Bonus]
  /// Its flags.
  flags: [Flag]
  /// Its waits.
  waits: [Duration]
  /// A Bool.
  lit: Bool
  /// A depth.
  depth: Int
  /// Its links.
  links: [Link]
}

/// A badge.
variant Badge {
  /// A star.
  star {
    /// Its item.
    of: ref items
  }
  /// A plain one.
  plain
}

/// A tree: a node holds itself.
record Node {
  /// Its label.
  label: String
  /// The next node.
  next: Node?
  /// Its kids.
  kids: [Node]
  /// A hot item.
  hot: ref items?
  /// A badge.
  badge: Badge?
}

/// The shop's settings.
record Config {
  /// Message of the day.
  motd: String
  /// Where players appear.
  spawn: Point
  /// An event.
  event: Reward
  /// Its tones.
  flags: [Tone]
  /// A scale.
  scale: Float?
  /// A tree.
  tree: Node
  /// The item on the fore page.
  featured: ref items
  /// Picks.
  picks: [ref items]
  /// Alternatives.
  alts: [ref items]?
}

/// Held by no value.
record Gauge {
  /// Its level.
  level: Int
}

/// Everything on sale.
@reload
let items: table Item = {
  sword {
    code: 300, label: "Sword", price: 12.5, weight: 3.25, tradable: true, tone: series1, element: WATER, delay: 2s
    note: "", origin: { x: -3, y: 4 }, tags: ["sharp", "metal"], path: [{ x: 1, y: 2 }, { x: 3, y: 4 }]
    reward: item { itemId: "II_GEM", count: 5 }, shelf: fore, legacyMax: 9, role: admin, rank: high, odd: "weird"
  }
  anvil {
    code: 7, label: "Anvil", price: 1.0, weight: 150.0, tradable: false, tone: info, element: FIRE, delay: 0s
    note: "heavy", bonus: -2, tags: [], path: [], reward: gold { amount: 9000000000 }, legacyMax: -1, role: viewer, rank: low, odd: ""
  }
  air {
    code: 12, label: "Air", price: -0.0, weight: 0.0, tradable: true, tone: warning, element: FIRE, delay: 60s
    bonus: 0, origin: { x: 0, y: 0 }, tags: ["free"], path: [], reward: nothing, shelf: back, legacyMax: 0, role: viewer, rank: low, odd: "x"
  }
  precise {
    code: 99, label: "Precise", price: 1.0, weight: 1.00000017881393421514957253748434595763683319091796875, tradable: true
    tone: warning, element: FIRE, delay: 60s, bonus: 0, origin: { x: 0, y: 0 }, tags: ["free"], path: [], reward: nothing
    shelf: back, legacyMax: 0, role: viewer, rank: low, odd: "x"
  }
  retired old {
    code: 5, label: "Old", price: 2.0, weight: 2.0, tradable: false, tone: legacy, element: WATER, delay: 1s
    tags: [], path: [], reward: nothing, legacyMax: 1, role: viewer, rank: low, odd: ""
  }
}

/// The shelves.
let shelves: [Shelf] keyed by id = [
  {
    id: "fore", slots: -1, items: [sword, anvil], next: back, delete: 7, i: 30
    bonuses: [{ stat: warning, amount: 3 }, { stat: info, amount: 5 }], flags: [a, c], waits: [1s, 2s]
    lit: true, depth: 3, links: [{ to: back, note: 7 }]
  },
  { id: "back", slots: 12, items: [], delete: 8, i: 31, bonuses: [], flags: [], waits: [], lit: false, depth: 1, links: [] },
]

/// The settings.
@reload
let config: Config = {
  motd: "Welcome", spawn: { x: 10, y: -20 }, event: item { itemId: "II_KEY", count: 1 }, flags: [warning, info], scale: 1.5
  tree: {
    label: "root", next: { label: "second", kids: [] }, hot: air, badge: star { of: anvil }
    kids: [{ label: "leaf", kids: [], hot: sword, badge: plain }]
  }
  featured: sword, picks: [air, sword], alts: [anvil]
}

/// Where the shop stands.
let home: Point = { x: 5, y: -6 }

emit json { out: "@out/json/shop/" }
emit bin { out: "@out/bin/shop/" }
emit go { out: "@out/go/shop", package: "shop", mode: data }
`
)

// shopHeld is base's baked table ranks, whose closed ids a Go reader of shop holds (BINARY.md §6.3).
var shopHeld = binwire.Held{"base.ranks": {"low": true, "high": true}}

// shopBuild builds the shop project.
func shopBuild(t *testing.T) *dataBuild {
	t.Helper()
	return buildDataSources(t, map[string]string{"base/base.canon": shopBaseSource, "shop/shop.canon": shopSource})
}

// shopData is the data the shop smoke test reads: each value as built, and the refusals of a ref naming no entry, in a value of its own, in a record's stored result and a lookup cell, of a key repeated, of a member past its enum, of a stale schema, in each file the reader of a snapshot reads in turn (BINARY.md §6.1, §6.3, CODEGEN.md §5.8, §5.9).
func shopData(t *testing.T, d *dataBuild) map[string][]byte {
	t.Helper()
	items, shelves, config := d.value(t, "shop", "items"), d.value(t, "shop", "shelves"), d.value(t, "shop", "config")
	str := func(bv binValue, label, s string) []byte { return sealed(bv.file, replaceAt(bv.itemAt(t, label)+1, s)) }
	member := func(bv binValue, label string) []byte { return sealed(bv.file, setByte(bv.itemAt(t, label), 9)) }
	key := func(bv binValue, k, to string) []byte {
		return sealed(bv.file, replaceAt(bytes.Index(bv.file, []byte(k)), to))
	}
	schema := schemaTextAt + int(binary.LittleEndian.Uint16(items.file[schemaLenAt:])) - hashHexLen
	withConfig := map[string][]byte{"config.cbin": config.file}
	data := badCasesOf(t, func(name string) binValue { return d.value(t, "shop", name) }, shopHeld, []dataCase{
		{"a next naming no shelf", "shelves", str(shelves, "shelves[0].next", "gone"), "noEntry"},
		{"a link naming no shelf", "shelves", str(shelves, "shelves[0].links[0].to", "gone"), "noEntry"},
		{"a tone past its members", "shelves", member(shelves, "shelves[0].bonuses[0].stat"), "member"},
		{"a flag past its members", "shelves", member(shelves, "shelves[0].flags[1]"), "member"},
		{"a repeated shelf", "shelves", key(shelves, "back", "fore"), "keyTwice"},
	}, []snapCase{
		{dataCase{"a stale schema", "items", sealed(items.file, replaceAt(schema, "ffffffff")), "schema"}, "stale", withConfig},
		{dataCase{"a stored ref naming no entry", "items", str(items, "items[0].$best", "nopes"), "noEntry"}, "badsnap", withConfig},
		{dataCase{"a lookup cell naming no entry", "items", str(items, "items[0].$kin[1][1]", "nopes"), "noEntry"}, "badcell", withConfig},
		{dataCase{"an item key out of order", "items", key(items, "air", "old"), "keySort"}, "dupitem", withConfig},
		{dataCase{"a rank the baked table lacks", "items", str(items, "items[0].rank", "hugh"), "unknownValue"}, "badrank", withConfig},
	}...)
	data["badconfig/items.cbin"], data["badconfig/config.cbin"] = items.file, str(config, "config.featured", "swore")                     // a ref across values: the snapshot resolves it, no per-file verdict says so
	for name, bv := range map[string]binValue{"items": items, "shelves": shelves, "config": config, "home": d.value(t, "shop", "home")} { //canon:unordered each file alone
		data["good/"+name+dataExt] = bv.file
	}
	return data
}
