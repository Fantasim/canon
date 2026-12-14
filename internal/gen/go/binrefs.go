package gogen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binKey is a ref read at its chain's leaf (BINARY.md §4.9): the key as the slot stores it, its JSON wire text for a refusal (WIRE.md §5.9), the key column's lookup of it (a call of a *rt.BinFile), and, once looked up, the locals of the row found and whether it was.
type binKey struct {
	stored, wire, find string
	order              string // a coded key's code as an int64, the order of a lookup's domain (BINARY.md §4.12)
	row, found         string
	define             string // a define ref's value, read where a define value getter reads it; "" for any other ref
	parsed             string // whether the key parsed as another package's closed id, "" for a key held as it is
	text               string // the wire text of a parsed key looked up in a key column, which every comparison before its row is judged reads (binwires.go); "" for any other key
}

// binRef is a ref's key, checked as BINARY.md §6.3 says: a coded ref's code within its type then held by a member; a key of the value the file holds found in its key column (`noEntry`); a key of a table whose closed id the reader holds, or of a load.defines table whose value it reads, found there (`unknownValue`).
func (g *gen) binRef(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	return g.binRefRead(sb, t, at, false).stored
}

// binRefRead is binRef as its key, with the define value a define ref reads; resolve keeps the row the key column finds.
func (g *gen) binRefRead(sb *strings.Builder, t ir.TypeRef, at binAt, resolve bool) binKey {
	leaf := ir.RefLeaf(t)
	defines := at.define && t.Ref != nil && t.Ref.Coll == types.CollDefines
	file, holder := g.binSelfFile(t, at)
	owned := g.holder() != g.p.Name && g.names.OwnerChecks(t, g.holder())
	off := g.binOffsetIf(sb, file != "" || defines || owned || leaf.Coded != nil || g.idRef(leaf))
	k := g.binLeafKey(sb, t, at, off)
	if file != "" {
		g.binFind(sb, &k, binLookup{file: file, holder: holder, off: off, resolve: resolve}, at)
	} else if k.parsed != "" {
		g.binUnparsed(sb, k, off, at)
	}
	if owned {
		g.binOwnerFind(sb, t, k, off, at)
	}
	if defines {
		k.define = g.binDefine(sb, t, k, off, at)
	}
	return k
}

// binOwnerFind refuses `noEntry` for a ref inside a value of another package, into a keyed list of that package its hook resolves the ref in, whose key the list lacks, at every position the ref stands (ir.OwnerChecks; CODEGEN.md §2.8): a getter reading the missing entry would fail, and none does (§5.9).
func (g *gen) binOwnerFind(sb *strings.Builder, t ir.TypeRef, k binKey, off string, at binAt) {
	ok := g.temp(tempOK)
	fmt.Fprintf(sb, binFindFormat, blankLocal, ok, g.ownerFind(t)+lparen+k.stored+rparen)
	fmt.Fprintf(sb, ifOpenFormat, not+ok)
	sb.WriteString(g.binRefuse(off, binNoEntryVariant, at.site, k.wire))
	sb.WriteString(closeBrace)
}

// binLookup is where a ref's key is looked up: the file whose key column holds it, the condition that the file read is its target's ("" for always), the offset a refusal names, and whether the row found is kept.
type binLookup struct {
	file, holder, off string
	resolve           bool
}

// binFind looks k up in its key column, `noEntry` when it lacks it (BINARY.md §6.3), keeping the row found when resolved; a ref looked up only while its target's file is read is looked up under that condition, and never resolves (CODEGEN.md §5.8). A key held as another package's closed id is not judged by its parse there: it keeps its wire text in k.text, which every comparison reads until its row is judged (binwires.go).
func (g *gen) binFind(sb *strings.Builder, k *binKey, l binLookup, at binAt) {
	k.row, k.found = blankLocal, g.temp(tempOK)
	if l.resolve {
		k.row = g.temp(tempIndex)
	}
	if l.holder != "" {
		if l.resolve {
			g.failf(ErrMalformed, binHoldersRefFormat, g.at)
		}
		fmt.Fprintf(sb, ifOpenFormat, l.holder)
	}
	fmt.Fprintf(sb, binFindFormat, k.row, k.found, l.file+dot+k.find)
	fmt.Fprintf(sb, ifOpenFormat, not+k.found)
	sb.WriteString(g.binRefuse(l.off, binNoEntryVariant, at.site, k.wire))
	sb.WriteString(closeBrace)
	if k.parsed != "" {
		k.text = k.wire
	}
	if l.holder == "" {
		if k.parsed != "" {
			fmt.Fprintf(sb, discardFormat, k.parsed)
		}
		return
	}
	if k.parsed != "" {
		sb.WriteString(elseLine)
		g.binUnparsed(sb, *k, l.off, at)
	}
	sb.WriteString(closeBrace)
}

// binUnparsed refuses a key held as another package's closed id that names none of its entries (`unknownValue`). A ref looked up in a key column is not judged so (binFind): the row it names holds the same key as its own, which is judged when that row is read (BINARY.md §6.3; DECISIONS 689's order changes in BIN-HELDCHAIN). Until then its slot holds the id's first member, which no judgment reads: its wire text stands for it (binwires.go).
func (g *gen) binUnparsed(sb *strings.Builder, k binKey, off string, at binAt) {
	fmt.Fprintf(sb, ifOpenFormat, not+k.parsed)
	sb.WriteString(g.binRefuse(off, binUnknownVariant, at.site, k.wire))
	sb.WriteString(closeBrace)
}

// binKeyType is the type of the key a ref is written as: its chain's leaf key (DECISIONS 456).
func (g *gen) binKeyType(t ir.TypeRef) ir.TypeRef {
	leaf := ir.RefLeaf(t)
	if leaf.Key == nil {
		return ir.TypeRef{Kind: types.String}
	}
	return *leaf.Key
}

// binLeafKey reads the key at a ref's chain's leaf: a coded ref's code (its id through <Rec>IDFromCode), else a String, integer or enum key with its own checks and no refinement; a key held as another package's closed id is parsed.
func (g *gen) binLeafKey(sb *strings.Builder, t ir.TypeRef, at binAt, off string) binKey {
	leaf := ir.RefLeaf(t)
	if leaf.Coded != nil {
		return g.binCodedKey(sb, leaf, at, binCodedAt{off: off, keep: true})
	}
	kt := g.binKeyType(t)
	kt.Range = nil
	x := g.binValue(sb, kt, at)
	k := binKey{stored: x, wire: x, find: fmt.Sprintf(binFindStringCall, x)}
	if kt.Kind == types.Int {
		k.find = fmt.Sprintf(binFindIntCall, goInt64+lparen+x+rparen)
	}
	if kt.Kind == types.Enum {
		k.find = fmt.Sprintf(binFindIntCall, g.binOrdinalOf(kt, x))
	}
	if off != "" { // a refusal names the key: its wire text, written only then
		k.wire = g.binKeyWire(kt, x)
	}
	return g.binStoredKey(sb, t, k)
}

// binStoredKey converts a key to what the ref's slot holds: a table's id type, another package's closed id parsed, else the key itself.
func (g *gen) binStoredKey(sb *strings.Builder, t ir.TypeRef, k binKey) binKey {
	leaf := ir.RefLeaf(t)
	switch {
	case g.idRef(leaf):
		id, ok := g.temp(tempValue), g.temp(tempOK)
		fmt.Fprintf(sb, binFindFormat, id, ok, g.idParse(leaf.Ref)+lparen+k.stored+rparen)
		k.stored, k.parsed = id, ok
	case ir.IsTableRef(leaf.Ref), isFieldRef(leaf.Ref):
		k.stored = g.keyType(leaf) + lparen + k.stored + rparen
	}
	return k
}

// binCodedAt is where a code is read: the offset a refusal names, and whether its id is kept (a lookup's domain key is only checked, BINARY.md §6.3).
type binCodedAt struct {
	off  string
	keep bool
}

// binCodedKey reads a coded ref's code within its code type (`intRange`), then its id through <Rec>IDFromCode, a code no member holds being `unknownValue` naming the code (BINARY.md §4.9, §6.3).
func (g *gen) binCodedKey(sb *strings.Builder, leaf ir.TypeRef, at binAt, coded binCodedAt) binKey {
	set := leaf.Coded
	code := g.binInt(sb, ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}, at)
	id, ok := blankLocal, g.temp(tempOK)
	if coded.keep {
		id = g.temp(tempValue)
	}
	from := g.qualify(g.idPkg(leaf.Ref), g.names.FromCodeName(g.idType(leaf.Ref.Elem)))
	fmt.Fprintf(sb, binFindFormat, id, ok, from+lparen+code+rparen)
	wire := fmt.Sprintf(formatIntFormat, g.use(strconvPkg, strconvPkg), goInt64+lparen+code+rparen)
	fmt.Fprintf(sb, ifOpenFormat, not+ok)
	sb.WriteString(g.binRefuse(coded.off, binUnknownVariant, at.site, wire))
	sb.WriteString(closeBrace)
	return binKey{stored: id, wire: g.binKeyText(leaf, id), find: fmt.Sprintf(binFindIntCall, goInt64+lparen+code+rparen), order: goInt64 + lparen + code + rparen}
}

// binKeyWire is a key's wire text in a refusal: a String itself, an integer's decimal, an enum's wire (WIRE.md §5.9).
func (g *gen) binKeyWire(kt ir.TypeRef, x string) string {
	switch kt.Kind {
	case types.Int:
		return fmt.Sprintf(formatIntFormat, g.use(strconvPkg, strconvPkg), goInt64+lparen+x+rparen)
	case types.Enum:
		return g.binEnumWire(kt, x)
	default:
		return x
	}
}

// binEnumWire is an enum key's wire text: its code under @json(codes), else its member's wire (WIRE.md §5.3).
func (g *gen) binEnumWire(t ir.TypeRef, x string) string {
	if e, ok := t.Named.(*ir.Enum); ok && e.JSONCodes && e.Codes != nil {
		return fmt.Sprintf(formatIntFormat, g.use(strconvPkg, strconvPkg), g.codeInt64(e, x))
	}
	return x + dot + ir.GoWire + callSuffix
}

// binOrdinalOf is an enum value's ordinal as an int64: the key column's form of an enum key (BINARY.md §5.5).
func (g *gen) binOrdinalOf(t ir.TypeRef, x string) string {
	ord, _ := g.binDiscOrdinal(&strings.Builder{}, t, x)
	return goInt64 + lparen + ord + rparen
}

// binSelfFile is the key column a ref of t is checked against while read, "" for none, and the condition it is checked under, "" for always (ir.RefCheck; BINARY.md §6.3; CODEGEN.md §5.8, §5.11; D9): a snapshot value's file, or the file being read, which a class several values hold checks only while its target's file is read, naming the holder.
func (g *gen) binSelfFile(t ir.TypeRef, at binAt) (string, string) {
	check, target := g.names.RefCheck(t.Ref, at.class)
	switch check {
	case ir.GoRefSnapshot:
		return g.lc.Ctx + dot + g.names.ValueStore(target) + dot + ir.GoFileStore, ""
	case ir.GoRefOwnFile:
		return g.lc.R + binFileCall, ""
	case ir.GoRefHolderFile:
		if !g.names.TakesHolder(at.class) {
			g.failf(ErrMalformed, binHolderCheckFormat, g.at)
		}
		return g.lc.R + binFileCall, g.local(localHold) + binIs + strconv.Quote(target.Name)
	case ir.GoRefUnchecked:
	}
	return "", ""
}

// binTarget is the emitted container of this package a ref names, nil for any other ref.
func (g *gen) binTarget(r *ir.RefTarget) *ir.Value {
	if r == nil || r.Coll != types.CollLet || r.Local || len(r.Path) > 0 || r.Pkg != g.p.Name {
		return nil
	}
	info := g.byValue[r.Value]
	if info == nil || !isContainer(info.v) {
		return nil
	}
	return info.v
}

// binDefine looks a define ref's key up in its load.defines table, which the reader holds: a name it lacks is `unknownValue` (BINARY.md §6.3, CODEGEN.md §5.8); it is the define's value.
func (g *gen) binDefine(sb *strings.Builder, t ir.TypeRef, k binKey, off string, at binAt) string {
	d := ir.DefinesOf(g.p, t.Ref)
	if d == nil {
		g.failf(ErrMalformed, noDefinesFormat, g.at)
		return zeroLit
	}
	i, ok := g.temp(tempIndex), g.temp(tempOK)
	fmt.Fprintf(sb, binDefineFindFormat, i, ok, g.use(slicesPkg, slicesPkg), g.names.DefinesVar(d), k.stored, g.ownRT())
	fmt.Fprintf(sb, ifOpenFormat, not+ok)
	sb.WriteString(g.binRefuse(off, binUnknownVariant, at.site, k.wire))
	sb.WriteString(closeBrace)
	v := g.temp(tempValue)
	fmt.Fprintf(sb, binDefineValueFormat, v, i, ok, g.names.DefinesVar(d))
	return v
}

// binResolve is the entry a resolved ref's key names, a pointer into its target's rows, set as it is read (CODEGEN.md §5.8, D5): nil when the key column lacks the key (refused), and while the target's rows are a buffer its file will be refused for (preallocation, D5).
func (g *gen) binResolve(sb *strings.Builder, r *ir.RefTarget, k binKey, at binAt) string {
	target := g.binTarget(r)
	if target == nil || k.row == "" || k.row == blankLocal {
		g.failf(ErrMalformed, binNoContainerFormat, g.at, g.p.Name)
		return nilLit
	}
	rows := g.lc.Ctx + dot + ir.GoRows
	if g.binSnapshotCtx(at.class) {
		rows = g.lc.Ctx + dot + g.names.ValueStore(target) + dot + ir.GoRows
	}
	p := g.temp(tempEntry)
	fmt.Fprintf(sb, binResolveFormat, p, g.entryType(r), k.found, k.row, rows)
	return p
}
