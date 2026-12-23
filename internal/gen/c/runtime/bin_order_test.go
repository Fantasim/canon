package cruntime_test

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The files of the order test and the shape of its edits: vectors 4, 5, 8 and 9 and testdata/keys's two, a table's rows, and the keys of vectors 4 and 9.
const (
	statusesReader = 3
	cellsReader    = 4
	badgesReader   = 7
	streamsReader  = 8
	miscReader     = 5
	shadesReader   = 12
	slotsReader    = 13
	statusKeysAt   = 0x44
	streamKeysAt   = 0x38
	integerKey     = 8
	cellRounds     = 400
	cellFaults     = 3
	cellKeyBytes   = 4
	pastEnd        = 1<<32 - 1
	miscCountAt    = 0x45
)

// orderAt is where a table's order starts: before its retired bits and the head's checksum.
func orderAt(b []byte) int {
	rows, head := int(binary.LittleEndian.Uint32(b[rowCountAt:])), int(binary.LittleEndian.Uint32(b[headSizeAt:]))
	return head - headTail - padded((rows+sectionAlign-1)/sectionAlign) - padded(wordBytes*rows)
}

func padded(n int) int { return (n + sectionAlign - 1) / sectionAlign * sectionAlign }

// withOrder is b with its order's first entries replaced, sealed again.
func withOrder(b []byte, entries ...uint32) []byte {
	out := slices.Clone(b)
	at := orderAt(b)
	for i, e := range entries {
		binary.LittleEndian.PutUint32(out[at+wordBytes*i:], e)
	}
	return bindiff.Reseal(out)
}

// everyOrder are b's files with each order of its n rows' entries drawn from 0 to n and a row far past the end: (n+2)^n of them.
func everyOrder(b []byte, n int) [][]byte {
	values := []uint32{pastEnd}
	for i := range n + 1 {
		values = append(values, uint32(i))
	}
	entries := [][]uint32{nil}
	for range n {
		var next [][]uint32
		for _, e := range entries {
			for _, v := range values {
				next = append(next, append(slices.Clone(e), v))
			}
		}
		entries = next
	}
	out := make([][]byte, 0, len(entries))
	for _, e := range entries {
		out = append(out, withOrder(b, e...))
	}
	return out
}

// keysAt is where the key column of a file of one chunk starts: past the directory's one entry.
func keysAt(b []byte) int { return directoryOf(b) + 2*wordBytes }

// le32s and le64s are numbers as a key column of ordinals or of codes holds them.
func le32s(xs ...uint32) string {
	var b []byte
	for _, x := range xs {
		b = binary.LittleEndian.AppendUint32(b, x)
	}
	return string(b)
}

func le64s(xs ...int64) string {
	var b []byte
	for _, x := range xs {
		b = binary.LittleEndian.AppendUint64(b, uint64(x))
	}
	return string(b)
}

// withKeys is b with bytes written over its keys.
func withKeys(b []byte, at int, keys string) []byte {
	out := slices.Clone(b)
	copy(out[at:], keys)
	return out
}

// CODEGEN.md §8a.12 CBR-15 (DECISIONS 773), BINARY.md §6.1 step 12 (BIN-24): the order checked without memory gives binwire's verdict, whose bit set the C runtime has not: every order of two, three and four rows, an entry past the rows and a repeated one included, over distinct, equal and decreasing String keys, codes, an enum's ordinals and codes of either sign, one of them past its type or held by no member; and vector 5's three hundred rows with entries swapped, copied and past the end, and keys made equal.
func TestCBinOrderMemoryless(t *testing.T) {
	t.Parallel()
	all := vectors(t)
	statuses, badges, streams := all[statusesReader], all[badgesReader], all[streamsReader]
	var cases []cruntime.BinCase
	met := map[string]int{}
	add := func(x vector, files ...[]byte) {
		for _, file := range files {
			c, variant := x.verdict(t, file)
			met[variant]++
			cases = append(cases, c)
		}
	}
	add(statuses, everyOrder(statuses.file, 3)...)
	evenEnds := withKeys(statuses.file, statusKeysAt-3*wordBytes, "\x05\x00\x00\x00\x0a\x00\x00\x00\x0f\x00\x00\x00")
	for _, keys := range []string{"aaaaaaaaaaaaaaa", "abcdeabcdezzzzz", "zzzzzabcdeabcde", "abcdezzzzzabcde"} {
		add(statuses, everyOrder(withKeys(evenEnds, statusKeysAt, keys), 3)...)
	}
	add(badges, everyOrder(badges.file, 4)...)
	add(streams, everyOrder(streams.file, 2)...)
	add(streams, everyOrder(withKeys(streams.file, streamKeysAt, "\x05"), 2)...)
	add(streams, everyOrder(withKeys(streams.file, streamKeysAt+integerKey, "\x00"), 2)...)
	add(all[cellsReader], cellOrders(all[cellsReader].file)...)
	shades, slots := all[shadesReader], all[slotsReader]
	for _, keys := range [][]uint32{{2, 0, 1}, {0, 1, 2}, {2, 1, 0}, {1, 1, 2}, {0, 2, 2}, {1, 3, 0}, {0, 1, pastEnd}} {
		add(shades, everyOrder(withKeys(shades.file, keysAt(shades.file), le32s(keys...)), 3)...)
	}
	for _, codes := range [][]int64{{3, -5}, {-5, 3}, {-5, -5}, {3, 3}, {3, -6}, {-1, 3}, {math.MinInt32 - 1, 3}, {3, math.MaxInt32 + 1}, {math.MinInt64, 3}} {
		add(slots, everyOrder(withKeys(slots.file, keysAt(slots.file), le64s(codes...)), 2)...)
	}
	for _, v := range []string{"", "order", "keyTwice", "keySort", "keyRange", "keyCode"} {
		if met[v] == 0 {
			t.Errorf("no file gives %q", v)
		}
	}
	cruntime.RunBinCases(t, cases)
}

// cellOrders are vector 5 with one to three faults in its order or its keys: an entry swapped with another, copied from one, or put at the row count, or a key copied from another row's.
func cellOrders(file []byte) [][]byte {
	rng := rand.New(rand.NewPCG(cruntime.SeedHi, cruntime.SeedLo))
	rows := int(binary.LittleEndian.Uint32(file[rowCountAt:]))
	at := orderAt(file)
	keys := at - padded(cellKeyBytes*rows)
	out := make([][]byte, 0, cellRounds)
	for range cellRounds {
		b := slices.Clone(file)
		for range 1 + rng.IntN(cellFaults) {
			i, j := rng.IntN(rows), rng.IntN(rows)
			a, z := b[at+wordBytes*i:][:wordBytes], b[at+wordBytes*j:][:wordBytes]
			switch rng.IntN(4) {
			case 0:
				x, y := binary.LittleEndian.Uint32(a), binary.LittleEndian.Uint32(z)
				binary.LittleEndian.PutUint32(a, y)
				binary.LittleEndian.PutUint32(z, x)
			case 1:
				copy(a, z)
			case 2:
				binary.LittleEndian.PutUint32(a, uint32(rows+rng.IntN(2)))
			default:
				copy(b[keys+cellKeyBytes*i:][:cellKeyBytes], b[keys+cellKeyBytes*j:])
			}
		}
		out = append(out, bindiff.Reseal(b))
	}
	return out
}

// CODEGEN.md §8a.12 CBR-02, CBR-08, BINARY.md §7 (DECISIONS 773): a head whose counts lie costs no scratch and no read past the file: every count, section word and chunk end changed is refused with nothing charged; a count in a row costs one position for each key read, none when the row cannot hold it.
func TestCBinLyingCounts(t *testing.T) {
	t.Parallel()
	var cases []cruntime.BinCase
	need := func(x vector, file []byte, bytes int) {
		c, _ := x.verdict(t, file)
		cases = append(cases, cruntime.NeedCase(c, bytes))
	}
	for _, x := range vectors(t) {
		if x.reader == fnsVector {
			continue
		}
		for _, file := range headFaults(x) {
			_, r := x.judge(t, file)
			if r != nil && r.Offset < int64(binary.LittleEndian.Uint32(file[headSizeAt:])) {
				need(x, file, 0)
			}
		}
	}
	misc := vectors(t)[miscReader]
	for count, keys := range map[string]int{"\x02": 2, "\x18": 5, "\x19": 0, "\x7f": 0} { //canon:unordered each case is judged alone
		need(misc, bindiff.Reseal(withKeys(misc.file, miscCountAt, count)), wordBytes*keys)
	}
	most := bindiff.Reseal(withKeys(misc.file, miscCountAt, "\xff\xff\xff\x07"))
	need(misc, most, 0)
	if _, r := misc.judge(t, most); r == nil || r.Variant != "count" {
		t.Errorf("a count of 16,777,215 in a row of 26 bytes: %v", r)
	}
	cruntime.RunBinCases(t, cases)
}
