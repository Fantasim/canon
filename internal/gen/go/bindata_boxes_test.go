package gogen_test

// The sources of TestDataBoxesRuns: a baked package whose table's ids another package's ref holds, and nested keyed lists per key type TYPES.md §9.1 allows.
const (
	boxesBaseSource = `/// A baked table whose ids boxes holds.
package base

/// A rank.
record Rank {
  /// Its label.
  label: String
}

/// The ranks.
let ranks: table Rank = {
  low { label: "Low" }
  top { label: "Top" }
}

emit go { out: "@out/go/base", package: "base" }
`
	boxesSource = `/// A nested keyed list per key type.
package boxes

import base

/// An item, keyed by an Int.
record Item {
  /// Its key.
  a: Int
}

/// A box of items.
record Box {
  /// The items.
  items: [Item] keyed by a
}

/// A size.
enum Size { small, large }

/// A slot, keyed by a plain enum.
record Slot {
  /// Its key.
  size: Size
}

/// A crate of slots.
record Crate {
  /// The slots.
  slots: [Slot] keyed by size
}

/// A grade.
enum Grade @codes(UInt8) { bronze = 1, gold = 3 }

/// A bin, keyed by a coded enum.
record Bin {
  /// Its key.
  grade: Grade
}

/// A vault of bins.
record Vault {
  /// The bins.
  bins: [Bin] keyed by grade
}

/// A label.
record Label {
  /// Its key.
  name: String
}

/// The labels.
let labels: [Label] keyed by name = [{ name: "a" }, { name: "b" }]

/// A ticket, keyed by a ref.
record Ticket {
  /// Its key.
  label: ref labels
}

/// A box of tickets.
record TicketBox {
  /// The tickets.
  tickets: [Ticket] keyed by label
}

/// An award, keyed by a ref into a baked table with enum ids.
record Award {
  /// Its key.
  rank: ref base.ranks
}

/// A trophy of awards.
record Trophy {
  /// The awards.
  awards: [Award] keyed by rank
}

/// A box.
let box: Box = { items: [{ a: 1 }, { a: 2 }] }
/// A crate.
let crate: Crate = { slots: [{ size: small }, { size: large }] }
/// A vault.
let vault: Vault = { bins: [{ grade: bronze }, { grade: gold }] }
/// A ticket box.
let ticketBox: TicketBox = { tickets: [{ label: "a" }, { label: "b" }] }
/// A trophy.
let trophy: Trophy = { awards: [{ rank: low }, { rank: top }] }

emit json { out: "@out/json/boxes/" }
emit bin { out: "@out/bin/boxes/" }
emit go { out: "@out/go/boxes", package: "boxes", mode: data }
`
)
