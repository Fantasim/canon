package cgen_test

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// Where a file's fixed head says its framing (BINARY.md §5.2-§5.4).
const (
	kindAt     = 12
	headSizeAt = 16
	rowCountAt = 20
	schemaAt   = 24
	schemaText = 26
	wordBytes  = 4
	keyBytes   = 8
	wordAlign  = 8
	// turnReach is how many items after a bit area turns looks at.
	turnReach = 12
)

// item is one encoded item of a row, as binwire lists it: its bytes' place, its path and what they encode.
type item struct {
	at, n      int
	path, what string
}

var listLine = regexp.MustCompile("^([0-9a-f]{8})  [0-9a-f ]*  ([^:]+): (.*)$")

// rowItems are the items of g's rows, in file order.
func rowItems(t *testing.T, g asked) []item {
	t.Helper()
	first := rowsAt(g.bytes)
	return slices.DeleteFunc(itemsOf(t, g), func(it item) bool { return it.at < first })
}

// itemsOf are the items of g, its head's included, its padding left out, in file order.
func itemsOf(t *testing.T, g asked) []item {
	t.Helper()
	list, err := binwire.Listing(g.bytes, g.p, g.v)
	if err != nil {
		t.Fatalf("%s: %v", g.name, err)
	}
	var out []item
	for _, l := range strings.Split(string(list), "\n") {
		m := listLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		at, err := strconv.ParseInt(m[1], 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(out); n > 0 && out[n-1].n == 0 {
			out[n-1].n = int(at) - out[n-1].at
		}
		if m[3] != "padding" {
			out = append(out, item{at: int(at), path: m[2], what: m[3]})
		}
	}
	if n := len(out); n > 0 && out[n-1].n == 0 {
		out[n-1].n = len(g.bytes) - out[n-1].at
	}
	return out
}

func word32(b []byte, at int) int { return int(binary.LittleEndian.Uint32(b[at:])) }

// rowCount is the number of rows of a file of one chunk, and rowsAt where the first one starts.
func rowCount(b []byte) int {
	if b[kindAt] == binwire.KindValue {
		return 1
	}
	return word32(b, rowCountAt)
}

func rowsAt(b []byte) int { return word32(b, headSizeAt) + wordBytes*rowCount(b) }

func align8(n int) int { return (n + wordAlign - 1) &^ (wordAlign - 1) }

// splice is one change to a file's rows: n bytes at offset at replaced by put.
type splice struct {
	at, n int
	put   []byte
}

// spliced is file, of one chunk, with its rows changed by cuts, in descending order of place and none over another, bytes put between two rows the first one's: the row ends, the chunk's end, its padding and the checksums follow (BINARY.md §5.2-§5.4).
func spliced(file []byte, cuts ...splice) []byte {
	b, h, first := slices.Clone(file), word32(file, headSizeAt), rowsAt(file)
	b = b[:first+word32(file, first-wordBytes)]
	for _, c := range cuts {
		b = slices.Replace(b, c.at, c.at+c.n, c.put...)
		for e := h; e < first; e += wordBytes {
			if end := word32(b, e); first+end > c.at || c.n == 0 && first+end == c.at {
				binary.LittleEndian.PutUint32(b[e:], uint32(end+len(c.put)-c.n))
			}
		}
	}
	b = append(b, make([]byte, align8(len(b))-len(b))...)
	dir := align8(schemaText + int(binary.LittleEndian.Uint16(b[schemaAt:])))
	binary.LittleEndian.PutUint32(b[dir:], uint32(len(b)))
	return bindiff.Reseal(b)
}

// The values an item is replaced by: the fixtures' bounds and each side of them, the limits of the widths, their keys and literals.
var (
	swapInts = []int64{
		0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 99, 100, 119, 120, 121, 126, 127, 128, 129, 199, 200, 201, 254, 255, 256, 299, 300, 301, 700, 900, 999, 1000,
		32767, 32768, 32769, 65535, 65536, 70000, 1_000_000, 1_000_001, 3_600_000, 3_600_001, math.MaxInt32, math.MaxInt32 + 1, math.MaxInt32 + 2, 4_000_000_000, math.MaxUint32,
		math.MaxUint32 + 1, 6_000_000_000, 6_000_000_001, 900_000_000_000, 9_223_372_036_854, 9_223_372_036_855, math.MaxInt64,
	}
	swapFloats = []float64{0, math.Copysign(0, -1), 1, -1, 0.5, -0.5, 0.25, 0.75, 2.5, -2.5, 7.5, math.MaxFloat32, math.MaxFloat64, math.SmallestNonzeroFloat64, math.Inf(1), math.Inf(-1), math.NaN()}
	swapTexts  = []string{
		"", "a", "ab", "abc", "abcd", "abcde", "12345678", "123456789", "none", "NONE", "all", "max", "any", "RIGHT", "left", "ka", "kb", "wolf", "bear", "adder", "wulf",
		"first", "second", "third", "gate", "mill", "yard", "ring", "crown", "orb", "oak", "elm", "C_ONE", "C_TWO", "C_BIG", "C_NEG", "C_OTHER", "N", "b", "c", "five", "\xff", "\x00", "\xed\xa0\x80",
	}
	swapSmall = [][]byte{{0}, {1}, {2}, {3}, {4}, {5}, {9}, {12}, {0x80, 0}, {0xff, 0xff, 0xff, 0xff, 0xff, 1}}
)

// swapsOf are the encodings an item is replaced by, by what it holds: a number, a float, a text, else a tag, a selector or a bit area, and none at all.
func swapsOf(it item) [][]byte {
	var out [][]byte
	text := func(before []byte) {
		for _, s := range swapTexts {
			out = append(out, append(append(slices.Clone(before), byte(len(s))), s...))
		}
	}
	number := func() {
		for _, x := range swapInts {
			out = append(out, binary.AppendVarint(nil, x), binary.AppendVarint(nil, -x), binary.AppendUvarint(nil, uint64(x)))
		}
		out = append(out, binary.AppendVarint(nil, math.MinInt64), binary.AppendUvarint(nil, math.MaxInt64+1), binary.AppendUvarint(nil, math.MaxUint64))
	}
	what := strings.TrimPrefix(it.what, "@")
	switch {
	case strings.HasPrefix(what, "s"):
		text(nil)
		number()
	case strings.HasPrefix(what, "f"):
		for _, x := range swapFloats {
			for _, y := range []float64{x, math.Nextafter(x, math.Inf(1)), math.Nextafter(x, math.Inf(-1))} {
				out = append(out, binary.LittleEndian.AppendUint64(nil, math.Float64bits(y)))
			}
			for _, y := range []float32{float32(x), math.Nextafter32(float32(x), float32(math.Inf(1))), math.Nextafter32(float32(x), float32(math.Inf(-1)))} {
				out = append(out, binary.LittleEndian.AppendUint32(nil, math.Float32bits(y)))
			}
		}
	case strings.HasPrefix(what, "bit area"):
		for i := range 8 * it.n {
			x := make([]byte, it.n)
			x[i/8] = 1 << (i % 8)
			out = append(out, x)
		}
	case strings.HasPrefix(what, "tag"), strings.HasPrefix(what, "case"), strings.HasPrefix(what, "#"), strings.HasPrefix(what, "L"), strings.HasPrefix(what, "U"), strings.HasPrefix(what, "sel"):
		out = append(out, swapSmall...)
		text([]byte{0})
		text([]byte{1})
		for _, x := range []byte{0, 1, 2, 9, 40, 0x7f} {
			out = append(out, []byte{0, x}, []byte{1, x}, []byte{2, x})
		}
	default:
		number()
		out = append(out, swapSmall...)
	}
	return append(out, nil)
}

// turns are the files of goods with one bit of a bit area turned and one item after it gone, or one of a few values put before it: an optional field gone or there with its value.
func turns(t *testing.T, goods []asked) []asked {
	t.Helper()
	var out []asked
	for _, g := range goods {
		items := rowItems(t, g)
		for i, area := range items {
			size, ok := strings.CutPrefix(area.what, "bit area of ")
			if !ok {
				continue
			}
			bits, err := strconv.Atoi(size)
			if err != nil {
				t.Fatal(err)
			}
			after := append([]item{{at: area.at + area.n, path: "its end"}}, items[i+1:min(len(items), i+1+turnReach)]...)
			for bit := range bits {
				out = append(out, turned(g, area, bit, after)...)
			}
		}
	}
	return out
}

// turned are g's files with one bit of area turned, and each item of after gone, or a value put before it.
func turned(g asked, area item, bit int, after []item) []asked {
	flip := splice{area.at, area.n, slices.Clone(g.bytes[area.at : area.at+area.n])}
	flip.put[bit/8] ^= 1 << (bit % 8)
	var out []asked
	for _, it := range after {
		name := fmt.Sprintf("%s: %s bit %d turned, %s", g.name, area.path, bit, it.path)
		out = append(out, asked{name + " gone", g.p, g.v, spliced(g.bytes, splice{it.at, it.n, nil}, flip)})
		for _, x := range [][]byte{{0}, {1}, {100}, {1, 'x'}, {1, 0}, {0, 0}} {
			out = append(out, asked{fmt.Sprintf("%s after % x", name, x), g.p, g.v, spliced(g.bytes, splice{it.at, 0, x}, flip)})
		}
	}
	return out
}

// keySwaps are the files of goods with one key of an integer, code or ordinal key column replaced, by each number the types and the fixtures give a meaning, and the row's key field left as it was.
func keySwaps(t *testing.T, goods []asked) []asked {
	t.Helper()
	var out []asked
	for _, g := range goods {
		for _, it := range itemsOf(t, g) {
			if it.what != "key" || it.n != keyBytes || it.at >= word32(g.bytes, headSizeAt) {
				continue
			}
			for _, x := range swapInts {
				out = append(out, keyed(g, it.at, x), keyed(g, it.at, -x))
			}
			out = append(out, keyed(g, it.at, math.MinInt64))
		}
	}
	return out
}

// keyed is g's file with the key at at replaced by x.
func keyed(g asked, at int, x int64) asked {
	file := slices.Clone(g.bytes)
	binary.LittleEndian.PutUint64(file[at:], uint64(x))
	return asked{fmt.Sprintf("%s: the key at %#x is %d", g.name, at, x), g.p, g.v, bindiff.Reseal(file)}
}

// swaps are the files of goods with one item of a row replaced, then pairs files with two, chosen by a seed that is the value's name.
func swaps(t *testing.T, goods []asked, pairs int) []asked {
	t.Helper()
	var out []asked
	for _, g := range goods {
		cuts := swapCuts(t, g)
		for _, c := range cuts {
			out = append(out, asked{g.name + ": " + c.name, g.p, g.v, spliced(g.bytes, c.splice)})
		}
		seed := uint64(0)
		for _, c := range g.name {
			seed = seed*31 + uint64(c)
		}
		rng := rand.New(rand.NewPCG(seed, 1))
		for range pairs {
			i, j := rng.IntN(max(1, len(cuts))), rng.IntN(max(1, len(cuts)))
			if len(cuts) == 0 || cuts[i].at == cuts[j].at {
				continue
			}
			if cuts[i].at < cuts[j].at {
				i, j = j, i
			}
			out = append(out, asked{g.name + ": " + cuts[j].name + ", " + cuts[i].name, g.p, g.v, spliced(g.bytes, cuts[i].splice, cuts[j].splice)})
		}
	}
	return out
}

// namedCut is a splice and what it changes.
type namedCut struct {
	splice
	name string
}

// swapCuts are the replacements of each item of g's rows: a bit area's by itself with one bit turned.
func swapCuts(t *testing.T, g asked) []namedCut {
	t.Helper()
	var out []namedCut
	for _, it := range rowItems(t, g) {
		for _, put := range swapsOf(it) {
			if strings.HasPrefix(it.what, "bit area") && len(put) == it.n {
				xor(put, g.bytes[it.at:])
			}
			out = append(out, namedCut{splice{it.at, it.n, put}, fmt.Sprintf("%s (%s) is % x", it.path, it.what, put)})
		}
	}
	return out
}

// xor turns in b the bits set in with.
func xor(b, with []byte) {
	for i := range b {
		b[i] ^= with[i]
	}
}
