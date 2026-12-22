package binwire_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/value"
)

// refusalCase is one hostile file (ADR-0028 §9.2's directed set): a sample, the mutation of its file (checksums resealed unless said), the BINARY.md §8 item it breaks (0 for a §6 step no item lists), the refusal Decode gives and, for a file of two faults, the variant of the other.
type refusalCase struct {
	name, sample string
	item         int
	mutate       func([]byte) []byte
	build        func(t testing.TB, all map[string]sample) []byte
	against      string
	claim        int64
	variant      string
	then         string
	offset       int64
	text         func(file string) string
}

// typ is a Type argument with its text.
type typ string

// The literal unions of vec.misc's side, fix.tag and mem.h's u, as a refusal names them.
var (
	sideUnion = typ(`vec.Side | "both"`)
	tagUnion  = typ(`String | "a"`)
	refUnion  = typ(`ref mem.evs | "ea"`)
)

func (t typ) String() string { return string(t) }

var (
	e     = diag.E8154
	cutTo = func(n int) func([]byte) []byte { return func(b []byte) []byte { return b[:n] } }
	plus  = func(tail ...byte) func([]byte) []byte { return func(b []byte) []byte { return append(b, tail...) } }
	stale = func(at int, x byte) func([]byte) []byte { return func(b []byte) []byte { b[at] ^= x; return b } }
	set32 = func(at, x int) func([]byte) []byte {
		return func(b []byte) []byte { put32(b, at, x); return bindiff.Reseal(b) }
	}
	setAll = func(at int, xs ...byte) func([]byte) []byte {
		return func(b []byte) []byte { copy(b[at:], xs); return bindiff.Reseal(b) }
	}
)

// refusalCases are one hostile file per E8154 variant Decode reports and per BINARY.md §8 item.
var refusalCases = []refusalCase{
	{name: "magic flipped", sample: "vec.scalars", item: 1, mutate: setByte(1, 'X'), variant: "notData", offset: -1,
		text: e.TextNotData},
	{name: "a 31-byte file", sample: "vec.scalars", item: 1, mutate: cutTo(31), variant: "notData", offset: -1,
		text: e.TextNotData},
	{name: "version 2", sample: "vec.scalars", item: 1, mutate: set32(8, 2), variant: "version", offset: -1,
		text: func(f string) string { return e.TextVersion(f, 2) }},
	{name: "a byte appended", sample: "vec.scalars", item: 12, mutate: plus(0), variant: "length", offset: -1,
		text: func(f string) string { return e.TextLength(f, 105) }},
	{name: "2^30 + 8 bytes, before the magic", sample: "vec.scalars", item: 12, mutate: cutTo(32), claim: 1<<30 + 8,
		variant: "length", offset: -1, text: func(f string) string { return e.TextLength(f, 1<<30+8) }},
	{name: "H + 4", sample: "vec.scalars", item: 2, mutate: set32(16, 68), variant: "headSize", offset: 16,
		text: func(f string) string { return e.TextHeadSize(f, 68) }},
	{name: "a head byte flipped", sample: "vec.scalars", item: 3, mutate: stale(0x2e, 1), variant: "headChecksum",
		offset: 56, text: func(f string) string { return e.TextHeadChecksum(f, 56) }},
	{name: "the head checksum's zero word 1", sample: "vec.scalars", item: 1, mutate: setAll(60, 1),
		variant: "headChecksum", offset: 56, text: func(f string) string { return e.TextHeadChecksum(f, 56) }},
	{name: "L = 0", sample: "vec.scalars", item: 1, mutate: setAll(24, 0, 0), variant: "schemaLength", offset: 24,
		text: func(f string) string { return e.TextSchemaLength(f, 0) }},
	{name: "L = 487", sample: "vec.scalars", item: 1, mutate: setAll(24, 0xe7, 1), variant: "schemaLength",
		offset: 24, text: func(f string) string { return e.TextSchemaLength(f, 487) }},
	{name: "@ written #", sample: "vec.scalars", item: 21, mutate: setByte(37, '#'), variant: "schemaForm",
		offset: 26, text: e.TextSchemaForm},
	{name: "another value's schema", sample: "vec.scalars", item: 16, against: "vec.opts", variant: "schema",
		offset: -1, text: func(f string) string { return e.TextSchema(f, "vec.Scalars@a1874cf7", "vec.Opts@8d4b2721") }},
	{name: "kind 3 written 2", sample: "vec.statuses", item: 16, mutate: setByte(12, 2), variant: "kind", offset: 12,
		text: func(f string) string { return e.TextKind(f, 2, 3) }},
	{name: "flag bit 1", sample: "vec.scalars", item: 1, mutate: setByte(13, 2), variant: "flags", offset: 13,
		text: func(f string) string { return e.TextFlags(f, 2, 0) }},
	{name: "flag bit 0 without $fns", sample: "vec.scalars", item: 1, mutate: setByte(13, 1), variant: "flags",
		offset: 13, text: func(f string) string { return e.TextFlags(f, 1, 0) }},
	{name: "byte 15", sample: "vec.scalars", item: 1, mutate: setByte(15, 1), variant: "reserved", offset: 15,
		text: func(f string) string { return e.TextReserved(f, 15) }},
	{name: "R = 2 on a value file", sample: "vec.scalars", item: 16, mutate: set32(20, 2), variant: "rowCount",
		offset: 20, text: func(f string) string { return e.TextRowCount(f, 2) }},
	{name: "schema padding", sample: "vec.scalars", item: 4, mutate: setByte(0x2e, 1), variant: "padding",
		offset: 0x2e, text: func(f string) string { return e.TextPadding(f, 0x2e) }},
	{name: "a section's padding", sample: "vec.statuses", item: 4, mutate: setByte(0x53, 1), variant: "padding",
		offset: 0x53, text: func(f string) string { return e.TextPadding(f, 0x53) }},
	{name: "a chunk's padding", sample: "vec.scalars", item: 4, mutate: setByte(0x66, 1), variant: "padding",
		offset: 0x66, text: func(f string) string { return e.TextPadding(f, 0x66) }},
	{name: "a directory past the head", sample: "vec.statuses", item: 12, mutate: set32(20, 1<<24-1),
		variant: "section", offset: 0x30,
		text: func(f string) string { return e.TextSection(f, 0x30, diag.KindBinDirectory) }},
	{name: "a $fns row end past the head", sample: "flow.statuses", item: 2, mutate: set32(0x70, 0x100),
		variant: "section", offset: 0x70, text: func(f string) string { return e.TextSection(f, 0x70, diag.KindBinFns) }},
	{name: "a $fns row end one byte past its value", sample: "flow.statuses", item: 2, mutate: set32(0x70, 0x29),
		variant: "rowLength", offset: 0x9c, text: func(f string) string { return e.TextRowLength(f, 0x9c, 0) }},
	{name: "an end not a multiple of 8", sample: "vec.scalars", item: 2, mutate: set32(0x30, 0x69), variant: "chunkEnd",
		offset: 0x30, text: func(f string) string { return e.TextChunkEnd(f, 0x30, 0) }},
	{name: "8 bytes after the last chunk", sample: "vec.scalars", item: 5, mutate: plus(0, 0, 0, 0, 0, 0, 0, 0),
		variant: "trailing", offset: 104, text: func(f string) string { return e.TextTrailing(f, 104) }},
	{name: "a key end decreasing", sample: "vec.statuses", item: 2, mutate: set32(0x3c, 3), variant: "keyEnd",
		offset: 0x3c, text: func(f string) string { return e.TextKeyEnd(f, 0x3c, 1) }},
	{name: "a key byte 0xFF", sample: "vec.statuses", item: 7, mutate: setByte(0x44, 0xff), variant: "keyText",
		offset: 0x44, text: func(f string) string { return e.TextKeyText(f, 0x44, 0) }},
	{name: "an enum key at the member count", sample: "fix.swatches", item: 10, mutate: set32(0x38, 3),
		variant: "keyRange", offset: 0x38, text: func(f string) string { return e.TextKeyRange(f, 0x38, 0) }},
	{name: "a key-column code past Int32", sample: "coded.streams", item: 10, mutate: codeAt(0x40, 1<<31),
		variant: "keyRange", offset: 0x40, text: func(f string) string { return e.TextKeyRange(f, 0x40, 1) }},
	{name: "a key-column code 7 written 5", sample: "coded.badges", item: 10, mutate: codeAt(0x50, 5),
		variant: "keyCode", offset: 0x50, text: func(f string) string { return e.TextKeyCode(f, 0x50, 3, "5") }},
	{name: "an order entry equal to R", sample: "vec.statuses", item: 14, mutate: set32(0x58, 3), variant: "order",
		offset: 0x58, text: func(f string) string { return e.TextOrder(f, 0x58) }},
	{name: "key column 1, 2, 2, 7", sample: "coded.badges", item: 13, mutate: codeAt(0x48, 2), variant: "keyTwice",
		offset: 0x60, text: func(f string) string { return e.TextKeyTwice(f, 0x60, 1, 2) }},
	{name: "order 1, 0, 2, 3", sample: "coded.badges", item: 14, mutate: orderOf(0x58, 1, 0, 2, 3),
		variant: "keySort", offset: 0x5c, text: func(f string) string { return e.TextKeySort(f, 0x5c) }},
	{name: "R = 3 without champion", sample: "coded.badges", item: 16, build: withoutLastRow, variant: "noRow",
		offset: -1, text: func(f string) string { return e.TextNoRow(f, "champion") }},
	{name: "a retired bit past R", sample: "vec.statuses", item: 8, mutate: setByte(0x68, 0x0c), variant: "bitSet",
		offset: 0x68, text: func(f string) string { return e.TextBitSet(f, 0x68) }},
	{name: "a bit past a record's bit area", sample: "vec.scalars", item: 8, mutate: editRow(at(0, 3)),
		variant: "bitSet", offset: 0x44, text: func(f string) string { return e.TextBitSet(f, 0x44) }},
	{name: "8 bytes before the head checksum", sample: "vec.scalars", item: 2, mutate: headGrown, variant: "headEnd",
		offset: 0x38, text: func(f string) string { return e.TextHeadEnd(f, 0x38) }},
	{name: "a chunk byte flipped", sample: "vec.scalars", item: 3, mutate: stale(0x45, 1), variant: "chunkChecksum",
		offset: 64, text: func(f string) string { return e.TextChunkChecksum(f, 64, 0) }},
	{name: "a row end decreasing", sample: "vec.statuses", item: 2, mutate: set32(0x7c, 16), variant: "rowEnd",
		offset: 0x7c, text: func(f string) string { return e.TextRowEnd(f, 0x7c, 1) }},
	{name: "a chunk 8 bytes longer", sample: "vec.scalars", item: 4, mutate: chunkGrown, variant: "chunkLength",
		offset: 104, text: func(f string) string { return e.TextChunkLength(f, 104, 0) }},
	{name: "a row one byte longer", sample: "vec.scalars", item: 5, mutate: editRow(appended(0)),
		variant: "rowLength", offset: 0x66, text: func(f string) string { return e.TextRowLength(f, 0x66, 0) }},
	{name: "a keyed list's key field changed", sample: "fix.awards", item: 15, mutate: setByte(0x60, 1),
		variant: "keyField", offset: 0x60, text: func(f string) string { return e.TextKeyField(f, 0x60, 0) }},
	{name: "row 3's code field 6", sample: "coded.badges", item: 15, mutate: setByte(0xa2, 6), variant: "codeField",
		offset: 0xa2, text: func(f string) string { return e.TextCodeField(f, 0xa2, 3) }},
	{name: "a string's length past its row", sample: "vec.scalars", item: 5, mutate: editRow(at(27, 7)),
		variant: "truncated", offset: 0x5f, text: func(f string) string { return e.TextTruncated(f, 0x5f) }},
	{name: "a tenth byte 0x81", sample: "vec.scalars", item: 6, mutate: editRow(tenthByte),
		variant: "varintLong", offset: 0x4a, text: func(f string) string { return e.TextVarintLong(f, 0x4a) }},
	{name: "0x01 written 0x81 0x00", sample: "vec.scalars", item: 6, mutate: editRow(padded),
		variant: "varintPadded", offset: 0x65, text: func(f string) string { return e.TextVarintPadded(f, 0x65) }},
	{name: "a UInt8 written 256", sample: "fix.probe", item: 7, mutate: editRow(spliced(6, 1, 0x80, 2)),
		variant: "intRange", offset: 0x4a, text: func(f string) string { return e.TextIntRange(f, 0x4a, typ("UInt8")) }},
	{name: "a coded ref's code past Int32", sample: "coded.rewards", item: 7, mutate: rewardsStream,
		variant: "intRange", offset: 0x4d, text: func(f string) string { return e.TextIntRange(f, 0x4d, typ("Int32")) }},
	{name: "a present [Bool?] element 2", sample: "fix.slots", item: 7, mutate: editRow(at(2, 2)),
		variant: "boolByte", offset: 0x46, text: func(f string) string { return e.TextBoolByte(f, 0x46, 2) }},
	{name: "a Float NaN", sample: "vec.scalars", item: 7, mutate: editRow(spliced(15, 8, 0, 0, 0, 0, 0, 0, 0xf8, 0x7f)),
		variant: "float", offset: 0x53, text: func(f string) string { return e.TextFloat(f, 0x53) }},
	{name: "a string byte 0xC0", sample: "vec.scalars", item: 7, mutate: editRow(at(28, 0xc0)), variant: "utf8",
		offset: 0x5f, text: func(f string) string { return e.TextUtf8(f, 0x5f) }},
	{name: "an absent Bool's value bit", sample: "vec.opts", item: 8, mutate: editRow(at(0, 0x0d)),
		variant: "absentBit", offset: 0x44, text: func(f string) string { return e.TextAbsentBit(f, 0x44) }},
	{name: "a Never? field's presence bit", sample: "fix.nev", item: 9, mutate: editRow(at(0, 0x07)),
		variant: "neverPresent", offset: 0x44, text: func(f string) string { return e.TextNeverPresent(f, 0x44) }},
	{name: "a Never? result's presence bit", sample: "nfn.r", item: 9, mutate: editRow(at(0, 0x01)),
		variant: "neverPresent", offset: 0x3c, text: func(f string) string { return e.TextNeverPresent(f, 0x3c) }},
	{name: "an ordinal at the member count", sample: "vec.scalars", item: 10, mutate: editRow(at(33, 3)),
		variant: "member", offset: 0x65, text: func(f string) string { return e.TextMember(f, 0x65, 3, typ("vec.Element")) }},
	{name: "an ordinal of 2^64-1", sample: "vec.scalars", item: 10,
		mutate: editRow(spliced(33, 1, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01)), variant: "member",
		offset: 0x65, text: func(f string) string { return e.TextMember(f, 0x65, math.MaxUint64, typ("vec.Element")) }},
	{name: "a case at the case count", sample: "vec.drop", item: 10, mutate: editRow(at(1, 3)), variant: "case",
		offset: 0x45, text: func(f string) string { return e.TextCase(f, 0x45, 3, typ("vec.Reward")) }},
	{name: "a selector past the literals", sample: "vec.misc", item: 10, mutate: editRow(at(12, 2)),
		variant: "selector", offset: 0x50,
		text: func(f string) string { return e.TextSelector(f, 0x50, 2, sideUnion) }},
	{name: "an arm naming Never", sample: "fix.task", item: 10, mutate: editRow(at(2, 2)), variant: "arm",
		offset: 0x46, text: func(f string) string { return e.TextArm(f, 0x46, 2, typ("fix.P(*)")) }},
	{name: "an arm tag of 2^64-1", sample: "fix.task", item: 10,
		mutate: editRow(spliced(2, 1, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01)), variant: "arm",
		offset: 0x46, text: func(f string) string { return e.TextArm(f, 0x46, math.MaxUint64, typ("fix.P(*)")) }},
	{name: "a base equal to a literal", sample: "fix.tag", item: 18, mutate: editRow(at(2, 'a')), variant: "literal",
		offset: 0x44, text: func(f string) string { return e.TextLiteral(f, 0x44, tagUnion) }},
	{name: "a bits mask bit no code holds", sample: "vec.opts", item: 11, mutate: editRow(at(8, 0x0d)),
		variant: "bitsMask", offset: 0x4c, text: func(f string) string { return e.TextBitsMask(f, 0x4c) }},
	{name: "a count of 16777215 with 3 bytes left", sample: "fix.probe", item: 12,
		mutate: editRow(spliced(4, 1, 0xff, 0xff, 0xff, 0x07)), variant: "count", offset: 0x48,
		text: func(f string) string { return e.TextCount(f, 0x48) }},
	{name: "8193 cells", sample: "fix.carrier", item: 12, mutate: setAll(0x3d, 0x81, 0x40), variant: "cells",
		offset: 0x3c, text: func(f string) string { return e.TextCells(f, 0x3c) }},
	{name: "two equal map keys", sample: "fix.probe", item: 13, mutate: editRow(at(11, 'a')), variant: "keyRepeat",
		offset: 0x4e, text: func(f string) string { return e.TextKeyRepeat(f, 0x4e) }},
	{name: "two equal keyed-list keys", sample: "fix.probe", item: 13, mutate: editRow(at(19, 'a')),
		variant: "keyRepeat", offset: 0x56, text: func(f string) string { return e.TextKeyRepeat(f, 0x56) }},
	{name: "513 levels", sample: "fix.tree", item: 17, mutate: withRow(deepRow()), variant: "depth",
		offset: 0x44 + 512, text: func(f string) string { return e.TextDepth(f, 0x44+512) }},
	{name: "an in-record tag mismatch", sample: "fix.task", item: 20, mutate: editRow(at(2, 1)),
		variant: "armMismatch", offset: 0x46, text: func(f string) string { return e.TextArmMismatch(f, 0x46, "Task.p", "a") }},
	{name: "a ref ending at a code, into the file's own list, naming a key it lacks", sample: "fix.peers",
		mutate: setByte(0x55, 2), variant: "noEntry", offset: 0x55,
		text: func(f string) string { return e.TextNoEntry(f, 0x55, "Peer.peer", "veteran") }},
	{name: "an enum-keyed ref naming a key the file lacks, by its wire", sample: "fix.shades", mutate: setByte(0x55, 1),
		variant: "noEntry", offset: 0x55, text: func(f string) string { return e.TextNoEntry(f, 0x55, "Shade.next", "C") }},
	{name: "a package lookup cell past its refinement", sample: "fns.carrier", mutate: setByte(0x3f, 0x0c), variant: "value",
		offset: 0x3f, text: func(f string) string { return e.TextValue(f, 0x3f, "$cap()", "..=5") }},
	{name: "a nested arm's tag 0 where its bound discriminant other is b", sample: "fix.nest", item: 20,
		mutate: withRow([]byte{0, 1, 0, 0, 2}), variant: "armMismatch", offset: 0x47,
		text: func(f string) string { return e.TextArmMismatch(f, 0x47, "Nest.r", "b") }},
	{name: "a dependent element's tag 1 where kind is a", sample: "fix.multi", item: 20,
		mutate: withRow([]byte{0, 1, 1, 0, 1, 1, 'x', 0, 2}), variant: "armMismatch", offset: 0x46,
		text: func(f string) string { return e.TextArmMismatch(f, 0x46, "Multi.ps[]", "a") }},
	{name: "a dependent map value's tag 1 where kind is a", sample: "fix.multi", item: 20,
		mutate: withRow([]byte{0, 1, 0, 0, 1, 1, 'x', 1, 0}), variant: "armMismatch", offset: 0x4b,
		text: func(f string) string { return e.TextArmMismatch(f, 0x4b, "Multi.byName{value}", "a") }},
	{name: "a no-match type's value with its argument o absent", sample: "fix.nonearg", mutate: withRow([]byte{2, 0x0a}),
		variant: "noneArg", offset: 0x45, text: func(f string) string { return e.TextNoneArg(f, 0x45, "NoneArg.w") }},
	{name: "a dependent value with its discriminant o absent", sample: "fix.nonedisc", mutate: withRow([]byte{2, 0, 0x0a}),
		variant: "noneArg", offset: 0x45, text: func(f string) string { return e.TextNoneArg(f, 0x45, "NoneDisc.w") }},
	{name: "a dependent value with its other argument b absent", sample: "fix.noneother",
		mutate: withRow([]byte{2, 2, 'k', 'a', 0, 0x0a}), variant: "noneArg", offset: 0x48,
		text: func(f string) string { return e.TextNoneArg(f, 0x48, "NoneOther.w") }},
	{name: "a Bool by an absent argument, in the bit area", sample: "fix.noneflags", mutate: withRow([]byte{6, 1, 1}),
		variant: "noneArg", offset: 0x44, text: func(f string) string { return e.TextNoneArg(f, 0x44, "NoneFlags.f") }},
	{name: "Bools by an absent argument, in a bit set", sample: "fix.noneflags", mutate: withRow([]byte{0, 1, 1}),
		variant: "noneArg", offset: 0x46, text: func(f string) string { return e.TextNoneArg(f, 0x46, "NoneFlags.fs[]") }},
	{name: "a ref code 4", sample: "coded.rewards", item: 10, mutate: setByte(0x49, 4), variant: "unknownValue",
		offset: 0x49, text: func(f string) string { return e.TextUnknownValue(f, 0x49, "Reward.badge", "4") }},
	{name: "a same-value ref key no row has", sample: "vec.statuses", mutate: setByte(0x8e, 'x'),
		variant: "noEntry", offset: 0x8b, text: func(f string) string { return e.TextNoEntry(f, 0x8b, "Status.next[]", "clxsed") }},
	{name: "an integer domain lo 1", sample: "fix.carrier", item: 19, mutate: setByte(0x3c, 2), variant: "domain",
		offset: 0x3c, text: func(f string) string { return e.TextDomain(f, 0x3c, "$bonus") }},
	{name: "a ref domain's keys swapped", sample: "flow.statuses", item: 19,
		mutate:  setAll(0x75, append(append([]byte{4}, "open"...), append([]byte{6}, "closed"...)...)...),
		variant: "domainOrder", offset: 0x7a, text: func(f string) string { return e.TextDomainOrder(f, 0x7a, "$canTransition") }},
	{name: "a refined Int past its bound", sample: "fix.probe", mutate: editRow(at(0, 0)), variant: "value",
		offset: 0x44, text: func(f string) string { return e.TextValue(f, 0x44, "Probe.level", "1..=120") }},
	{name: "a String past its length", sample: "fix.probe", mutate: editRow(spliced(1, 3, 9, 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i')),
		variant: "byteLength", offset: 0x45, text: func(f string) string { return e.TextByteLength(f, 0x45, "Probe.code", "..=8") }},
	{name: "a list past its count", sample: "fix.probe", mutate: editRow(spliced(4, 2, 4, 2, 2, 2, 2)),
		variant: "elementCount", offset: 0x48, text: func(f string) string { return e.TextElementCount(f, 0x48, "Probe.tags", "..=3") }},
	{name: "a top-level list past its count", sample: "fix.capped", build: threeRows, variant: "elementCount",
		offset: 20, text: func(f string) string { return e.TextElementCount(f, 20, "capped", "..=2") }},
}

// at sets byte i of a row to x.
func at(i int, x byte) func([]byte) []byte {
	return func(r []byte) []byte { r[i] = x; return r }
}

// appended adds bytes after a row.
func appended(xs ...byte) func([]byte) []byte {
	return func(r []byte) []byte { return append(r, xs...) }
}

// spliced replaces n bytes of a row at i with xs.
func spliced(i, n int, xs ...byte) func([]byte) []byte {
	return func(r []byte) []byte { return slices.Concat(r[:i], xs, r[i+n:]) }
}

// tenthByte ends vec.scalars' row with a u64 whose tenth byte is 0x81, the row's end right after (BINARY.md §3).
func tenthByte(r []byte) []byte { return tenthByteOf(0x81)(r) }

// tenthByteOf ends vec.scalars' row with a u64 whose tenth byte is x, the row's end right after.
func tenthByteOf(x byte) func([]byte) []byte {
	return func(r []byte) []byte {
		return slices.Concat(r[:6], []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, x})
	}
}

// padded writes vec.scalars' last byte, 0x01, as 0x81 0x00.
func padded(r []byte) []byte { return append(r[:33], 0x81, 0x00) }

// codeAt writes an i64 code at at.
func codeAt(at int, x int64) func([]byte) []byte {
	return func(b []byte) []byte { put64(b, at, x); return bindiff.Reseal(b) }
}

// orderOf writes an order section at at.
func orderOf(at int, rows ...int) func([]byte) []byte {
	return func(b []byte) []byte {
		for i, r := range rows {
			put32(b, at+4*i, r)
		}
		return bindiff.Reseal(b)
	}
}

// rewardsStream writes Vector 10's stream code as 2^31, a svarint past Int32.
func rewardsStream(b []byte) []byte {
	h := headSize(b)
	rows := slices.Concat(b[h+8:h+8+5], []byte{0x80, 0x80, 0x80, 0x80, 0x10}, b[h+8+6:h+8+9])
	chunk := slices.Concat(le32(10), le32(13), rows)
	chunk = append(chunk, make([]byte, pad8(len(chunk))-len(chunk))...)
	out := append(slices.Clone(b[:h]), chunk...)
	put32(out, dirAt(out), len(out))
	return bindiff.Reseal(out)
}

func le32(x int) []byte { b := make([]byte, 4); put32(b, 0, x); return b }

// headGrown inserts 8 zero bytes before the head checksum, H and the directory moved by 8.
func headGrown(b []byte) []byte {
	h := headSize(b)
	out := slices.Concat(b[:h-8], make([]byte, 8), b[h-8:])
	put32(out, 16, h+8)
	put32(out, dirAt(out), u32(out, dirAt(out))+8)
	return bindiff.Reseal(out)
}

// chunkGrown makes the chunk 8 bytes longer than its rows, the directory moved.
func chunkGrown(b []byte) []byte {
	out := append(slices.Clone(b), make([]byte, 8)...)
	put32(out, dirAt(out), len(out))
	return bindiff.Reseal(out)
}

// deepRow is fix.tree's row nested 513 levels: 512 present `next`, then none.
func deepRow() []byte { return append(slices.Repeat([]byte{1}, 512), 0) }

// withoutLastRow is coded.badges encoded without its last row, under the same schema.
func withoutLastRow(t testing.TB, all map[string]sample) []byte {
	s := mustSample(t, all, "coded.badges")
	v := *s.v
	set := *v.Type.Coded
	set.Keys, set.Codes, set.Retired = set.Keys[:3], set.Codes[:3], set.Retired[:3]
	v.Type.Coded = &set
	tbl := *v.V.(*value.Table)
	tbl.Entries = tbl.Entries[:3]
	v.V = &tbl
	b, err := binwire.Encode(&binwire.Input{Pkg: s.p, Value: &v})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// threeRows is fix.capped encoded with a third row, past its count refinement.
func threeRows(t testing.TB, all map[string]sample) []byte {
	s := mustSample(t, all, "fix.capped")
	v := *s.v
	l := *v.V.(*value.List)
	l.Elems = append(slices.Clone(l.Elems), l.Elems[0])
	v.V = &l
	b, err := binwire.Encode(&binwire.Input{Pkg: s.p, Value: &v})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fileOf is a case's hostile file and the sample its value is.
func (c refusalCase) fileOf(t testing.TB, all map[string]sample) ([]byte, sample) {
	s := mustSample(t, all, c.sample)
	file := slices.Clone(s.file)
	switch {
	case c.build != nil:
		file = c.build(t, all)
	case c.mutate != nil:
		file = c.mutate(file)
	}
	if c.against != "" {
		s = mustSample(t, all, c.against)
	}
	return file, s
}

// refusalOf is the refusal Decode gives a case's file.
func (c refusalCase) refusalOf(t *testing.T, all map[string]sample) *binwire.RefusalError {
	file, s := c.fileOf(t, all)
	var err error
	if c.claim > 0 {
		_, err = binwire.DecodeSized(file, c.claim, s.p, s.v)
	} else {
		_, err = decodeSample(s, file)
	}
	var r *binwire.RefusalError
	if !errors.As(err, &r) {
		t.Fatalf("%s: %v, want a refusal", c.name, err)
	}
	return r
}

// BINARY.md §8 (BIN-26 items 1-21) and §6 (BIN-24): each hostile file is refused with its variant at its offset, and every item of §8 has a file.
func TestRefusals(t *testing.T) {
	all := samples(t)
	items := map[int]bool{}
	for _, c := range refusalCases {
		r := c.refusalOf(t, all)
		if r.Variant != c.variant || r.Offset != c.offset {
			t.Errorf("%s: %s at %d (%v), want %s at %d", c.name, r.Variant, r.Offset, r, c.variant, c.offset)
		}
		items[c.item] = true
	}
	for i := 1; i <= 21; i++ {
		if !items[i] {
			t.Errorf("BINARY.md §8 item %d has no hostile file", i)
		}
	}
}

// BINARY.md §6, §6.5 (BIN-24, BIN-26; ADR-0028 finding B-20): every E8154 variant but noValue, tsUnsafe, the five TypeScript-only ones and the C-only scratch (ADR-0031 §6.1) is some hostile file's first failure, its text exact.
func TestEveryVariant(t *testing.T) {
	all := samples(t)
	seen := map[string]bool{}
	for _, c := range refusalCases {
		r := c.refusalOf(t, all)
		label := mustSample(t, all, c.sample).v.Name + ".cbin"
		if c.against != "" {
			label = mustSample(t, all, c.against).v.Name + ".cbin"
		}
		if got, want := r.Text(label), c.text(label); got != want || r.Error() != want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, want)
		}
		if _, err := diag.E8154.AtVariant(r.Variant, append([]any{label}, r.Args...)...); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		seen[r.Variant] = true
	}
	skip := []string{"noValue", "tsUnsafe", "notAttached", "attachLength", "headShort", "wholeFile", "fetchLength", "scratch"}
	for _, v := range diag.E8154.Def().Variants {
		if !seen[v.Name] && !slices.Contains(skip, v.Name) {
			t.Errorf("no hostile file gives %s", v.Name)
		}
	}
}
