package binwire_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// refusalNamed is the case of refusalCases named name.
func refusalNamed(t *testing.T, name string) refusalCase {
	t.Helper()
	i := slices.IndexFunc(refusalCases, func(c refusalCase) bool { return c.name == name })
	if i < 0 {
		t.Fatalf("no refusal case %q", name)
	}
	return refusalCases[i]
}

// runCases checks each case's variant and offset.
func runCases(t *testing.T, all map[string]sample, cases []refusalCase) {
	t.Helper()
	for _, c := range cases {
		if r := c.refusalOf(t, all); r.Variant != c.variant || r.Offset != c.offset {
			t.Errorf("%s: %s at %d, want %s at %d", c.name, r.Variant, r.Offset, c.variant, c.offset)
		}
	}
}

// then is two mutations in order.
func then(a, b func([]byte) []byte) func([]byte) []byte {
	return func(x []byte) []byte { return b(a(x)) }
}

// firstErrorCases are files of two faults each, refused with the one §6's total order meets first, then naming the other (TestFirstErrorOrder); bindiff.Ties lists their pairs (TestHostileTies).
var firstErrorCases = []refusalCase{
	{name: "size past 2^30, bad magic: length", sample: "vec.scalars", mutate: then(cutTo(32), setByte(0, 0)),
		claim: 1<<30 + 8, variant: "length", then: "notData", offset: -1},
	{name: "length and magic: notData", sample: "vec.scalars", mutate: then(setByte(1, 'X'), plus(0)),
		variant: "notData", then: "length", offset: -1},
	{name: "flags and checksum: headChecksum", sample: "vec.scalars", mutate: stale(13, 2),
		variant: "headChecksum", then: "flags", offset: 56},
	{name: "schema and kind: schema", sample: "vec.statuses", against: "vec.scalars", variant: "schema", then: "kind", offset: -1},
	{name: "rowCount and padding: rowCount", sample: "vec.scalars", mutate: then(setByte(0x2e, 1), set32(20, 2)),
		variant: "rowCount", then: "padding", offset: 20},
	{name: "section fit and entry: section", sample: "vec.statuses", mutate: then(set32(0x30, 1), set32(20, 1<<24-1)),
		variant: "section", then: "chunkEnd", offset: 0x30},
	{name: "absent bit and a later bad string: absentBit", sample: "vec.opts", mutate: editRow(then(at(0, 0x0d), at(2, 0xc0))),
		variant: "absentBit", then: "utf8", offset: 0x44},
	{name: "a bit past the area and a Never? presence bit: bitSet", sample: "fix.nev", mutate: editRow(at(0, 0x0f)),
		variant: "bitSet", then: "neverPresent", offset: 0x44},
	{name: "an absent Bool's value bit and a Never? presence bit: absentBit", sample: "fix.nev",
		mutate: editRow(at(0, 0x05)), variant: "absentBit", then: "neverPresent", offset: 0x44},
	{name: "key field row 0 and truncated row 1: keyField", sample: "fix.awards", mutate: then(setByte(0x63, 0x82), setByte(0x60, 1)),
		variant: "keyField", then: "truncated", offset: 0x60},
	{name: "a refinement and a later range: value", sample: "fix.probe", mutate: editRow(then(spliced(6, 1, 0x80, 2), at(0, 0))),
		variant: "value", then: "intRange", offset: 0x44},
	{name: "a repeat and a later key's refinement: keyRepeat", sample: "fix.refkeys",
		mutate: editRow(spliced(0, 7, 3, 1, 'a', 1, 'a', 2, 'c', 'c')), variant: "keyRepeat", then: "byteLength", offset: 0x47},
	{name: "cells and truncated cells: cells", sample: "fix.carrier", mutate: setAll(0x3d, 0x81, 0x40),
		variant: "cells", then: "truncated", offset: 0x3c},
	{name: "chunk length and padding: chunkLength", sample: "vec.scalars", mutate: then(chunkGrown, setByte(0x66, 1)),
		variant: "chunkLength", then: "padding", offset: 104},
}

// BINARY.md §6 (BIN-24), DECISIONS 690 (truncated, bitSet, absentBit, neverPresent, before any field): of two faults, the one §6's total order meets first is the refusal.
func TestFirstErrorOrder(t *testing.T) {
	runCases(t, samples(t), firstErrorCases)
}

// DECISIONS 690, BINARY.md §6.3: a set Never? presence bit beside a later bad string is the refusal, at the bit area's first byte, before any field (no pair of TestFirstErrorOrder: without its check the decoder reads a value Never has not, ErrNoForm, so no file ties it).
func TestNeverPresentBeforeFields(t *testing.T) {
	runCases(t, samples(t), []refusalCase{{name: "a Never? presence bit and a later bad string", sample: "fix.nev",
		mutate: editRow(then(at(0, 0x07), at(2, 0xc0))), variant: "neverPresent", offset: 0x44}})
}

// BINARY.md §3 (BIN-02), §6.3 (BIN-24), §8 item 6 (BIN-26): a tenth byte 0x81 with the row's end right after, 0x02 (past 2^64 − 1) or 0x00 (a tenth byte other than 01, before varintPadded) is varintLong; a tenth byte 01 is read.
func TestVarintTenthByte(t *testing.T) {
	all := samples(t)
	runCases(t, all, []refusalCase{refusalNamed(t, "a tenth byte 0x81"),
		{name: "a tenth byte 0x02", sample: "vec.scalars", mutate: editRow(tenthByteOf(2)), variant: "varintLong", offset: 0x4a},
		{name: "a tenth byte 0x00", sample: "vec.scalars", mutate: editRow(tenthByteOf(0)), variant: "varintLong", offset: 0x4a},
	})
	s := mustSample(t, all, "vec.scalars")
	minInt := slices.Concat([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	doc, err := decodeSample(s, editRow(spliced(1, 1, minInt...))(slices.Clone(s.file)))
	if err != nil || !strings.Contains(binwire.DumpNode(doc.Rows[0]), "-9223372036854775808") {
		t.Errorf("Int min: %v", err)
	}
}

// BINARY.md §7 (BIN-25; ADR-0028 §9.5): after a warm-up on the same file, averaged over runs, each value's own S (AllocFactor): claim16M, count16M, cells2^48, none8x, cells8100 (a lookup of 8,100 implicit cells with one byte), flags8x20000 and flags7x20000 (valid lists of 20,000 one-byte records of eight or seven Bools), ints600 (600 Ints, a kids array just past 32 KiB) every hostile file of TestRefusals and every sample's own file allocate at most n × S bytes.
func TestAllocBound(t *testing.T) {
	if raceOn {
		t.Skip("the race detector's own allocations are counted as Decode's")
	}
	all := samples(t)
	probe := mustSample(t, all, "fix.slots")
	if _, err := decodeSample(probe, probe.file); err != nil {
		t.Fatal(err)
	}
	none8x := slices.Concat([]byte{0, 0xff, 0xff, 0xff, 0x07}, make([]byte, 1<<21))
	flags8 := slices.Concat([]byte{0xa0, 0x9c, 0x01}, bytes.Repeat([]byte{0xff}, 20000))
	flags7 := slices.Concat([]byte{0xa0, 0x9c, 0x01}, bytes.Repeat([]byte{0x7f}, 20000))
	ints600 := slices.Concat([]byte{0xd8, 0x04}, make([]byte, 600))
	cases := []refusalCase{
		{name: "claim16M", sample: "vec.statuses", mutate: set32(20, 1<<24-1)},
		{name: "count16M", sample: "fix.probe", mutate: editRow(spliced(4, 1, 0xff, 0xff, 0xff, 0x07))},
		{name: "cells2^48", sample: "fix.carrier", mutate: cells48},
		{name: "none8x", sample: "fix.slots", mutate: withRow(none8x)},
		{name: "cells8100", sample: "fix.grid", mutate: withRow([]byte{0})},
		{name: "flags8x20000", sample: "fix.holder8", mutate: withRow(flags8)},
		{name: "flags7x20000", sample: "fix.holder7", mutate: withRow(flags7)},
		{name: "ints600", sample: "fix.ints", mutate: withRow(ints600)},
	}
	for _, c := range refusalCases {
		if c.claim == 0 {
			cases = append(cases, c)
		}
	}
	for _, name := range sortedNames(all) {
		cases = append(cases, refusalCase{name: name, sample: name})
	}
	for _, c := range cases {
		file, s := c.fileOf(t, all)
		_, err := decodeSample(s, file)
		used, bound := allocated(func() { _, _ = binwire.Decode(file, s.p, s.v, nil) }), uint64(len(file)*binwire.AllocFactor(s.p, s.v))
		if used > bound {
			t.Errorf("%s: %d bytes allocated, past n × S = %d (%v)", c.name, used, bound, err)
		}
	}
}

// allocReps is how many runs allocated averages, so that the runtime's own allocations around a collection are not
// one run's.
const allocReps = 4

// allocated is the bytes one run of f allocates, averaged over allocReps runs after a collection.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range allocReps {
		f()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / allocReps
}

// cells48 writes fix.bonus's domain count as 2^48 (an 8-byte uvarint) in the package functions' block.
func cells48(b []byte) []byte {
	row := []byte{0, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x40, 0}
	put32(b, 0x38, len(row))
	copy(b[0x3c:0x48], append(row, 0, 0, 0))
	return bindiff.Reseal(b)
}

// BINARY.md §8 r18 (BIN-26; ADR-0028 finding B-13): every accepted seed re-encodes, its tags from its Doc, to its bytes, fix.deep's nested dependent maps included (TYPES.md §11.5, DECISIONS 682); a String literal-union base equal to a literal is refused.
func TestCanonicalReencode(t *testing.T) {
	all := samples(t)
	for _, name := range sortedNames(all) {
		s := all[name]
		doc, err := decodeSample(s, s.file)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if again, err := binwire.Reencode(doc); err != nil || !bytes.Equal(again, s.file) {
			t.Errorf("%s: re-encode differs (%v)", name, err)
		}
	}
	runCases(t, all, []refusalCase{refusalNamed(t, "a base equal to a literal")})
}

// BINARY.md §4.11 (BIN-12): an in-record mismatch is armMismatch; across a ref the tag is the arm.
func TestDepTag(t *testing.T) {
	all := samples(t)
	runCases(t, all, []refusalCase{refusalNamed(t, "an in-record tag mismatch")})
	s := mustSample(t, all, "fix.use")
	doc, err := decodeSample(s, editRow(at(3, 1))(slices.Clone(s.file)))
	if err != nil {
		t.Fatalf("a mismatch across a ref: %v", err)
	}
	if got := binwire.DumpNode(doc.Rows[0]); !strings.Contains(got, "D1s ") {
		t.Errorf("read %s, want the arm the tag names (D1, an empty String)", got)
	}
	again, err := binwire.Reencode(doc)
	if err != nil || !bytes.Equal(again, editRow(at(3, 1))(slices.Clone(s.file))) {
		t.Errorf("re-encode by the tag: %v", err)
	}
}

// BINARY.md §4.9, §5.5, §8 items 10, 13-16 (BIN-10, BIN-20, BIN-26): coded tables' refusals on Vectors 8 and 10.
func TestCodedRefusals(t *testing.T) {
	names := []string{"a ref code 4", "key column 1, 2, 2, 7", "order 1, 0, 2, 3", "row 3's code field 6",
		"R = 3 without champion", "a key-column code 7 written 5", "a coded ref's code past Int32"}
	var cases []refusalCase
	for _, n := range names {
		cases = append(cases, refusalNamed(t, n))
	}
	runCases(t, samples(t), cases)
}

// BINARY.md §5.5 (BIN-20): a keyed list keyed by a ref into a coded table writes codes in its i64 key column, sorts its order by code, and a row whose key field differs is keyField.
func TestKeyedByCodedRef(t *testing.T) {
	all := samples(t)
	b := mustSample(t, all, "fix.awards").file
	if code0, code1 := u32(b, 0x38), u32(b, 0x40); code0 != 2 || code1 != 1 || u32(b, 0x48) != 1 || u32(b, 0x4c) != 0 {
		t.Errorf("key column %d, %d and order %d, %d; want codes 2, 1 sorted as rows 1, 0", code0, code1, u32(b, 0x48), u32(b, 0x4c))
	}
	runCases(t, all, []refusalCase{refusalNamed(t, "a keyed list's key field changed")})
}

// BINARY.md §5.7 (BIN-22): Vector 7 round-trips; a block past the head, its padding, a byte left in its row, flag 1 on a value that is not the carrier.
func TestFnsBlock(t *testing.T) {
	all := samples(t)
	s := mustSample(t, all, "flow.statuses")
	doc, err := decodeSample(s, s.file)
	if err != nil || len(doc.Fns) != 1 {
		t.Fatalf("Vector 7: %v", err)
	}
	if again, err := binwire.Reencode(doc); err != nil || !bytes.Equal(again, s.file) {
		t.Errorf("Vector 7 re-encode: %v", err)
	}
	runCases(t, all, []refusalCase{
		refusalNamed(t, "a $fns row end past the head"),
		{name: "block padding", sample: "flow.statuses", mutate: setByte(0x9c, 1), variant: "padding", offset: 0x9c},
		{name: "a byte left in its row", sample: "flow.statuses", mutate: set32(0x70, 0x29), variant: "rowLength", offset: 0x9c},
		refusalNamed(t, "flag bit 0 without $fns"),
	})
}

// BINARY.md §4.2 (BIN-04): the mask 05 decodes to [tradable, soulbound], as JSON does.
func TestBitsOrder(t *testing.T) {
	s := mustSample(t, samples(t), "vec.opts")
	doc, err := decodeSample(s, s.file)
	if err != nil || !strings.Contains(binwire.DumpNode(doc.Rows[0]), "B#0,#2,") {
		t.Errorf("flags: %v", err)
	}
}

// BINARY.md §4.1 (BIN-03): the bytes 00 00 00 00 00 00 00 80 are float.
func TestNegativeZero(t *testing.T) {
	runCases(t, samples(t), []refusalCase{{name: "-0.0", sample: "vec.scalars",
		mutate: editRow(spliced(15, 8, 0, 0, 0, 0, 0, 0, 0, 0x80)), variant: "float", offset: 0x53}})
}

// BINARY.md §4.12, §8 item 19 (BIN-13, BIN-26): an integer domain whose lo or count differs is domain (a lo outside Int(0..=3) too, never intRange); Vector 7's ref domain in entry order is domainOrder; one without stale is domain.
func TestIntDomain(t *testing.T) {
	runCases(t, samples(t), []refusalCase{
		refusalNamed(t, "an integer domain lo 1"),
		{name: "count 3", sample: "fix.carrier", mutate: setByte(0x3d, 3), variant: "domain", offset: 0x3c},
		{name: "lo -1", sample: "fix.carrier", mutate: setByte(0x3c, 1), variant: "domain", offset: 0x3c},
		{name: "entry order", sample: "flow.statuses",
			mutate:  setAll(0x75, append(append([]byte{4}, "open"...), append([]byte{6}, "closed"...)...)...),
			variant: "domainOrder", offset: 0x7a},
		{name: "without stale", sample: "flow.statuses", mutate: setAll(0x82, 'z', 'z', 'z', 'z', 'z'), variant: "domain", offset: 0x74},
	})
}

// BINARY.md §6.6 (BIN-24; adjudications A8, A21): binwire imports no unsafe and uses no binary.NativeEndian.
func TestByteOrder(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		b, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(`"unsafe"`)) || bytes.Contains(b, []byte("NativeEndian")) {
			t.Errorf("%s reads the host's byte order", n)
		}
	}
}

// ADR-0028 §4 (the `.dump` companion): for each vector, Listing's offsets increase strictly from 0 and its lines cover every byte of the file once.
func TestListingCoversEveryByte(t *testing.T) {
	all := samples(t)
	for _, name := range sortedNames(all) {
		s := all[name]
		out, err := binwire.Listing(s.file, s.p, s.v)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")[1:]
		next := 0
		for i, l := range lines {
			off, shown := listingLine(t, l)
			end := len(s.file)
			if i+1 < len(lines) {
				end, _ = listingLine(t, lines[i+1])
			}
			if off != next || end <= off || shown != min(16, end-off) {
				t.Fatalf("%s: line %q at %d, next item at %d; want it at %d with %d bytes shown", name, l, off, end, next, min(16, end-off))
			}
			next = end
		}
		if next != len(s.file) {
			t.Errorf("%s: the listing ends at %d of %d bytes", name, next, len(s.file))
		}
	}
}

// listingLine is a listing line's offset and the count of bytes it shows.
func listingLine(t *testing.T, l string) (int, int) {
	t.Helper()
	f := strings.SplitN(l, "  ", 3)
	off, err := strconv.ParseInt(f[0], 16, 64)
	if err != nil || len(f) < 3 {
		t.Fatalf("listing line %q", l)
	}
	return int(off), len(strings.Fields(f[1]))
}

// BINARY.md §6.1 (BIN-24): HeadSchema of each vector is its identifier, reading no byte past H; a stale head checksum, L = 487 and a malformed identifier are their refusals.
func TestHeadSchema(t *testing.T) {
	all := samples(t)
	for _, name := range sortedNames(all) {
		s := all[name]
		if got, err := binwire.HeadSchema(s.file[:headSize(s.file)]); err != nil || got != s.v.Schema {
			t.Errorf("%s: %q, %v; want %q", name, got, err, s.v.Schema)
		}
	}
	for _, c := range []refusalCase{refusalNamed(t, "a head byte flipped"), refusalNamed(t, "L = 487"), refusalNamed(t, "@ written #")} {
		file, _ := c.fileOf(t, all)
		_, err := binwire.HeadSchema(file)
		var r *binwire.RefusalError
		if !errors.As(err, &r) || r.Variant != c.variant || r.Offset != c.offset {
			t.Errorf("%s: %v, want %s at %d", c.name, err, c.variant, c.offset)
		}
	}
	if _, err := binwire.HeadSchema(nil); err == nil || !strings.Contains(err.Error(), diag.E8154.TextNotData(".cbin")) {
		t.Errorf("no bytes: %v", err)
	}
}
