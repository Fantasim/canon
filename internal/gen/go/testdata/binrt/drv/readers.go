package main

import (
	"math"
	"strings"

	"example.com/data/rt"
)

// reader is what a generated reader of one value holds: its head's expectation (its schema given per case) and its
// row reader. A reader whose value has a count refinement takes diag's elementCount template at run time.
type reader struct {
	want  rt.BinExpect
	row   func(*rt.BinReader, int)
	count bool
}

// The values of testdata/binrt (rtv) and of BINARY.md §11's vectors (vec, coded) the tests open.
var readers = map[string]reader{
	"rtv.mix":    {want: rt.BinExpect{Kind: rt.BinValue}, row: func(r *rt.BinReader, _ int) { readMix(r) }},
	"rtv.node":   {want: rt.BinExpect{Kind: rt.BinValue}, row: func(r *rt.BinReader, _ int) { readNode(r) }},
	"rtv.look":   {want: rt.BinExpect{Kind: rt.BinValue}, row: func(r *rt.BinReader, _ int) { readLook(r) }},
	"rtv.nev":    {want: rt.BinExpect{Kind: rt.BinValue}, row: func(r *rt.BinReader, _ int) { readNev(r) }},
	"rtv.items":  {want: rt.BinExpect{Kind: rt.BinKeyed, Key: rt.BinKeyString}, row: readItemRow},
	"rtv.few":    {want: rt.BinExpect{Kind: rt.BinKeyed, Key: rt.BinKeyString, CountMax: 2, Site: "few", Bound: "..=2"}, row: readItemRow, count: true},
	"rtv.ints":   {want: rt.BinExpect{Kind: rt.BinList, CountMin: 1, CountMax: 3, Site: "ints", Bound: "1..=3"}, row: readIntRow, count: true},
	"rtv.blank":  {want: rt.BinExpect{Kind: rt.BinList}, row: readIntRow},
	"rtv.many":   {want: rt.BinExpect{Kind: rt.BinList}, row: readIntRow},
	"rtv.bare":   {want: rt.BinExpect{Kind: rt.BinKeyed, Key: rt.BinKeyString}, row: readItemRow},
	"rtv.shades": {want: rt.BinExpect{Kind: rt.BinKeyed, Key: rt.BinKeyEnum, Members: 3}, row: readShade},
	"rtv.steps":  {want: rt.BinExpect{Kind: rt.BinKeyed, Key: rt.BinKeyInt, KeyMin: math.MinInt8, KeyMax: math.MaxInt8}, row: readStep},
	"rtv.tbl":    {want: rt.BinExpect{Kind: rt.BinTable, Key: rt.BinKeyString}, row: func(r *rt.BinReader, _ int) { readCell(r) }},
	"vec.cells":  {want: rt.BinExpect{Kind: rt.BinTable, Key: rt.BinKeyString}, row: func(r *rt.BinReader, _ int) { readCell(r) }},
	"coded.badges": {want: rt.BinExpect{Kind: rt.BinTable, Key: rt.BinKeyInt, KeyMax: math.MaxUint16,
		Codes: []int64{1, 2, 3, 7}, CodeKeys: []string{"founder", "veteran", "legacy", "champion"}}, row: readBadge},
	"coded.unsorted": {want: rt.BinExpect{Kind: rt.BinTable, Key: rt.BinKeyInt, KeyMax: math.MaxUint16,
		Codes: []int64{7, 1, 3, 2}, CodeKeys: []string{"champion", "founder", "legacy", "veteran"}}, row: readBadge},
	"coded.streams": {want: rt.BinExpect{Kind: rt.BinTable, Key: rt.BinKeyInt, KeyMin: math.MinInt32, KeyMax: math.MaxInt32,
		Codes: []int64{0, 5}, CodeKeys: []string{"main", "side"}}, row: readStream},
}

// in reads a value one level down (BINARY.md §7).
func in(r *rt.BinReader, read func()) {
	r.Push()
	read()
	r.Pop()
}

func bit(b []byte, k int) bool { return b[k>>3]&(1<<(k&7)) != 0 }

func readInt(r *rt.BinReader) int64 { return r.Int(math.MinInt64, math.MaxInt64, "Int") }

// kindNames are rtv.Kind's members, the discriminant an armMismatch names.
var kindNames = []string{"a", "b", "c"}

// readMix is rtv.Mix: its bit area (b; ob's presence and value; p's presence), each field, then the
// dependent p's tag against its discriminant kind (BINARY.md §6.3).
func readMix(r *rt.BinReader) {
	area := r.Area(4, []uint16{1, 2})
	in(r, func() { readInt(r) })
	in(r, func() { r.Int(math.MinInt8, math.MaxInt8, "Int8") })
	in(r, func() { r.Uint(math.MaxUint16, "UInt16") })
	in(r, func() { r.Uint(math.MaxUint64, "UInt64") })
	in(r, func() { r.Float64() })
	in(r, func() { r.Float32() })
	in(r, func() { _ = r.String() })
	in(r, func() { r.Int(-9223372036854, 9223372036854, "Duration") })
	in(r, func() { r.Ordinal(3, rt.BinMember, "rtv.Tone") })
	in(r, func() { r.Bits(r.Count(8)) })
	in(r, func() { readOptBools(r) })
	in(r, func() { r.Mask(7) })
	in(r, func() { readMap(r) })
	in(r, func() { readKeyed(r) })
	in(r, func() { readTable(r) })
	in(r, func() { readPrize(r) })
	in(r, func() { readUnion(r) })
	kind := 0
	in(r, func() { kind = r.Ordinal(3, rt.BinMember, "rtv.Kind") })
	if !bit(area, 3) {
		return
	}
	tagAt, tag := r.Offset(), 0
	in(r, func() { tag = readP(r) })
	if !r.Failed() && tag != kind {
		r.Refuse(tagAt, templates["armMismatch"], "Mix.p", kindNames[kind])
	}
}

// readOptBools is a [Bool?]: its count, its presence bits, then a byte per present element.
func readOptBools(r *rt.BinReader) {
	n := r.Count(8)
	present := r.Bits(n)
	for k := range n {
		if bit(present, k) {
			in(r, func() { r.Byte() })
		}
	}
}

// readMap is a {String: Int}: its keys, each read, then their first repeat; then its values.
func readMap(r *rt.BinReader) {
	n := r.Count(1)
	var keys []string
	var at []int64
	for k := 0; k < n && !r.Failed(); k++ {
		off, s := r.Offset(), ""
		in(r, func() { s = r.String() })
		if !r.Failed() {
			keys, at = append(keys, s), append(at, off)
		}
	}
	rt.FirstRepeat(r, keys, at, strings.Compare)
	for range n {
		in(r, func() { readInt(r) })
	}
}

// readKeyed is a [Item] keyed by id: each element read whole, then the first repeat of their keys.
func readKeyed(r *rt.BinReader) {
	n := r.Count(1)
	var keys []string
	var at []int64
	for k := 0; k < n && !r.Failed(); k++ {
		off, id := r.Offset(), ""
		in(r, func() { id = readItem(r) })
		if !r.Failed() {
			keys, at = append(keys, id), append(at, off)
		}
	}
	rt.FirstRepeat(r, keys, at, strings.Compare)
}

// readTable is a table Cell inside a value: its retired bits, its keys and their first repeat, its records.
func readTable(r *rt.BinReader) {
	n := r.Count(1)
	r.Bits(n)
	var keys []string
	var at []int64
	for k := 0; k < n && !r.Failed(); k++ {
		off, s := r.Offset(), ""
		in(r, func() { s = r.String() })
		if !r.Failed() {
			keys, at = append(keys, s), append(at, off)
		}
	}
	rt.FirstRepeat(r, keys, at, strings.Compare)
	for range n {
		in(r, func() { readCell(r) })
	}
}

// readPrize is a Prize: its case, then coins' field.
func readPrize(r *rt.BinReader) {
	if r.Ordinal(2, rt.BinCase, "rtv.Prize") == 0 {
		in(r, func() { readInt(r) })
	}
}

// readUnion is a String | "both": its selector, then a base String that is not "both" (`literal`).
func readUnion(r *rt.BinReader) {
	const typ = `String | "both"`
	at := r.Offset()
	if r.Ordinal(2, rt.BinSelector, typ) != 0 {
		return
	}
	if s := r.String(); !r.Failed() && s == "both" {
		r.Literal(at, typ)
	}
}

// readP is a P(kind): its tag, an arm that holds a value, then the arm's value one level down.
func readP(r *rt.BinReader) int {
	m := r.Ordinal(3, rt.BinArm, "rtv.P(*)", 2)
	in(r, func() {
		if m == 0 {
			readInt(r)
		} else {
			_ = r.String()
		}
	})
	return m
}

// readNode is a Node: its bit area, then its next Node one level down when present.
func readNode(r *rt.BinReader) {
	if area := r.Area(1, nil); bit(area, 0) {
		in(r, func() { readNode(r) })
	}
}

// readNev is a Nev: its bit area (n's presence bit 0, refused set after b's pair 1 and 2), then s.
func readNev(r *rt.BinReader) {
	r.Area(3, []uint16{1, 2}, 0)
	in(r, func() { _ = r.String() })
}

// readLook is a Look: k, then the lookup w over a ref domain, one level down: its key count and
// keys, its cell count (`cells`), its keys against the reader's domain, then its cells.
func readLook(r *rt.BinReader) {
	r.Area(0, nil)
	in(r, func() { readInt(r) })
	in(r, func() {
		start := r.Offset()
		n := r.Count(1)
		keys := make([]string, 0, n)
		at := make([]int64, 0, n)
		for range n {
			at = append(at, r.Offset())
			in(r, func() { keys = append(keys, r.String()) })
		}
		cells := r.Cells(start, uint64(n))
		checkDomain(r, start, keys, at)
		for range cells {
			in(r, func() { readInt(r) })
		}
	})
}

// lookDomain is the reader's domain of Look.w: tbl's keys, retired ones included.
var lookDomain = []string{"a", "b", "c"}

// checkDomain judges a ref domain's keys: strictly increasing (`domainOrder`), then the reader's (`domain`).
func checkDomain(r *rt.BinReader, start int64, keys []string, at []int64) {
	if r.Failed() {
		return
	}
	for k := 1; k < len(keys); k++ {
		if keys[k] <= keys[k-1] {
			r.Refuse(at[k], templates["domainOrder"], "Look.$w")
			return
		}
	}
	if strings.Join(keys, "\x00") != strings.Join(lookDomain, "\x00") {
		r.Refuse(start, templates["domain"], "Look.$w")
	}
}

// readItem is an Item: its id and n; it is its id.
func readItem(r *rt.BinReader) string {
	r.Area(0, nil)
	id := ""
	in(r, func() { id = r.String() })
	in(r, func() { readInt(r) })
	return id
}

// readIntRow is a list's row, an Int.
func readIntRow(r *rt.BinReader, _ int) { readInt(r) }

func readItemRow(r *rt.BinReader, _ int) { r.CheckStringKey(readItem(r)) }

// readShade is a Shade, keyed by its tone.
func readShade(r *rt.BinReader, _ int) {
	r.Area(0, nil)
	tone := 0
	in(r, func() { tone = r.Ordinal(3, rt.BinMember, "rtv.Tone") })
	in(r, func() { readInt(r) })
	r.CheckEnumKey(tone)
}

// readStep is a Step, keyed by its Int8 at.
func readStep(r *rt.BinReader, _ int) {
	r.Area(0, nil)
	var at int64
	in(r, func() { at = r.Int(math.MinInt8, math.MaxInt8, "Int8") })
	in(r, func() { readInt(r) })
	r.CheckIntKey(at)
}

// readCell is a Cell: its bit area, n, then sq when present.
func readCell(r *rt.BinReader) {
	area := r.Area(1, nil)
	in(r, func() { readInt(r) })
	if bit(area, 0) {
		in(r, func() { readInt(r) })
	}
}

// readBadge is a coded Badge: its code, the row's code in the head, then its label.
func readBadge(r *rt.BinReader, _ int) {
	r.Area(0, nil)
	var code uint64
	in(r, func() { code = r.Uint(math.MaxUint16, "UInt16") })
	in(r, func() { _ = r.String() })
	r.CheckIntKey(int64(code))
}

// readStream is a coded Stream: its index, an Int32 refined 0.. (`value`), the row's code in the head.
func readStream(r *rt.BinReader, _ int) {
	r.Area(0, nil)
	at := r.Offset()
	var index int64
	in(r, func() { index = r.Int(math.MinInt32, math.MaxInt32, "Int32") })
	if !r.Failed() && index < 0 {
		r.Refuse(at, templates["value"], "Stream.index", "0..")
	}
	r.CheckIntKey(index)
}
