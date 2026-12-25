package edit

// The segment and key forms of API.md §6.1.
const (
	SegField, SegKey, SegPos   SegKind    = 0, 1, 2
	KeyWord, KeyInt, KeyString KeyLitKind = 0, 1, 2
)

// Graph node kinds and pattern marks (API.md R11, R13), no trie position, an owner's depth.
const (
	NodeRoot, NodeEntry, NodeElement, NodeMember NodeKind = 0, 1, 2, 3
	patternAny, caseOpen, caseClose                       = "[*]", "<", ">"
	noPlace, ownerUp                                      = -1, 2
)

// Path syntax (API.md §6.1).
const (
	fieldMark    = '.'
	bracketOpen  = '['
	bracketClose = "]"
	positionMark = "#"
	packageMark  = ":"
	jsonQuote    = `"`
	minus        = '-'
	zeroDigit    = '0'
	underscore   = "_"
	decimalBase  = 10
	int64Bits    = 64
)

// The pseudo-fields of API.md P3.
const (
	pseudoID      = "id"
	pseudoRetired = "retired"
	pseudoKind    = "kind"
)

// The editing modes of API.md W4; ModeNone is a value no edit can reach.
const (
	ModeNone, ModeCanon, ModeJSON Mode = 0, 1, 2
)

// The rows of API.md §7.2, in table order: the first that applies names the reason.
const (
	ReasonNone, ReasonComputed, ReasonLayered, ReasonFormat, ReasonInput Reason = 0, 1, 2, 3, 4
	ReasonKey, ReasonPseudo, ReasonOrder, ReasonLayer, ReasonBroken      Reason = 5, 6, 7, 8, 9
)

// The operations of API.md §8.3.
const (
	OpSet, OpReset, OpAdd, OpInsert, OpAddEntry, OpRemove           Op = 0, 1, 2, 3, 4, 5
	OpMove, OpRename, OpRetire, OpUnretire, OpSetCase, OpRenameName Op = 6, 7, 8, 9, 10, 11
)

// Where a value's source stands while a path is walked from its root (API.md W3); stOpaque is an amendment's
// expression, replaced whole; stLoaded lies below an amendment that is a load, outside the layer file (W11a).
const (
	stTree state = iota
	stAbsent
	stSpread
	stComputed
	stFormat
	stLayered
	stOpaque
	stLoaded
)

// E6's verdicts (TYPES.md 7.5), in the order verdict.and keeps; undecided needs a default no call computes.
const (
	vUnequal verdict = iota
	vEqual
	vUndecided
)

// Where a path stands in the edit layer's line at or above it (API.md W11a; DECISIONS 305): no such line or a literal
// stating it; the node a load; in the data a load reads; the node an expression; below such an expression.
const (
	siteNone site = iota
	siteLoadNode
	siteBelowLoad
	siteExprNode
	siteBelowExpr
)

// Depths below a keyed list and a stable root, PathError.Seg at the root, a layer file suffix, path marks.
const (
	keyDepth, stableDepth = 2, 2
	rootSeg               = -1
	layerFileSuffix       = ".layer.canon"
	rootMark              = '@'
	pathSep               = "/"
)

// itemOps take out, move or rename an item of their target's collection (starRow).
var itemOps = map[Op]bool{OpRemove: true, OpMove: true, OpRename: true}

// valueOps give a value back in place, which a region's restore replaces (log-2026-09-29 U-E22-r).
var valueOps = map[Op]bool{OpSet: true, OpReset: true}

// The constructors a ValueError names what was given by (API.md §8.2).
const (
	nameBool    = "Bool"
	nameInt     = "Int"
	nameFloat   = "Float"
	nameStr     = "Str"
	nameDur     = "Dur"
	nameMember  = "Member"
	nameKey     = "Key"
	nameIntKey  = "IntKey"
	namePathKey = "PathKey"
	nameCase    = "Case"
	callOpen    = "("
	callClose   = ")"
)

// The Lit forms typing dispatches on.
const (
	formOther form = iota
	formNone
	formList
	formObj
	formMap
	formJSON
	formSource
)

// litNames name the forms describe writes without an argument.
var litNames = [...]string{
	formNone: "None", formList: "List", formObj: "Obj", formMap: "Map", formJSON: "FromJSON", formSource: "Source",
}

// Number texts.
const (
	floatFormat  = 'g'
	shortestPrec = -1
	float32Bits  = 32
	exponentMark = "e"
)

// Limits: a value's depth, the roots a spread chain is followed through, an Undo's verifications, a templated segment.
const (
	maxLitDepth                    = 512
	maxSpreadHops                  = 256
	maxUndoRounds, templateSegment = 8, `[^/.][^/]*`
)

// The files a FromJSON or a Source is read from; a Source is the value of a `let` (API.md §8.2).
const (
	jsonName   = "value.json"
	sourceName = "value.canon"
)

// The kinds of Ref (API.md R7), in the order R8 sorts references of one span.
const (
	RefValue RefKind = iota
	RefKey
	RefCode
	RefView
	RefCheck
	RefLayer
)

// The kinds of Change (API.md §8.1); ChangeRemovedDir is a directory left empty, never a FileChange (N6).
const (
	ChangeModified ChangeKind = iota
	ChangeCreated
	ChangeDeleted
	ChangeRenamed
	ChangeRemovedDir
)

// reasonNames are the names of API.md §7.2's rows, which a NotEditableError prints.
var reasonNames = [...]string{
	ReasonNone: "none", ReasonComputed: "computed", ReasonLayered: "layered", ReasonFormat: "format",
	ReasonInput: "input", ReasonKey: "key", ReasonPseudo: "pseudo", ReasonOrder: "order", ReasonLayer: "layer",
	ReasonBroken: "broken",
}

// Texts an edit writes: Canon literals (API.md M7), new files (N5, W11), JSON sources (M8); opaqueOpen and opaqueClose
// key a load or expression of a layer line in Undo verification (lineParts); dirMethod is load.dir (WIRE.md 6.5).
const (
	space        = " "
	newline      = "\n"
	blankLine    = "\n\n"
	emptyBrace   = "{}"
	braceOpenSp  = "{ "
	braceCloseSp = " }"
	colonSp      = ": "
	opaqueOpen   = "\x00("
	opaqueClose  = ")\x00"
	dotSeg       = "."
	pointerSep   = "/"
	globMagic    = "*?[{"
	globBraces   = "{"
	dirMethod    = "dir"
	tplOpen      = '{'
	tplClose     = '}'
	wordQuote    = "`" // around a reserved word (GRAMMAR.md 2.3)
)

// A load's `at:` option (WIRE.md 6.3, its grammar wire's); pointerFragment joins a file and a
// JSON pointer in it (RFC 6901 section 6).
const (
	loadAtOption    = "at"
	pointerFragment = "#"
)

// What a RenameName reads and writes (API.md E27, E33, E34; I18N.md K4; WIRE.md 5.5.2, 6.1).
const (
	fmtPosition, fmtLine, annotationMark     = "%s:%d:%d", "%s:%d", "@"
	jsonArgPath, jsonArgPairs, jsonArgInline = "path", "pairs", "inline"
)

// loadsData are the loads that read data (API.md E34).
var loadsData = map[string]bool{"dir": true, "csv": true}

// The one-field document an edit's value is encoded in to take its source wire (API.md M8).
const (
	wireSlot     = "v"
	wireSchema   = "canon.edit@00000000"
	wireValuePtr = "/value"
	// symPlaceholder starts the string a decoded symbol's token takes in the encoder (DECISIONS 175).
	symPlaceholder = "\x00canon symbol "
)

// Steps back: from a walk's end to the cursor of the target's container, from a path's end to the step whose
// value holds the last one, and of a pairs list element's cursor from the record writing its slot keys (WIRE.md 5.14).
const (
	holderBack, slotBack, parentStepBack = 2, 2, 2
)

// What a region holds after a write: any text (a new file, a normalization), the text of one
// node (an item printed again), nothing (an item removed), one new item (an insertion point),
// a moved item's own lines (fromLo to fromHi), or a comma or none (after a kept neighbour).
const (
	regionAny, regionNode, regionGone, regionItem, regionMoved, regionComma regionKind = 0, 1, 2, 3, 4, 5
)

// cascadeStep is the operation index of a cascade's writes, made once all are applied (API.md E15).
const cascadeStep = -1

// pathMarks start a step inside a value in a finding's path (API.md §6.1).
const pathMarks = string(fieldMark) + string(bracketOpen)

// A plain string literal's quote, escape and braces (GRAMMAR.md §2.6).
const (
	quoteMark  = jsonQuote
	escapeMark = `\`
	braceChars = emptyBrace
)

// Brackets and spaces the lines around a removed item are read by (FORMATTER.md §13 step 5).
const (
	openBrackets  = "{[("
	closeBrackets = "}])"
	spaceChars    = " \t"
)

// A file or a directory that exists only in an edit's memory.
const (
	opRead   = "read"
	fileMode = 0o644
	dirMode  = 0o755
)

// The members of an operation's JSON form as bits of a set; `value` and `source` are one (E24), `key` and `keySource` too (E25).
const (
	mOp members = 1 << iota
	mPath
	mValue
	mKey
	mIndex
	mCase
	mName
)

// The member names of an operation's JSON form that other names here do not spell (API.md §8.8).
const (
	opPathName, opKeyName, opNameName = "path", "key", "name"
	opCaseName                        = "case"
)

// The entries of jsonMembers, in the order the JSON form writes them.
const (
	iOp = iota
	iPath
	iIndex
	iKey
	iKeySource
	iCase
	iValue
	iSource
	iName
)

// Texts of the JSON form of an operation.
const (
	jsonOpen     = '{'
	jsonClose    = '}'
	jsonComma    = ','
	jsonColon    = ':'
	jsonNullByte = 'n'
	textObject   = "an object"
	listSep      = ", "
)

// opNames are the `op` strings of API.md E24, by operation.
var opNames = [...]string{
	OpSet: "set", OpReset: "reset", OpAdd: "add", OpInsert: "insert", OpAddEntry: "addEntry", OpRemove: "remove",
	OpMove: "move", OpRename: "rename", OpRetire: "retire", OpUnretire: "unretire", OpSetCase: "setCase",
	OpRenameName: "renameName",
}

// opShapes are the members each operation takes and needs (API.md §8.3): SetCase's fields are optional.
var opShapes = [...]opShape{
	OpSet: {mValue, mValue}, OpReset: {}, OpAdd: {mValue, mValue}, OpInsert: {mIndex | mValue, mIndex | mValue},
	OpAddEntry: {mKey | mValue, mKey | mValue}, OpRemove: {}, OpMove: {mIndex, mIndex}, OpRename: {mKey, mKey},
	OpRetire: {}, OpUnretire: {}, OpSetCase: {mCase | mValue, mCase}, OpRenameName: {mName, mName},
}

// The journal of a commit: .canon/journal/<hex of the new revision>.json under the project
// directory, the revision's scheme cut at revisionSep, no Windows name (API.md N10, S3); every
// commit writes version 2, version 1 (no lock list) is still read (DECISIONS 375).
const (
	revisionSep       = ':'
	JournalDir        = ".canon/journal"
	journalVersion    = 2
	journalVersionPID = 1
)

// A commit's stage `.<base>.<j>.canon-edit`, <j> its journal's first 16 hex characters (API.md
// N10, DECISIONS 351); the line ends of a written file (N12).
const (
	stagePrefix, stageSuffix, stageTokenLen = ".", ".canon-edit", 16
	lineEnd, crlfEnd                        = "\n", "\r\n"
)

// The one line Recover logs (API.md O5): how many journals it rolled back, how many files and
// directories it changed.
const (
	msgRecovered = "rolled back an unfinished edit"
	attrJournals = "journals"
	attrChanges  = "changes"
)

// newAbsent is a journal file's New when the commit removes it.
const newAbsent = "absent"

// What a journal may name (log-2026-09-29 M4 U4c-r3): no hidden segment, the lock beside
// sources and JSON files (API.md E20), read and write bits only for a file.
const (
	hiddenMark        = '.'
	lockExt           = ".lock"
	rwBits     uint32 = 0o666
)

// findingSep joins the parts of a lock finding's identity, a byte no path or text holds (E23).
const findingSep = "\x00"

// slotHole is the slot placeholder of an @json(pairs:) key template, `{i}` (WIRE.md 5.14).
const slotHole = string(tplOpen) + "i" + string(tplClose)
