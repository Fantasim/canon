package cppruntime

import (
	"github.com/fantasim/canonlang/internal/diag"
)

// Places in vector 1 (scalars: H 64, schema vec.Scalars@a1874cf7, one chunk from 64 to 104) and vector 4
// (statuses: H 120, key ends at 0x38, keys at 0x44, order at 0x58, retired bits at 0x68, one chunk from 0x78), and
// the code vector 8's keyTwice case writes twice.
const (
	v1HeadCrc      = 56
	v1HeadZero     = 60
	v1SchemaAt     = 37
	v1DigitAt      = 45
	v1PadAt        = 46
	v1Chunk        = 64
	v1ChunkEnd     = 104
	v1ChunkPad     = 102
	v1Schema       = "vec.Scalars@a1874cf7"
	v1Other        = "vec.Scalars@a1874cf8"
	v4KeyEnds      = 0x38
	v4Keys         = 0x44
	v4KeysPad      = 0x53
	v4Order        = 0x58
	v4OrderPad     = 0x64
	v4Retired      = 0x68
	v4Tail         = 0x70
	v4Chunk        = 0x78
	v8RepeatedCode = 2
)

// headCases are BINARY.md §6.1's steps 1-11 and their ties, on vector 1.
func headCases() []headCase {
	e := diag.E8154
	return []headCase{
		{name: "notData magic", vector: 1, edit: set(1, 0), want: func(f string) string { return e.TextNotData(f) }},
		{name: "notData short", vector: 1, edit: func(b []byte) []byte { return b[:31] }, want: func(f string) string { return e.TextNotData(f) }},
		{name: "version", vector: 1, edit: put32(8, 2), want: func(f string) string { return e.TextVersion(f, 2) }},
		{name: "length size", vector: 1, size: pastMaxFile, want: func(f string) string { return e.TextLength(f, pastMaxFile) }},
		{name: "length size before magic", vector: 1, edit: set(1, 0), size: pastMaxFile, want: func(f string) string { return e.TextLength(f, pastMaxFile) }},
		{name: "length multiple", vector: 1, edit: appendZeros(1), want: func(f string) string { return e.TextLength(f, v1ChunkEnd+1) }},
		{name: "magic before length multiple", vector: 1, edit: both(appendZeros(1), set(1, 0)), want: func(f string) string { return e.TextNotData(f) }},
		{name: "headSize", vector: 1, edit: put32(headSizeAt, v1Chunk+4), want: func(f string) string { return e.TextHeadSize(f, v1Chunk+4) }},
		{name: "headChecksum", vector: 1, stale: flip(v1PadAt), want: func(f string) string { return e.TextHeadChecksum(f, v1HeadCrc) }},
		{name: "headChecksum zero", vector: 1, edit: put32(v1HeadZero, 1), want: func(f string) string { return e.TextHeadChecksum(f, v1HeadCrc) }},
		{name: "headChecksum before flags", vector: 1, stale: func(b []byte) { b[flagsAt] = 2 }, want: func(f string) string { return e.TextHeadChecksum(f, v1HeadCrc) }},
		{name: "schemaLength 0", vector: 1, edit: put16(schemaLenAt, 0), want: func(f string) string { return e.TextSchemaLength(f, 0) }},
		{name: "schemaLength 487", vector: 1, edit: put16(schemaLenAt, 487), want: func(f string) string { return e.TextSchemaLength(f, 487) }},
		{name: "schemaLength fit", vector: 1, edit: put16(schemaLenAt, 31), want: func(f string) string { return e.TextSchemaLength(f, 31) }},
		{name: "schemaForm", vector: 1, edit: set(v1SchemaAt, '#'), want: func(f string) string { return e.TextSchemaForm(f) }},
		{name: "schema", vector: 1, edit: set(v1DigitAt, '8'), want: func(f string) string { return e.TextSchema(f, v1Other, v1Schema) }},
		{name: "schema before kind", vector: 1, edit: both(set(v1DigitAt, '8'), set(kindAt, 1)), want: func(f string) string { return e.TextSchema(f, v1Other, v1Schema) }},
		{name: "kind", vector: 1, edit: set(kindAt, 1), want: func(f string) string { return e.TextKind(f, 1, 0) }},
		{name: "flags bit 1", vector: 1, edit: set(flagsAt, 2), want: func(f string) string { return e.TextFlags(f, 2, 0) }},
		{name: "flags bit 0", vector: 1, edit: set(flagsAt, 1), want: func(f string) string { return e.TextFlags(f, 1, 0) }},
		{name: "reserved 14", vector: 1, edit: set(flagsAt+1, 1), want: func(f string) string { return e.TextReserved(f, flagsAt+1) }},
		{name: "reserved 15", vector: 1, edit: set(flagsAt+2, 1), want: func(f string) string { return e.TextReserved(f, flagsAt+2) }},
		{name: "rowCount", vector: 1, edit: put32(rowCountAt, 2), want: func(f string) string { return e.TextRowCount(f, 2) }},
		{name: "rowCount before padding", vector: 1, edit: both(put32(rowCountAt, 2), set(v1PadAt, 1)), want: func(f string) string { return e.TextRowCount(f, 2) }},
		{name: "rowCount past the limit", vector: 4, edit: put32(rowCountAt, maxRowCount+1), want: func(f string) string { return e.TextRowCount(f, maxRowCount+1) }},
		{name: "padding schema", vector: 1, edit: set(v1PadAt, 1), want: func(f string) string { return e.TextPadding(f, v1PadAt) }},
		{name: "headEnd", vector: 1, edit: func(b []byte) []byte {
			b = append(b[:v1HeadCrc:v1HeadCrc], append(make([]byte, headCrcBytes), b[v1HeadCrc:]...)...)
			return both(put32(headSizeAt, v1Chunk+headCrcBytes), put32(directoryAt, v1ChunkEnd+headCrcBytes))(b)
		}, want: func(f string) string { return e.TextHeadEnd(f, v1HeadCrc) }},
		{name: "elementCount", vector: 4, reader: elementCount(0, 2, "statuses", "..=2"), want: func(f string) string { return e.TextElementCount(f, rowCountAt, "statuses", "..=2") }},
		{name: "elementCount within", vector: 4, reader: elementCount(3, 3, "statuses", "3")},
	}
}

// sectionCases are BINARY.md §6.1's step 12: each section's fit, then its content, then its padding.
func sectionCases() []headCase {
	e := diag.E8154
	return []headCase{
		{name: "section directory", vector: 4, edit: put32(rowCountAt, maxRowCount), want: func(f string) string { return e.TextSection(f, directoryAt, diag.KindBinDirectory) }},
		{name: "section before entry", vector: 4, edit: both(put32(rowCountAt, maxRowCount), put32(directoryAt, 3)), want: func(f string) string { return e.TextSection(f, directoryAt, diag.KindBinDirectory) }},
		{name: "chunkEnd multiple", vector: 5, edit: put32(directoryAt, 0x1621), want: func(f string) string { return e.TextChunkEnd(f, directoryAt, 0) }},
		{name: "chunkEnd decreasing", vector: 5, edit: put32(directoryAt+headCrcBytes, 0x1620), want: func(f string) string { return e.TextChunkEnd(f, directoryAt+headCrcBytes, 1) }},
		{name: "trailing", vector: 1, edit: appendZeros(headCrcBytes), want: func(f string) string { return e.TextTrailing(f, v1ChunkEnd) }},
		{name: "section key ends", vector: 4, edit: put32(rowCountAt, 200), want: func(f string) string { return e.TextSection(f, v4KeyEnds, diag.KindBinKeyColumn) }},
		{name: "section key bytes", vector: 4, edit: put32(v4KeyEnds+8, 200), want: func(f string) string { return e.TextSection(f, v4KeyEnds, diag.KindBinKeyColumn) }},
		{name: "keyEnd decreasing", vector: 4, edit: put32(v4KeyEnds+4, 3), want: func(f string) string { return e.TextKeyEnd(f, v4KeyEnds+4, 1) }},
		{name: "keyEnd past the head", vector: 4, edit: put32(v4KeyEnds, 0x40), want: func(f string) string { return e.TextKeyEnd(f, v4KeyEnds, 0) }},
		{name: "keyText", vector: 4, edit: set(v4Keys, 0xFF), want: func(f string) string { return e.TextKeyText(f, v4Keys, 0) }},
		{name: "padding keys", vector: 4, edit: set(v4KeysPad, 1), want: func(f string) string { return e.TextPadding(f, v4KeysPad) }},
		{name: "section order", vector: 4, edit: put32(v4KeyEnds+8, v4Tail-4-v4Keys), want: func(f string) string { return e.TextSection(f, v4Tail, diag.KindBinOrder) }},
		{name: "order past R", vector: 4, edit: put32(v4Order, 3), want: func(f string) string { return e.TextOrder(f, v4Order) }},
		{name: "order seen", vector: 4, edit: put32(v4Order+4, 1), want: func(f string) string { return e.TextOrder(f, v4Order+4) }},
		{name: "keySort", vector: 4, edit: both(put32(v4Order, 0), put32(v4Order+4, 1)), want: func(f string) string { return e.TextKeySort(f, v4Order+4) }},
		{name: "padding order", vector: 4, edit: set(v4OrderPad, 1), want: func(f string) string { return e.TextPadding(f, v4OrderPad) }},
		{name: "section retired", vector: 4, edit: both(put32(v4KeyEnds+8, 0x60-v4Keys), put32(0x60, 1), put32(0x64, 0), put32(0x68, 2)), want: func(f string) string { return e.TextSection(f, v4Tail, diag.KindBinRetired) }},
		{name: "bitSet retired", vector: 4, edit: set(v4Retired, 0x0C), want: func(f string) string { return e.TextBitSet(f, v4Retired) }},
		{name: "padding retired", vector: 4, edit: set(v4Retired+1, 1), want: func(f string) string { return e.TextPadding(f, v4Retired+1) }},
		{name: "section fns", vector: 7, edit: put32(v4Tail, 0x40), want: func(f string) string { return e.TextSection(f, v4Tail, diag.KindBinFns) }},
		{name: "padding fns", vector: 7, edit: set(0x9c, 1), want: func(f string) string { return e.TextPadding(f, 0x9c) }},
		{name: "rowLength fns", vector: 7, edit: put32(v4Tail, 41), want: func(f string) string { return e.TextRowLength(f, 0x9c, 0) }},
		{name: "flags without fns", vector: 7, reader: func(x *binExpect) { x.flags, x.fns = 0, 0 }, want: func(f string) string { return e.TextFlags(f, 1, 0) }},
	}
}

// chunkCases are BINARY.md §6.2's steps 1-3 and their tie.
func chunkCases() []headCase {
	e := diag.E8154
	return []headCase{
		{name: "chunkChecksum", vector: 1, stale: flip(v1Chunk + 16), want: func(f string) string { return e.TextChunkChecksum(f, v1Chunk, 0) }},
		{name: "chunkChecksum chunk 1", vector: 5, stale: flip(0x1700), want: func(f string) string { return e.TextChunkChecksum(f, 0x1620, 1) }},
		{name: "rowEnd short chunk", vector: 4, edit: func(b []byte) []byte { return put32(directoryAt, v4Chunk+8)(b[:v4Chunk+8]) }, want: func(f string) string { return e.TextRowEnd(f, v4Chunk, 0) }},
		{name: "rowEnd decreasing", vector: 4, edit: put32(v4Chunk+4, 16), want: func(f string) string { return e.TextRowEnd(f, v4Chunk+4, 1) }},
		{name: "rowEnd past its chunk", vector: 1, edit: put32(v1Chunk, 37), want: func(f string) string { return e.TextRowEnd(f, v1Chunk, 0) }},
		{name: "rowEnd chunk 1", vector: 5, edit: put32(0x1624, 2), want: func(f string) string { return e.TextRowEnd(f, 0x1624, 257) }},
		{name: "chunkLength", vector: 1, edit: both(appendZeros(headCrcBytes), put32(directoryAt, v1ChunkEnd+headCrcBytes)), want: func(f string) string { return e.TextChunkLength(f, v1ChunkEnd, 0) }},
		{name: "chunkLength before padding", vector: 1, edit: both(appendZeros(headCrcBytes), set(v1ChunkEnd, 1), set(v1ChunkPad, 1), put32(directoryAt, v1ChunkEnd+headCrcBytes)), want: func(f string) string { return e.TextChunkLength(f, v1ChunkEnd, 0) }},
		{name: "padding chunk", vector: 1, edit: set(v1ChunkPad, 1), want: func(f string) string { return e.TextPadding(f, v1ChunkPad) }},
	}
}

// codedCases are the coded checks of step 12 over vectors 8 and 9 (BINARY.md §5.5): the key's range, its member, the order's repeats, and one row per member.
func codedCases() []headCase {
	e := diag.E8154
	const v8Keys, v8Order = 0x38, 0x58
	return []headCase{
		{name: "keyRange UInt16", vector: 8, edit: put64(v8Keys, 1<<16), want: func(f string) string { return e.TextKeyRange(f, v8Keys, 0) }},
		{name: "keyRange Int32", vector: 9, edit: put64(v8Keys, 1<<31), want: func(f string) string { return e.TextKeyRange(f, v8Keys, 0) }},
		{name: "keyCode", vector: 8, edit: put64(v8Keys+24, 5), want: func(f string) string { return e.TextKeyCode(f, v8Keys+24, 3, "5") }},
		{name: "keyTwice", vector: 8, edit: put64(v8Keys+16, v8RepeatedCode), want: func(f string) string { return e.TextKeyTwice(f, v8Order+8, 1, 2) }},
		{name: "keySort codes", vector: 8, edit: both(put32(v8Order, 1), put32(v8Order+4, 0)), want: func(f string) string { return e.TextKeySort(f, v8Order+4) }},
		{name: "noRow middle", vector: 8, reader: members([]int64{1, 2, 3, 5, 7}, "founder", "veteran", "legacy", "fifth", "champion"), want: func(f string) string { return e.TextNoRow(f, "fifth") }},
		{name: "noRow last", vector: 8, reader: members([]int64{1, 2, 3, 7, 9}, "founder", "veteran", "legacy", "champion", "ninth"), want: func(f string) string { return e.TextNoRow(f, "ninth") }},
		{name: "keyCode before noRow", vector: 8, edit: put64(v8Keys+24, 6), reader: members([]int64{1, 2, 3, 7, 9}, "founder", "veteran", "legacy", "champion", "ninth"), want: func(f string) string { return e.TextKeyCode(f, v8Keys+24, 3, "6") }},
	}
}

// members is a reader whose id block holds these codes and keys, in code order.
func members(codes []int64, keys ...string) func(e *binExpect) {
	return func(e *binExpect) { e.codes, e.codeKeys = codes, keys }
}
