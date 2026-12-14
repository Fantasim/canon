package ir_test

// hintBinSrc is a data-mode package whose readers look a ref up in a head and a define in its table, judge repeats and keep a state; hintBinBookSrc one reading another package's record, as a row and inside a class, and hintBinLibSrc that package.
const (
	hintBinSrc = `package p

local let monsters = load.defines("@features/p/monsters.h")

/// A thing.
record Thing {
  /// Its key.
  key: String
  /// Another, maybe.
  next: (ref things)?
  /// Its weights.
  ws: {String: Int}
  /// Its monster.
  monster: ref monsters
}

/// The things.
let things: [Thing] keyed by key = [{ key: "a", ws: {}, monster: "M" }]

emit cpp { out: "@features/p", namespace: "p", mode: data }
emit json { out: "out/" }
emit bin { out: "out/" }
`
	hintBinBookSrc = `package p

import lib { Book }

/// A shelf.
record Shelf {
  /// Its book.
  book: Book
}

/// The shelf.
let shelf: Shelf = { book: { rank: 1 } }

/// The books.
let kept: [Book] keyed by rank = [{ rank: 1 }]

emit cpp { out: "@features/p", namespace: "p", mode: data }
emit json { out: "out/" }
emit bin { out: "out/" }
`
	hintBinLibSrc = `package lib

/// A book.
record Book {
  /// Its rank.
  rank: Int
  /// Whether it is lent, if known.
  lent: Bool?
}

emit cpp { out: "@features/lib", namespace: "lib", mode: types }
`
	hintBinThings = `[{ "key": "a", "ws": {}, "monster": "M" }]`
)

// bookStateRow is a row of a name a data emit builds on another package's record Book, renamed on its declaration.
func bookStateRow(name string) hintRow {
	return defineRow(name, "lib.Book", hintBookSwap, `record Book @cpp(name: "Tome") {`)
}

// hintBinPrograms are the names a data emit's readers write that no value or type of the package gives (CODEGEN.md §5.9, §7.6, §7.9): the head slots and their guard, the helpers, a read state's members, the locals, all fixed; and the state and the row bound of another package's record, built on its C++ name behind its package.
var hintBinPrograms = []hintProgram{
	{files: map[string]string{canonFile: hintBinSrc, "p.things.json": hintBinThings}, rows: []hintRow{
		fixedRow("heads_", "p"), fixedRow("heads_guard_", "p"), fixedRow("guard", "p"),
		fixedRow("KeyAt", "p"), fixedRow("HasKey", "p"), fixedRow("KeysDistinct", "p"), fixedRow("DefineAt", "p"),
		fixedRow("area", "p.Thing"), fixedRow("ba", "p.Thing"), fixedRow("deps", "p.Thing"),
		fixedRow("st", "p"), fixedRow("starts", "p"), fixedRow("bytes", "p"), fixedRow("k1", "p"), fixedRow("at3", "p"),
		defineRow("ThingReadState", "p.Thing", hintThingSwap, `record Thing @cpp(name: "Item") {`),
	}},
	{files: map[string]string{canonFile: hintBinBookSrc, "lib/lib.canon": hintBinLibSrc, "p.shelf.json": `{ "book": { "rank": 1 } }`, "p.kept.json": `[{ "rank": 1 }]`}, rows: []hintRow{
		bookStateRow("Lib_BookReadState"), bookStateRow("kLib_BookMinRow"),
	}},
}
