package gogen_test

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// The edits of the directed cases: places in the head (BINARY.md §5.2, §5.3), bytes no rule admits, sizes past a limit, and how many random mutants each value gets.
const (
	versionAt     = 8
	kindAt        = 12
	flagsAt       = 13
	reservedAt    = 14
	schemaSize    = 487
	schemaPastAt  = 31
	maxRows       = 16777215
	manyRows      = 200
	badByte       = 0xFF
	moreBit       = 0x80
	longVarint    = 0x85
	nanBits64     = 0x7ff8000000000000
	negZero64     = 1 << 63
	infBits32     = 0x7f800000
	negZero32     = 1 << 31
	int8Past      = 300
	uint16Past    = 70000
	durationPast  = 9223372036855
	pastCells     = 9000
	depthOK       = 511
	depthPast     = 599
	mutantsEach   = 300
	mutantSeed    = 20261208
	mutantSep     = "#"
	filePerm      = 0o644
	decimal       = 10
	widthBits     = 64
	removedBadge  = 2
	schemaLastHex = 'f'
	itemsKeyBytes = 4
	varintBytes   = 10
	boolsCount    = 100
	boolsWithin   = "bitSet"
	listPast      = 4
)

// binCase is one directed case: a file of a value, and the variant binwire's verdict on it is ("" accepting it).
type binCase struct {
	name, value, variant string
	file                 []byte
}

// binCases are the directed cases over the values: BINARY.md §6.1's head, §6.2's chunks, §6.3's items.
func binCases(t *testing.T, values map[string]binValue) []binCase {
	t.Helper()
	return slices.Concat(binHeadCases(values), binSectionCases(values), binKeyCases(t, values), binChunkCases(values), binItemCases(t, values), binNeverCases(t, values), binCollectionCases(t, values), binListCases(t, values), binUnsortedCases(t, values))
}

func zigzag(n int64) []byte { return binary.AppendUvarint(nil, uint64(n<<1^n>>(widthBits-1))) }

func ones(n int) []byte { return bytes.Repeat([]byte{1}, n) }

func itoa(n int) string { return strconv.Itoa(n) }

func parseUint(s string) (uint64, error) { return strconv.ParseUint(s, decimal, widthBits) }

// binHeadCases are BINARY.md §6.1 steps 1-11 and 13-14, and their ties, on rtv.mix (H 0x40, its schema's padding at 0x2a) and rtv.items read as rtv.few.
func binHeadCases(values map[string]binValue) []binCase {
	mix := values["rtv.mix"].file
	l := layoutOf(mix)
	lastHex := schemaTextAt + len(values["rtv.mix"].v.Schema) - 1
	pad := lastHex + 1
	return []binCase{
		{"accepted", "rtv.mix", "", mix},
		{"notData magic", "rtv.mix", "notData", stale(mix, setByte(1, 0))},
		{"notData short", "rtv.mix", "notData", stale(mix, cut(schemaLenAt))},
		{"version", "rtv.mix", "version", sealed(mix, setU32(versionAt, 2))},
		{"length multiple", "rtv.mix", "length", stale(mix, appendBytes(0))},
		{"notData before length multiple", "rtv.mix", "notData", stale(mix, appendBytes(0), setByte(1, 0))},
		{"headSize multiple", "rtv.mix", "headSize", sealed(mix, setU32(headSizeAt, uint32(l.h+1)))},
		{"headSize past the file", "rtv.mix", "headSize", sealed(mix, setU32(headSizeAt, uint32(len(mix)+byteAlign)))},
		{"headChecksum", "rtv.mix", "headChecksum", stale(mix, setByte(pad, 1))},
		{"headChecksum zero", "rtv.mix", "headChecksum", sealed(mix, setU32(l.h-u32Width, 1))},
		{"headChecksum before flags", "rtv.mix", "headChecksum", stale(mix, setByte(flagsAt, 1))},
		{"schemaLength 0", "rtv.mix", "schemaLength", sealed(mix, setU16(schemaLenAt, 0))},
		{"schemaLength 487", "rtv.mix", "schemaLength", sealed(mix, setU16(schemaLenAt, schemaSize))},
		{"schemaLength fit", "rtv.mix", "schemaLength", sealed(mix, setU16(schemaLenAt, schemaPastAt))},
		{"schemaForm", "rtv.mix", "schemaForm", sealed(mix, setByte(schemaTextAt, '#'))},
		{"schemaForm digit", "rtv.mix", "schemaForm", sealed(mix, setByte(schemaTextAt, '9'))},
		{"schemaForm upper hex", "rtv.mix", "schemaForm", sealed(mix, setByte(lastHex, 'F'))},
		{"schema", "rtv.mix", "schema", sealed(mix, setByte(lastHex, schemaLastHex))},
		{"schema before kind", "rtv.mix", "schema", sealed(mix, setByte(lastHex, schemaLastHex), setByte(kindAt, 1))},
		{"kind", "rtv.mix", "kind", sealed(mix, setByte(kindAt, 2))},
		{"flags bit 0", "rtv.mix", "flags", sealed(mix, setByte(flagsAt, 1))},
		{"flags bit 1", "rtv.mix", "flags", sealed(mix, setByte(flagsAt, 2))},
		{"reserved 14", "rtv.mix", "reserved", sealed(mix, setByte(reservedAt, 1))},
		{"reserved 15", "rtv.mix", "reserved", sealed(mix, setByte(reservedAt+1, 1))},
		{"rowCount", "rtv.mix", "rowCount", sealed(mix, setU32(rowCountAt, 2))},
		{"rowCount past the limit", "rtv.items", "rowCount", sealed(values["rtv.items"].file, setU32(rowCountAt, maxRows+1))},
		{"rowCount before padding", "rtv.mix", "rowCount", sealed(mix, setU32(rowCountAt, 2), setByte(pad, 1))},
		{"padding schema", "rtv.mix", "padding", sealed(mix, setByte(pad, 1))},
		{"headEnd", "rtv.mix", "headEnd", resealed(mix, shiftHead(byteAlign))},
		{"elementCount", "rtv.few", "elementCount", values["rtv.items"].file},
		{"elementCount within", "rtv.few", "", values["rtv.few"].file},
	}
}

// binSectionCases are BINARY.md §6.1 step 12: each section's fit, then its content, then its padding, on rtv.items (key ends at 0x38, keys at 0x44, order at 0x48, chunk at 0x60) and rtv.tbl (keys at 0x44, order at 0x48, retired bits at 0x58, head checksum at 0x60).
func binSectionCases(values map[string]binValue) []binCase {
	items, tbl := values["rtv.items"].file, values["rtv.tbl"].file
	il, tl := layoutOf(items), layoutOf(tbl)
	keyEnds := il.dir + dirEntryWidth
	order := keyEnds + 3*u32Width + itemsKeyBytes
	tKeys, tOrder, tRetired := tl.dir+dirEntryWidth+3*u32Width, tl.dir+dirEntryWidth+3*u32Width+byteAlign/2, tl.h-headTail-byteAlign
	return []binCase{
		{"section directory", "rtv.items", "section", sealed(items, setU32(rowCountAt, maxRows))},
		{"section before chunkEnd", "rtv.items", "section", sealed(items, setU32(rowCountAt, maxRows), setU32(il.dir, 1))},
		{"chunkEnd multiple", "rtv.items", "chunkEnd", sealed(items, setU32(il.dir, uint32(len(items)-1)))},
		{"chunkEnd past the file", "rtv.items", "chunkEnd", sealed(items, setU32(il.dir, uint32(len(items)+byteAlign)))},
		{"chunkEnd not increasing", "rtv.items", "chunkEnd", sealed(items, setU32(il.dir, uint32(il.h)))},
		{"trailing", "rtv.items", "trailing", sealed(items, appendBytes(make([]byte, byteAlign)...))},
		{"section key ends", "rtv.items", "section", sealed(items, setU32(rowCountAt, manyRows))},
		{"section key bytes", "rtv.items", "section", sealed(items, setU32(keyEnds+2*u32Width, manyRows))},
		{"keyEnd decreasing", "rtv.items", "keyEnd", sealed(items, setU32(keyEnds+u32Width, 0))},
		{"keyEnd past the head", "rtv.items", "keyEnd", sealed(items, setU32(keyEnds, manyRows))},
		{"keyText", "rtv.items", "keyText", sealed(items, setByte(keyEnds+3*u32Width+1, badByte))},
		{"keyText before keyEnd", "rtv.items", "keyText", sealed(items, setByte(keyEnds+3*u32Width+1, badByte), setU32(keyEnds+2*u32Width, 2))},
		{"padding keys", "rtv.tbl", "padding", sealed(tbl, setByte(tKeys+3, 1))},
		{"section order", "rtv.tbl", "section", sealed(tbl, setU32(tKeys-u32Width, 3+3*u32Width))},
		{"order past R", "rtv.tbl", "order", sealed(tbl, setU32(tOrder, 3))},
		{"order seen", "rtv.tbl", "order", sealed(tbl, setU32(tOrder+u32Width, 0))},
		{"keySort", "rtv.tbl", "keySort", sealed(tbl, setU32(tOrder, 1), setU32(tOrder+u32Width, 0))},
		{"keyTwice", "rtv.items", "keyTwice", sealed(items, setByte(keyEnds+3*u32Width+3, 'a'), setU32(order+u32Width, 2), setU32(order+2*u32Width, 1))},
		{"padding order", "rtv.items", "padding", sealed(items, setByte(order+3*u32Width, 1))},
		{"bitSet retired", "rtv.tbl", "bitSet", sealed(tbl, setByte(tRetired, 0x0A))},
		{"padding retired", "rtv.tbl", "padding", sealed(tbl, setByte(tRetired+1, 1))},
	}
}

// binKeyCases are the key column's integer, enum and coded keys (BINARY.md §5.5, §6.1 step 12): rtv.steps (Int8 keys at 0x38), rtv.shades (enum keys at 0x38), coded.badges (UInt16 codes 1, 2, 3, 7 at 0x38, order at 0x58).
func binKeyCases(t *testing.T, values map[string]binValue) []binCase {
	steps, shades, badges := values["rtv.steps"].file, values["rtv.shades"].file, values["coded.badges"].file
	keys := layoutOf(steps).dir + dirEntryWidth
	return []binCase{
		{"keyRange Int8", "rtv.steps", "keyRange", sealed(steps, setU64(keys, int8Past))},
		{"keyRange Int8 negative", "rtv.steps", "keyRange", sealed(steps, setU64(keys+byteAlign, uint64(1<<63)))},
		{"keyRange enum", "rtv.shades", "keyRange", sealed(shades, setU32(keys+u32Width, 3))},
		{"keyRange code", "coded.badges", "keyRange", sealed(badges, setU64(keys, 1<<16))},
		{"keyCode", "coded.badges", "keyCode", sealed(badges, setU64(keys+3*byteAlign, 5))},
		{"keyRange before keyCode", "coded.badges", "keyRange", sealed(badges, setU64(keys, 1<<16), setU64(keys+3*byteAlign, 5))},
		{"keyTwice codes", "coded.badges", "keyTwice", sealed(badges, setU64(keys+2*byteAlign, 2))},
		{"keySort enum", "rtv.shades", "keySort", sealed(shades, setU32(keys+2*u32Width, 1), setU32(keys+3*u32Width, 0))},
		{"noRow", "coded.badges", "noRow", withoutEntry(t, values["coded.badges"], removedBadge)},
		{"keyField Int8", "rtv.steps", "keyField", resealed(steps, setByte(values["rtv.steps"].itemAt(t, "steps[1].at"), 0x0c))},
		{"keyField enum", "rtv.shades", "keyField", resealed(shades, setByte(values["rtv.shades"].itemAt(t, "shades[0].tone"), 1))},
		{"keyField String", "rtv.items", "keyField", resealed(values["rtv.items"].file, setByte(values["rtv.items"].itemAt(t, "items[0].id")+1, 'z'))},
		{"codeField", "coded.badges", "codeField", resealed(badges, setByte(values["coded.badges"].itemAt(t, "badges[0].code"), 2))},
		{"value in a coded row", "coded.streams", "value", resealed(values["coded.streams"].file, setByte(values["coded.streams"].itemAt(t, "streams[1].index"), 0x09))},
	}
}

// withoutEntry is bv's coded table encoded without its entry i, under its own schema: the writer is given an id block without that member too, so the file is a coded table one row short of the reader's id block (BINARY.md §5.5).
func withoutEntry(t *testing.T, bv binValue, i int) []byte {
	t.Helper()
	tbl, ok := bv.v.V.(*value.Table)
	if !ok || bv.v.Type.Coded == nil {
		t.Fatalf("%s is no coded table", bv.v.Name)
	}
	short, set := *tbl, *bv.v.Type.Coded
	short.Entries = slices.Delete(slices.Clone(tbl.Entries), i, i+1)
	set.Keys, set.Codes = slices.Delete(slices.Clone(set.Keys), i, i+1), slices.Delete(slices.Clone(set.Codes), i, i+1)
	set.Retired = slices.Delete(slices.Clone(set.Retired), i, i+1)
	v := *bv.v
	v.V, v.Type.Coded = &short, &set
	methods, _ := ir.DataMethods(bv.p)
	file, err := binwire.Encode(&binwire.Input{Pkg: bv.p, Value: &v, Methods: methods})
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// binChunkCases are BINARY.md §6.2's steps and their ties: rtv.items (chunk at 0x60, three rows), rtv.mix and rtv.node (one row), vec.cells (two chunks, 300 rows).
func binChunkCases(values map[string]binValue) []binCase {
	items, mix, node, cells := values["rtv.items"].file, values["rtv.mix"].file, values["rtv.node"].file, values["vec.cells"].file
	il, cl := layoutOf(items), layoutOf(cells)
	second := int(binary.LittleEndian.Uint32(cells[cl.dir:]))
	firstRow := cl.h + chunkRows*u32Width
	return []binCase{
		{"chunkChecksum", "rtv.mix", "chunkChecksum", stale(mix, setByte(len(mix)-headTail-1, badByte))},
		{"chunkChecksum chunk 1", "vec.cells", "chunkChecksum", stale(cells, setByte(len(cells)-headTail, badByte))},
		{"a row of chunk 0 before chunk 1's checksum", "vec.cells", "varintPadded", stale(sealed(cells, setByte(firstRow+1, moreBit)), setByte(len(cells)-headTail, badByte))},
		{"rowEnd short chunk", "rtv.items", "rowEnd", resealed(items, cut(il.h+byteAlign), setU32(il.dir, uint32(il.h+byteAlign)))},
		{"rowEnd decreasing", "rtv.items", "rowEnd", resealed(items, setU32(il.h+u32Width, 2))},
		{"chunkChecksum before rowEnd", "rtv.items", "chunkChecksum", stale(items, setU32(il.h+u32Width, 2))},
		{"rowEnd past its chunk", "rtv.items", "rowEnd", resealed(items, setU32(il.h+2*u32Width, manyRows))},
		{"rowEnd chunk 1", "vec.cells", "rowEnd", sealed(cells, setU32(second, uint32(len(cells))))},
		{"chunkLength", "rtv.mix", "chunkLength", resealed(mix, appendBytes(make([]byte, byteAlign)...), setU32(layoutOf(mix).dir, uint32(len(mix)+byteAlign)))},
		{"padding chunk", "rtv.node", "padding", resealed(node, setByte(len(node)-1, 1))},
		{"rowLength", "rtv.node", "rowLength", resealed(node, splice(layoutOf(node).h+u32Width+2, 0, 0))},
	}
}

// resealed applies the edits to a copy of file, then rewrites its checksums where the edited file has them.
func resealed(file []byte, edits ...edit) []byte {
	b := stale(file, edits...)
	return layoutOf(b).seal(b)
}

// mutants are random edits of file, each one byte set to a random value: a third anywhere and resealed, a third
// anywhere with its checksums stale, a third in its chunks and resealed.
func mutants(file []byte, name string) [][]byte {
	rng := rand.New(rand.NewPCG(mutantSeed, uint64(len(name))))
	h := layoutOf(file).h
	out := make([][]byte, 0, mutantsEach)
	for i := range mutantsEach {
		at := rng.IntN(len(file))
		if i%3 == 2 && len(file) > h {
			at = h + rng.IntN(len(file)-h)
		}
		e := setByte(at, byte(rng.IntN(1<<byteAlign)))
		if i%3 == 1 {
			out = append(out, stale(file, e))
		} else {
			out = append(out, sealed(file, e))
		}
	}
	return out
}

// binItemCases are BINARY.md §6.3's items of a row, on rtv.mix: each item's bytes, then its form, then its range.
func binItemCases(t *testing.T, values map[string]binValue) []binCase {
	bv := values["rtv.mix"]
	mix, at := bv.file, func(label string) int { return bv.itemAt(t, label) }
	area, s := at("mix: bit area of 4"), at("mix.s")
	long := append(bytes.Repeat([]byte{longVarint}, varintBytes-1), 2)
	f64 := func(bits uint64) []byte { return binary.LittleEndian.AppendUint64(nil, bits) }
	f32 := func(bits uint32) []byte { return binary.LittleEndian.AppendUint32(nil, bits) }
	return []binCase{
		{"truncated", "rtv.mix", "truncated", resealed(mix, splice(at("mix.p")+1, 1))},
		{"varintLong", "rtv.mix", "varintLong", resealed(mix, splice(at("mix.i"), 1, long...))},
		{"varintPadded", "rtv.mix", "varintPadded", resealed(mix, splice(at("mix.i"), 1, longVarint, 0))},
		{"varintLong for a tenth byte 00", "rtv.mix", "varintLong", resealed(mix, splice(at("mix.i"), 1, append(bytes.Repeat([]byte{moreBit}, varintBytes-1), 0)...))},
		{"intRange Int8", "rtv.mix", "intRange", resealed(mix, splice(at("mix.i8"), 2, zigzag(int8Past)...))},
		{"intRange UInt16", "rtv.mix", "intRange", resealed(mix, splice(at("mix.u16"), 2, binary.AppendUvarint(nil, uint16Past)...))},
		{"intRange UInt64", "rtv.mix", "intRange", resealed(mix, splice(at("mix.u64"), varintBytes-1, binary.AppendUvarint(nil, 1<<63)...))},
		{"intRange Duration", "rtv.mix", "intRange", resealed(mix, splice(at("mix.d"), 3, zigzag(durationPast)...))},
		{"float NaN", "rtv.mix", "float", resealed(mix, replace(at("mix.f"), f64(nanBits64)...))},
		{"float negative zero", "rtv.mix", "float", resealed(mix, replace(at("mix.f"), f64(negZero64)...))},
		{"float32 infinite", "rtv.mix", "float", resealed(mix, replace(at("mix.f32"), f32(infBits32)...))},
		{"float32 negative zero", "rtv.mix", "float", resealed(mix, replace(at("mix.f32"), f32(negZero32)...))},
		{"utf8", "rtv.mix", "utf8", resealed(mix, replace(s+2, '('))},
		{"truncated string", "rtv.mix", "truncated", resealed(mix, replace(s, 0x7f))},
		{"varintPadded before a length past the row", "rtv.mix", "varintPadded", resealed(mix, splice(s, 1, badByte, 0))},
		{"absentBit", "rtv.mix", "absentBit", resealed(mix, replace(area, 0x0d))},
		{"absentBit before a field's utf8", "rtv.mix", "absentBit", resealed(mix, replace(area, 0x0d), replace(s+2, '('))},
		{"bitSet area", "rtv.mix", "bitSet", resealed(mix, replace(area, 0x1b))},
		{"bitSet before absentBit", "rtv.mix", "bitSet", resealed(mix, replace(area, 0x1d))},
		{"member", "rtv.mix", "member", resealed(mix, replace(at("mix.t"), 5))},
		{"member past 2^63", "rtv.mix", "member", resealed(mix, splice(at("mix.t"), 1, binary.AppendUvarint(nil, 1<<64-1)...))},
		{"boolByte", "rtv.mix", "boolByte", resealed(mix, replace(at("mix.obl[0]"), 2))},
		{"bitSet bools", "rtv.mix", "bitSet", resealed(mix, replace(at("mix.bl")+1, 0x0d))},
		{"bitSet before the next field's fault", "rtv.mix", "bitSet", resealed(mix, replace(at("mix.bl")+1, 0x0d), replace(at("mix.obl[0]"), 2))},
		{"count bools", "rtv.mix", "count", resealed(mix, splice(at("mix.bl"), 1, moreBit, 4))},
		{"count map", "rtv.mix", "count", resealed(mix, replace(at("mix.m"), 0x40))},
		{"count past 16777215", "rtv.mix", "count", resealed(mix, splice(at("mix.bl"), 1, slices.Concat(binary.AppendUvarint(nil, maxRows+1), make([]byte, (maxRows+1)/byteAlign))...))},
		{"a Bool count within 8 per byte", "rtv.mix", boolsWithin, resealed(mix, replace(at("mix.bl"), boolsCount))},
		{"bitsMask", "rtv.mix", "bitsMask", resealed(mix, replace(at("mix.fl"), byteAlign))},
		{"case", "rtv.mix", "case", resealed(mix, replace(at("mix.v"), 2))},
		{"selector", "rtv.mix", "selector", resealed(mix, replace(at("mix.u"), 2))},
		{"literal", "rtv.mix", "literal", resealed(mix, splice(at("mix.u")+1, 2, 4, 'b', 'o', 't', 'h'))},
		{"arm never", "rtv.mix", "arm", resealed(mix, replace(at("mix.p"), 2))},
		{"arm past", "rtv.mix", "arm", resealed(mix, replace(at("mix.p"), 3))},
		{"armMismatch", "rtv.mix", "armMismatch", resealed(mix, splice(at("mix.p"), 2, 1, 1, 'x'))},
	}
}

// binNeverCases are BINARY.md §6.3's bit area, DECISIONS 690, on rtv.nev (n's presence bit 0, b's pair 1 and 2, 0x06 as built): a Never? field's presence bit set, after bitSet and absentBit, before any field.
func binNeverCases(t *testing.T, values map[string]binValue) []binCase {
	bv := values["rtv.nev"]
	nev, area, s := bv.file, bv.itemAt(t, "nev: bit area of 3"), bv.itemAt(t, "nev.s")
	return []binCase{
		{"neverPresent", "rtv.nev", "neverPresent", resealed(nev, replace(area, 0x07))},
		{"bitSet before neverPresent", "rtv.nev", "bitSet", resealed(nev, replace(area, 0x0f))},
		{"absentBit before neverPresent", "rtv.nev", "absentBit", resealed(nev, replace(area, 0x05))},
		{"neverPresent before a field's utf8", "rtv.nev", "neverPresent", resealed(nev, replace(area, 0x07), replace(s+1, badByte))},
	}
}

// binCollectionCases are BINARY.md §6.3's collections, nesting and lookups: rtv.mix's map, keyed list and table, rtv.node's levels, rtv.look's ref domain.
func binCollectionCases(t *testing.T, values map[string]binValue) []binCase {
	bv, look, node := values["rtv.mix"], values["rtv.look"], values["rtv.node"].file
	mix, at := bv.file, func(label string) int { return bv.itemAt(t, label) }
	key := at("mix.m{key}")
	row := layoutOf(node).h + u32Width
	domain := look.itemAt(t, "look.$w")
	cells := slices.Concat(binary.AppendUvarint(nil, pastCells), make([]byte, pastCells))
	return []binCase{
		{"keyRepeat map", "rtv.mix", "keyRepeat", resealed(mix, replace(key+5, 'x'))},
		{"keyRepeat before a later key's fault", "rtv.mix", "keyRepeat", resealed(mix, replace(key+3, 'x'), replace(key+5, badByte))},
		{"keyRepeat keyed list", "rtv.mix", "keyRepeat", resealed(mix, replace(at("mix.ks[1].id")+1, 'a'))},
		{"keyRepeat at a run's second", "rtv.mix", "keyRepeat", resealed(mix, replace(at("mix.ks[1].id")+1, 'a'), replace(at("mix.ks[2].id")+1, 'a'))},
		{"an element's fault before its key's repeat", "rtv.mix", "varintPadded", resealed(mix, replace(at("mix.ks[2].id")+1, 'a'), splice(at("mix.ks[2].n"), 1, moreBit, 0))},
		{"keyRepeat table", "rtv.mix", "keyRepeat", resealed(mix, replace(at("mix.tb[1]")+1, 'p'))},
		{"depth", "rtv.node", "depth", resealed(node, splice(row, 2, append(ones(depthPast), 0)...))},
		{"depth 512", "rtv.node", "", resealed(node, splice(row, 2, append(ones(depthOK), 0)...))},
		{"cells", "rtv.look", "cells", resealed(look.file, splice(domain, 1+3*2, cells...))},
		{"domainOrder", "rtv.look", "domainOrder", resealed(look.file, replace(look.itemAt(t, "look.$w[1]")+1, 'c'), replace(look.itemAt(t, "look.$w[2]")+1, 'b'))},
	}
}

// binListCases are plain lists and empty collections (BINARY.md §5.1, §5.4, §6.1 step 14): rtv.ints, [Int](1..=3), opened over its own file and over those of rtv.many (300 rows, two chunks) and rtv.blank (none), whose schema is its own; rtv.bare, an empty keyed list.
func binListCases(t *testing.T, values map[string]binValue) []binCase {
	ints, blank, many := values["rtv.ints"].file, values["rtv.blank"].file, values["rtv.many"].file
	second := int(binary.LittleEndian.Uint32(many[layoutOf(many).dir:]))
	return []binCase{
		{"a list", "rtv.ints", "", ints},
		{"elementCount past a list's bound", "rtv.ints", "elementCount", withElems(t, values["rtv.ints"], listPast)},
		{"elementCount under a list's bound", "rtv.ints", "elementCount", withElems(t, values["rtv.ints"], 0)},
		{"an empty list", "rtv.blank", "", blank},
		{"an empty keyed list", "rtv.bare", "", values["rtv.bare"].file},
		{"trailing after no chunk", "rtv.blank", "trailing", sealed(blank, appendBytes(make([]byte, byteAlign)...))},
		{"a list of two chunks", "rtv.many", "", many},
		{"chunkChecksum list chunk 1", "rtv.many", "chunkChecksum", stale(many, setByte(len(many)-headTail, badByte))},
		{"rowEnd list chunk 1", "rtv.many", "rowEnd", sealed(many, setU32(second, uint32(len(many))))},
		{"a list's row fault in chunk 1", "rtv.many", "varintPadded", sealed(many, padVarint(second+(len(values["rtv.many"].v.V.(*value.List).Elems)-chunkRows)*u32Width))},
	}
}

// withElems is bv's list encoded with n copies of its first element, under its own schema: a row count its count refinement may refuse (BINARY.md §6.1 step 14).
func withElems(t *testing.T, bv binValue, n int) []byte {
	t.Helper()
	list, ok := bv.v.V.(*value.List)
	if !ok || len(list.Elems) == 0 {
		t.Fatalf("%s is no list with an element", bv.v.Name)
	}
	long := *list
	long.Elems = slices.Repeat(list.Elems[:1], n)
	v := *bv.v
	v.V = &long
	file, err := binwire.Encode(&binwire.Input{Pkg: bv.p, Value: &v})
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// padVarint makes the varint at at non-minimal: its byte gains the continuation bit, and the next byte is read as its last.
func padVarint(at int) edit {
	return func(b []byte) []byte { b[at] |= moreBit; b[at+1] = 0; return b }
}

// binUnsortedCases are coded.badges read by a reader given its id block's codes out of order, with their keys alongside: OpenBin sorts them (BINARY.md §5.5).
func binUnsortedCases(t *testing.T, values map[string]binValue) []binCase {
	badges := values["coded.badges"].file
	keys := layoutOf(badges).dir + dirEntryWidth
	return []binCase{
		{"codes in any order", "coded.unsorted", "", badges},
		{"keyCode, codes in any order", "coded.unsorted", "keyCode", sealed(badges, setU64(keys+3*byteAlign, 5))},
		{"noRow, codes in any order", "coded.unsorted", "noRow", withoutEntry(t, values["coded.badges"], removedBadge)},
	}
}
