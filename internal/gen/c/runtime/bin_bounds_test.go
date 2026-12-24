package cruntime

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
)

// How a decoder of a handle's bytes is written to the driver, and what it prints where it gives none.
const (
	boundCase, placeCase = "bound" + tab, "place" + tab
	boundNo, boundTrap   = "no", "trap"
	nextOp, takeOp       = "next ", "take "
	placeFile            = 40
)

// slice is what a decoder is given, a number and the bytes left, and what it is to read there: value, after n bytes, where ok, and nothing where the item does not end in b or is past its bound.
type slice struct {
	a     uint64
	b     []byte
	value string
	n     int
	ok    bool
}

// bounded is decoder op's case over x: its value and how many bytes it leaves, or bad.
func bounded(op string, x slice, bad string) binCase {
	want := bad
	if x.ok {
		want = fmt.Sprintf(leftFmt, x.value, len(x.b)-x.n)
	}
	return binCase{boundCase + strings.Join([]string{op, strconv.FormatUint(x.a, 10), hex.EncodeToString(x.b)}, tab), want}
}

// both are the cases of an item read by next and by take.
func both(what string, x slice) []binCase {
	return []binCase{bounded(nextOp+what, x, boundNo), bounded(takeOp+what, x, boundTrap)}
}

// DECISIONS 784 (1), CODEGEN.md §8a.12 CBR-04: the decoders of the bytes a handle names read an item that ends in the file and is within its bound as BINARY.md §4 writes it, and give false or trap, the place unmoved, for any other, no byte past the file's end read: a varint cut, too long or padded, an ordinal or a count past its bound, a string, a float, a bit set or an area longer than what is left.
func TestCBinBounds(t *testing.T) {
	t.Parallel()
	var cases []binCase
	for _, b := range varintTexts() {
		u, n, bad := refUvarint(b)
		ok := bad == nil
		cases = append(cases, both("uvarint", slice{0, b, strconv.FormatUint(u, 10), n, ok})...)
		cases = append(cases, both("svarint", slice{0, b, strconv.FormatInt(int64(u>>1)^-int64(u&1), 10), n, ok})...)
		for _, below := range []uint64{0, 1, 2, varintMore, math.MaxUint32} {
			cases = append(cases, both("ordinal", slice{below, b, strconv.FormatUint(u, 10), n, ok && u < below})...)
		}
		ends := len(b)
		for i, x := range b { // one stepped over need not be well formed
			if x < varintMore {
				ends = i
				break
			}
		}
		cases = append(cases, bounded("pass varint", slice{0, b, "", ends + 1, ends < len(b)}, boundNo))
	}
	for _, n := range []uint64{0, mostCount, mostCount + 1, math.MaxUint32 + 1} {
		b := binary.AppendUvarint(nil, n)
		cases = append(cases, bounded(nextOp+"count", slice{0, b, strconv.FormatUint(n, 10), len(b), n <= mostCount}, boundNo))
	}
	cases = append(cases, boundedBytes()...)
	runBinCases(t, cases)
}

// boundedBytes are the cases of the items that take a number of bytes: strings, floats, bits and areas, each whole and one byte short.
func boundedBytes() []binCase {
	var out []binCase
	for _, s := range []string{"\x00", "\x01a", "\x03abcd", "\x02a", "\x01", "", "\x80\x01a", "\x80", "\xff\xff\xff\xff\xff\xff\xff\xff\xff\x01a", "\xff\xff\xff\xff\x0fabc"} {
		b := []byte(s)
		u, n, bad := refUvarint(b)
		ok, text := bad == nil && u <= uint64(len(b)-n), ""
		if ok {
			text = string(b[n : n+int(u)])
			n += int(u)
		}
		out = append(out, both("str", slice{0, b, text, n, ok})...)
		out = append(out, bounded("pass str", slice{0, b, "", n, ok}, boundNo))
	}
	f8 := binary.LittleEndian.AppendUint64(nil, math.Float64bits(-math.Pi))
	f4 := binary.LittleEndian.AppendUint32(nil, math.Float32bits(-math.Pi))
	for n := range len(f8) + 1 {
		out = append(out, bounded(takeOp+"f64", slice{0, f8[:n], fmt.Sprintf(f64Fmt, math.Float64bits(-math.Pi)), f64Bytes, n == f64Bytes}, boundTrap))
		for _, size := range []uint64{0, uint64(n), uint64(n) + 1, math.MaxUint32, math.MaxUint64} {
			out = append(out, bounded("pass", slice{size, f8[:n], "", n * min(int(size&math.MaxInt32), 1), size <= uint64(n)}, boundNo))
		}
	}
	for n := range len(f4) + 1 {
		out = append(out, bounded(takeOp+"f32", slice{0, f4[:n], fmt.Sprintf(hexFmt, math.Float32bits(-math.Pi)), f32Bytes, n == f32Bytes}, boundTrap))
		for i := range uint64(byteBits*len(f4) + 1) {
			bit := byte(0)
			if at := int(i / byteBits); at < n {
				bit = f4[at] >> (i % byteBits) & 1
			}
			out = append(out, bounded(takeOp+"bit", slice{i, f4[:n], strconv.Itoa(int(bit)), 0, i < uint64(n*byteBits)}, boundTrap))
		}
		out = append(out, bounded(takeOp+"bit", slice{math.MaxUint32, f4[:n], "", 0, false}, boundTrap))
	}
	return out
}

// DECISIONS 784 (1): a place a handle holds is in the file, its end included, or is none: before it, past it, as far from it as an address is, and in a container that reads no file.
func TestCBinPlace(t *testing.T) {
	t.Parallel()
	var cases []binCase
	for _, from := range []int64{math.MinInt64, -1, 0, 1, placeFile - 1, placeFile, placeFile + 1, math.MaxInt64} {
		for _, at := range []uint64{0, 1, placeFile - 1, placeFile, placeFile + 1, math.MaxUint32, math.MaxUint64 - placeFile, math.MaxUint64} {
			want := boundNo
			if from >= 0 && from <= placeFile && at <= uint64(placeFile-from) {
				want = strconv.FormatInt(from+int64(at), 10)
			}
			line := placeCase + strings.Join([]string{strconv.Itoa(placeFile), fmt.Sprintf("%+d", from), strconv.FormatUint(at, 10)}, tab)
			cases = append(cases, binCase{line + tab + "file", want}, binCase{line + tab + "-", boundNo})
		}
	}
	runBinCases(t, cases)
}
