package ir_test

import "slices"

const (
	hintMoreTypesSrc = `package p

/// A tone.
enum Tone { red, blue }

/// A level, with codes searched: their span passes 8 slots a member (CODEGEN.md §5.2).
enum Grade @codes(UInt8) { low = 1, high = 100 }

/// A limit.
const MAX = 3

emit cpp { out: "@features/p", namespace: "p", mode: types }
`
	hintMoreBakedSrc = `package p

/// A tier.
record Tier {
  /// Its rank.
  rank: Int
}

/// The tiers.
let tiers: table Tier = {
  x { rank: 1 }
}

/// A unit.
record Unit {
  /// Its tier.
  tier: ref tiers
}

/// The unit.
let unit: Unit = { tier: "x" }

/// The pick.
let pick: ref tiers = "x"

/// The cap.
export fn limit() -> Int { return 4 }

emit cpp { out: "@features/p", namespace: "p", mode: baked }
emit json { out: "out/" }
`
	hintOpenSrc = `package p

/// A stat, opened, with codes.
enum Stat @codes(UInt8) { atk = 3, def = 9 }

/// A mode, opened: a name differs from its wire.
enum Mode { fast = "FAST" }

emit cpp { out: "@features/p", namespace: "p", mode: types, open: [Stat, Mode] }
`
	hintLib2Src = `package lib

/// A book.
record Book {
  /// Its rank.
  rank: Int

  /// Twice its rank.
  export fn twice(self, by: Int) -> Int { return rank * by }
}

emit cpp { out: "@features/lib", namespace: "lib", mode: types }
`
	hintReadSrc = `package p

import lib { Book }

/// The top book.
let top: Book = { rank: 1 }

emit cpp { out: "@features/p", namespace: "p", mode: data }
emit json { out: "out/" }
emit bin { out: "out/" }
`
	hintLib3Src = `package lib

local let monsters = load.defines("@features/lib/monsters.h")

/// A tier.
record Tier {
  /// Its rank.
  rank: Int
}

/// The tiers.
let tiers: table Tier = {
  x { rank: 1 }
}

/// A book.
record Book {
  /// Its rank.
  rank: Int
  /// Its tier.
  tier: ref tiers
  /// Its monster.
  monster: ref monsters

  /// Doubled.
  export fn doubled(self) -> Int { return 2 }

  /// The pick.
  export fn pick(self) -> ref tiers { return "x" }
}

emit cpp { out: "@features/lib", namespace: "lib", mode: baked }
emit json { out: "out/" }
`
	hintRow3Src = `package p

import lib { Book }

/// The books.
let kinds: table Book = {
  one { rank: 1, tier: "x", monster: "M" }
}

emit cpp { out: "@features/p", namespace: "p", mode: data }
emit json { out: "out/" }
emit bin { out: "out/" }
`
	hintBoundSrc = `package p

/// A gauge.
record Gauge {
  /// Its hp.
  hp: Int(0..=9)
}

/// Primes.
const PRIMES = [2, 3, 5, 7, 11, 13, 17, 19, 23]

/// A grid: two container levels, so its arrays are numbered.
const GRID = [[1], [2]]

emit cpp { out: "@features/p", namespace: "p", mode: types }
`
	hintTextSrc = `package p

/// An item.
record Item {
  /// Its number.
  n: Int
}

/// The items.
@text("items.json")
export fn items() -> [Item] { return [{ n: 1 }] }

emit cpp { out: "@features/p", namespace: "p", mode: types }
emit text { out: "out/p" }
`
	hintOptSrc = `package p

/// A thing.
record Thing {
  /// Its note.
  note: String?
  /// Its half.
  half: Int?
  /// Its code: things is a coded table, whose data container holds rowOf_ (DECISIONS 619).
  a: Int @stable
}

/// The things.
let things: stable table Thing = {
  one { a: 1 }
}

emit cpp { out: "@features/p", namespace: "p", mode: data }
emit json { out: "out/" }
emit bin { out: "out/" }
`
	hintOptThings  = "let things: stable table Thing"
	hintToneSwap   = "enum Tone {"
	hintGradeSwap  = "enum Grade @codes(UInt8) {"
	hintShapeSwap  = "variant Shape {"
	hintCircleSwap = "circle {"
	hintTierSwap   = "record Tier {"
	hintThingSwap  = "record Thing {"
	hintHolderSwap = "record Holder {"
	hintBookSwap   = "record Book {"
	hintTierJ      = `{ "x": { "rank": 1 } }`
)

// toneRow is a row of the enum Tone of hintMoreTypesSrc, whose rename is `@cpp(name: "Hue")` on its declaration.
func toneRow(name string) hintRow {
	return defineRow(name, "p.Tone", hintToneSwap, `enum Tone @cpp(name: "Hue") {`)
}

// gradeRow is a row of the enum Grade of hintMoreTypesSrc, renamed on its declaration.
func gradeRow(name string) hintRow {
	return defineRow(name, "p.Grade", hintGradeSwap, `enum Grade @codes(UInt8) @cpp(name: "Mark") {`)
}

// statRow is a row of the opened enum Stat of hintOpenSrc, renamed on its declaration.
func statRow(name string) hintRow {
	return defineRow(name, "p.Stat", "enum Stat @codes(UInt8) {", `enum Stat @codes(UInt8) @cpp(name: "Attr") {`)
}

// rankRow is a row of the field rank of hintLib2Src, met in lib's own plan and in p's row class, two findings with one text, one per package.
func rankRow(name string) hintRow {
	return defineRow(name, "lib.Book.rank", "rank: Int", `rank: Int @cpp(name: "GetLevel")`)
}

// twiceRow is a row of the method twice of hintLib2Src, met in lib's own plan and in p's row class.
func twiceRow(name string) hintRow {
	return defineRow(name, "lib.Book.twice", "export fn twice", "@cpp(name: \"Doubler\")\n  export fn twice")
}

// bookRow is a name of hintLib3Src's Book and the swap that renames it.
type bookRowSpec struct{ name, from, to, item string }

func bookRow(name, from, to, item string) bookRowSpec { return bookRowSpec{name, from, to, item} }

// bookRows are the rows of those names, each met in lib's own plan and in p's row class: two findings with one text, one per package.
func bookRows(specs ...bookRowSpec) []hintRow {
	var out []hintRow
	for _, s := range specs {
		out = append(out, defineRow(s.name, s.item, s.from, s.to), defineRow(s.name, s.item, s.from, s.to))
	}
	return out
}

// shapeRow is a row of the variant Shape of hintEnumTablesSrc, renamed on its declaration.
func shapeRow(name string) hintRow {
	return defineRow(name, "p.Shape", hintShapeSwap, `variant Shape @cpp(name: "Form") {`)
}

// circleRow is a row of the case circle of the variant Shape, renamed on its declaration.
func circleRow(name string) hintRow {
	return defineRow(name, "p.Shape.circle", hintCircleSwap, `circle @cpp(name: "ring") {`)
}

// tierRow is a row of the record Tier of hintEnumTablesSrc, renamed on its declaration.
func tierRow(name string) hintRow {
	return defineRow(name, "p.Tier", hintTierSwap, `record Tier @cpp(name: "Mark") {`)
}

// hintMorePrograms are the plan name kinds a rename on their declaration clears (DECISIONS 551 (D-PLANDEFAULT), the marking rule), beside hintPrograms' families: an enumerator, its enum's class, helpers and tables, a constant, a kind member, a variant's kind enum, a case's class and `As<Case>`, a record's class, id enum and `<Rec>IdFromWire`, the accessor of a value, a resolved and a key getter, a baked package fn with its cells.
var hintMorePrograms = []hintProgram{
	{files: map[string]string{canonFile: hintMoreTypesSrc}, rows: []hintRow{
		defineRow("red", "p.Tone.red", "red, blue", `red @cpp(name: "ruby"), blue`),
		toneRow("Tone"), toneRow("kToneMembers"), toneRow("kToneLiveMembers"), toneRow("ToneFromWire"),
		gradeRow("Grade"), gradeRow("GradeFromCode"), gradeRow("GradeOrdinal"), gradeRow("GradeOrdinalOfCode"), gradeRow("kGradeCodes"), gradeRow("kGradeCodeOrdinals"),
		defineRow("MAX", "p.MAX", "const MAX", "@cpp(name: \"CAP\")\nconst MAX"),
	}},
	{files: map[string]string{canonFile: hintReadSrc, "lib/lib.canon": hintLib2Src, "p.top.json": `{ "rank": 1 }`}, rows: []hintRow{
		defineRow("Read_Lib_Book", "lib.Book", hintBookSwap, `record Book @cpp(name: "Tome") {`),
	}},
	{files: map[string]string{canonFile: hintRowSrc, "lib/lib.canon": hintLib2Src, "p.kinds.json": `{ "one": { "rank": 1 } }`}, rows: []hintRow{
		rankRow("GetRank"), rankRow("GetRank"), twiceRow("Twice"), twiceRow("Twice"),
	}},
	{files: map[string]string{canonFile: hintReloadSrc, "p.thing.json": `{ "k": "one", "pay": 1 }`, "p.live.json": `{ "weight": 3 }`, "p.tiers.json": `{ "x": { "weight": 1 } }`}, rows: []hintRow{
		defineRow("GetLive", "p.live", "let live: Mark", "@cpp(name: \"GetCurrent\")\nlet live: Mark"),
		defineRow("GetKey", "p.Thing.key", `key: input String? from env "KEY"`, `key: input String? from env "KEY" @cpp(name: "GetToken")`),
		defineRow("Pay", "p.Pay", "type Pay(k: K)", "@cpp(name: \"Body\")\ntype Pay(k: K)"),
		defineRow("PayBranch", "p.Pay", "type Pay(k: K)", "@cpp(name: \"Body\")\ntype Pay(k: K)"),
		defineRow("DecodePay", "p.Pay", "type Pay(k: K)", "@cpp(name: \"Body\")\ntype Pay(k: K)"),
		defineRow("Thing", "p.Thing", "record Thing {", `record Thing @cpp(name: "Item") {`),
	}},
	{files: map[string]string{canonFile: hintTypesSrc}, rows: []hintRow{
		defineRow("HealFor", "p.Potion.healFor", "export fn healFor", "@cpp(name: \"Mend\")\n  export fn healFor"),
	}},
	{files: map[string]string{canonFile: hintBoundSrc}, rows: []hintRow{
		defineRow("kHpMin", "p.Gauge.hp", "hp: Int(0..=9)", `hp: Int(0..=9) @cpp(name: "GetLife")`),
		defineRow("kHpMax", "p.Gauge.hp", "hp: Int(0..=9)", `hp: Int(0..=9) @cpp(name: "GetLife")`),
		defineRow("kPRIMESElems", "p.PRIMES", "const PRIMES", "@cpp(name: \"FIRSTS\")\nconst PRIMES"),
		defineRow("kGRIDElems1", "p.GRID", "const GRID", "@cpp(name: \"CELLS\")\nconst GRID"),
	}},
	{files: map[string]string{canonFile: hintRow3Src, "lib/lib.canon": hintLib3Src, "lib.tiers.json": hintTierJ, "p.kinds.json": `{ "one": { "rank": 1, "tier": "x", "monster": "M" } }`}, rows: bookRows(
		bookRow("GetTier", "tier: ref tiers", `tier: ref tiers @cpp(name: "Slot")`, "lib.Book.tier"),
		bookRow("GetTierKey", "tier: ref tiers", `tier: ref tiers @cpp(name: "Slot")`, "lib.Book.tier"),
		bookRow("GetMonsterValue", "monster: ref monsters", `monster: ref monsters @cpp(name: "Beast")`, "lib.Book.monster"),
		bookRow("Doubled", "export fn doubled", "@cpp(name: \"Twofold\")\n  export fn doubled", "lib.Book.doubled"),
		bookRow("Pick", "export fn pick", "@cpp(name: \"Choose\")\n  export fn pick", "lib.Book.pick"),
		bookRow("PickKey", "export fn pick", "@cpp(name: \"Choose\")\n  export fn pick", "lib.Book.pick"),
	)},
	{files: map[string]string{canonFile: hintTextSrc}, rows: []hintRow{
		derivedRow("DecodeItemsFile", "p.items", "fn items()", "fn things()"),
	}},
	{files: map[string]string{canonFile: hintOpenSrc}, rows: []hintRow{
		statRow("Stat"), statRow("kStatWires"), statRow("kStatRetired"), statRow("kStatWireCodes"), statRow("kStatCodes"), statRow("kStatCodeAt"),
		statRow("StatFromCode"), statRow("kStatMembers"),
		defineRow("atk", "p.Stat.atk", "atk = 3", `atk = 3 @cpp(name: "hit")`),
		defineRow("kModeWireNames", "p.Mode", "enum Mode {", `enum Mode @cpp(name: "Way") {`),
		defineRow("kModeWires", "p.Mode", "enum Mode {", `enum Mode @cpp(name: "Way") {`),
	}},
	{files: map[string]string{canonFile: hintEnumTablesSrc, "p.tiers.json": `{ "x": { "rank": 1 }, "zed": { "rank": 2 } }`}, rows: []hintRow{
		shapeRow("Shape"), shapeRow("ShapeKind"), shapeRow("kShapeKindMembers"), shapeRow("kShapeKindLiveMembers"), shapeRow("ShapeKindFromWire"),
		circleRow("circle"), circleRow("AsCircle"), circleRow("ShapeCircle"), circleRow("Shape_Circle"), circleRow("Case_Shape_Circle"),
		defineRow("Shape_Dot", "p.Shape.dot", "  dot\n  /// A circle.", "  dot @cpp(name: \"point\")\n  /// A circle."),
		tierRow("Tier"), tierRow("TierId"), tierRow("TierIdFromWire"), tierRow("Entry_Tier"),
		defineRow("Holder", "p.Holder", hintHolderSwap, `record Holder @cpp(name: "Box") {`),
		defineRow("GetHolder", "p.holder", "let holder: Holder", "@cpp(name: \"FetchHolder\")\nlet holder: Holder"),
	}},
	{files: map[string]string{canonFile: hintMoreBakedSrc, "p.tiers.json": hintTierJ, "p.unit.json": hintUnitJ, "p.pick.json": `"x"`}, rows: []hintRow{
		defineRow("GetTier", "p.Unit.tier", "tier: ref tiers", `tier: ref tiers @cpp(name: "Slot")`),
		defineRow("GetTierKey", "p.Unit.tier", "tier: ref tiers", `tier: ref tiers @cpp(name: "Slot")`),
		defineRow("GetPick", "p.pick", "let pick: ref tiers", "@cpp(name: \"FetchPick\")\nlet pick: ref tiers"),
		defineRow("GetPickKey", "p.pick", "let pick: ref tiers", "@cpp(name: \"FetchPick\")\nlet pick: ref tiers"),
		defineRow("Limit", "p.limit", "export fn limit", "@cpp(name: \"Cap\")\nexport fn limit"),
		defineRow("kLimitCells", "p.limit", "export fn limit", "@cpp(name: \"Cap\")\nexport fn limit"),
	}},
}

// thingRow is a row of the record Thing of hintOptSrc, renamed on its declaration.
func thingRow(name string) hintRow {
	return defineRow(name, "p.Thing", hintThingSwap, `record Thing @cpp(name: "Item") {`)
}

// thingsRow is a row of the value things of hintOptSrc, renamed in Canon with its data file.
func thingsRow(name string) hintRow {
	return derivedRow(name, "p.things", hintOptThings, "let items: stable table Thing", "p.things.json", "p.items.json")
}

// hintOptPrograms are the names of a class's optional storage and of a data emit's readers (ADR-0028 §6.4, §6.6): the fixed ones keep a use of a type, the derived ones clear by a Canon rename of a field or a value, the built ones by a rename of the type.
var hintOptPrograms = []hintProgram{
	{files: map[string]string{canonFile: hintOptSrc, "p.things.json": `{ "one": { "a": 1 } }`}, rows: []hintRow{
		fixedRow("opt", "p.Thing"), fixedRow("opt_t", "p.Thing"), fixedRow("presence", "p.Thing"),
		fixedRow("order_", "p.things"), fixedRow("rowOf_", "p.things"),
		derivedRow("get_note", "p.Thing.note", "note: String?", "memo: String?"),
		derivedRow("set_half", "p.Thing.half", "half: Int?", "part: Int?"),
		thingsRow("OpenThings"), thingsRow("kThingsAllocPerByte"),
		thingRow("ReadThing"), thingRow("ReadThing3"), thingRow("ThingReadState"), thingRow("kThingMinRow"),
	}},
}

// allHintPrograms are hintPrograms and hintMorePrograms.
func allHintPrograms() []hintProgram {
	return slices.Concat(hintPrograms, hintMorePrograms, hintOptPrograms)
}
