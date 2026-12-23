package cruntime

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fantasim/canonlang/internal/diag"
)

// How an item is written to the driver, and BINARY.md §6.3's limits of one.
const (
	itemCase     = "item" + tab
	itemLabel    = "item.cbin"
	leftFmt      = "%s left %d"
	itemType     = typeName("UInt16")
	varintMost   = 10
	varintLast   = 1
	varintMore   = 0x80
	mostCount    = 16777215
	levels       = 512
	f64Bytes     = 8
	f32Bytes     = 4
	f64Fmt       = "%016x"
	shortVarints = 4
	ordinalKinds = "mcsa"
)

// refused is a read's failure at its item's first byte: the text of it for a file label.
type refused func(file string, at int64) string

// line is the driver's line of the failure at byte at of file.
func (r refused) line(file string, at int) string { return refusalLine(int64(at), r(file, int64(at))) }

// The refusals a read gives, by E8154's texts.
var (
	truncated    refused = diag.E8154.TextTruncated
	varintLong   refused = diag.E8154.TextVarintLong
	varintPadded refused = diag.E8154.TextVarintPadded
	badFloat     refused = diag.E8154.TextFloat
	badUTF8      refused = diag.E8154.TextUtf8
	badBits      refused = diag.E8154.TextBitSet
	badCount     refused = diag.E8154.TextCount
	tooDeep      refused = diag.E8154.TextDepth
	outOfType    refused = func(file string, at int64) string { return diag.E8154.TextIntRange(file, at, itemType) }
)

// refUvarint is BINARY.md §4.1's varint at the start of b as §6.3 checks it, and the bytes it takes: its bytes, then a tenth byte of 01, then no padding.
func refUvarint(b []byte) (uint64, int, refused) {
	for i, x := range b {
		switch {
		case i == varintMost-1 && x != varintLast:
			return 0, 0, varintLong
		case x == 0 && i > 0:
			return 0, 0, varintPadded
		case x < varintMore:
			v, _ := binary.Uvarint(b[:i+1])
			return v, i + 1, nil
		}
	}
	return 0, 0, truncated
}

// itemLine is one read of op over data with its two arguments.
func itemLine(op, a, b string, data []byte) string {
	return itemCase + strings.Join([]string{op, a, b, hex.EncodeToString(data)}, tab)
}

// item is a read of the driver's: its operation, its two arguments, and the bytes it reads.
type item struct {
	op, a, b string
	data     []byte
}

// gives is the case of the read giving value and leaving all but its first n bytes, or refused at byte 0.
func (i item) gives(value string, n int, bad refused) binCase {
	line := itemLine(i.op, i.a, i.b, i.data)
	if bad != nil {
		return binCase{line, bad.line(itemLabel, 0)}
	}
	return binCase{line, fmt.Sprintf(leftFmt, value, len(i.data)-n)}
}

// varintTexts are byte strings about every rule of a varint: each string of up to shortVarints bytes of a small alphabet, and strings of 9 to 12 bytes whose ninth or tenth byte is each interesting one.
func varintTexts() [][]byte {
	alphabet := []byte{0x00, 0x01, 0x7f, 0x80, 0xff}
	out := [][]byte{nil}
	for at := 0; len(out[at]) < shortVarints; at++ {
		for _, x := range alphabet {
			out = append(out, append(append([]byte{}, out[at]...), x))
		}
	}
	for n := varintMost - 1; n <= varintMost+2; n++ {
		for _, fill := range []byte{0x80, 0xff} {
			for _, last := range []byte{0x00, 0x01, 0x02, 0x7f, 0x80, 0x81, 0xff} {
				b := []byte(strings.Repeat(string([]byte{fill}), n))
				b[min(n, varintMost)-1] = last
				out = append(out, b)
			}
		}
	}
	return out
}

// BINARY.md §4.1, §6.3 (BIN-02, BIN-24), CODEGEN.md §8a.12 CBR-02, CBR-10: each checked read of a varint, an integer, an ordinal and a count tests its bytes, then its form, then its range, and refuses at its first byte with E8154's text; the unchecked decoders read what was accepted alike.
func TestCBinVarints(t *testing.T) {
	t.Parallel()
	var cases []binCase
	for _, b := range varintTexts() {
		u, n, bad := refUvarint(b)
		cases = append(cases, item{"uvarint", "", "", b}.gives(strconv.FormatUint(u, 10), n, bad))
		cases = append(cases, integerCases(b, u, n, bad)...)
		cases = append(cases, rangedCases(b, u, n, bad)...)
	}
	runBinCases(t, cases)
}

// integerCases read b, whose varint is u, n bytes or bad, as an integer within Int8, Int and one value, and as an unsigned one.
func integerCases(b []byte, u uint64, n int, bad refused) []binCase {
	var out []binCase
	x := int64(u>>1) ^ -int64(u&1)
	for _, r := range [][2]int64{{math.MinInt8, math.MaxInt8}, {math.MinInt64, math.MaxInt64}, {-1, -1}} {
		why := bad
		if bad == nil && (x < r[0] || x > r[1]) {
			why = outOfType
		}
		out = append(out, item{"int", strconv.FormatInt(r[0], 10), strconv.FormatInt(r[1], 10), b}.gives(strconv.FormatInt(x, 10), n, why))
	}
	for _, hi := range []uint64{0, math.MaxUint8, math.MaxUint64} {
		why := bad
		if bad == nil && u > hi {
			why = outOfType
		}
		out = append(out, item{"uint", strconv.FormatUint(hi, 10), "", b}.gives(strconv.FormatUint(u, 10), n, why))
	}
	return out
}

// rangedCases read b, whose varint is u, n bytes or bad, as an ordinal of each kind, below 2 or 128, and as a count of elements of a byte or a bit each.
func rangedCases(b []byte, u uint64, n int, bad refused) []binCase {
	var out []binCase
	for i, text := range []func(string, int64, uint64, diag.TypeArg) string{diag.E8154.TextMember, diag.E8154.TextCase, diag.E8154.TextSelector, diag.E8154.TextArm} {
		below := uint64(2) << (6 * (i % 2))
		why := bad
		if bad == nil && u >= below {
			why = func(file string, at int64) string { return text(file, at, u, itemType) }
		}
		out = append(out, item{"ordinal", strconv.FormatUint(below, 10), ordinalKinds[i : i+1], b}.gives(strconv.FormatUint(u, 10), n, why))
	}
	for _, per := range []uint64{1, byteBits} {
		why := bad
		if bad == nil && (u > mostCount || u > uint64(len(b)-n)*per) {
			why = badCount
		}
		out = append(out, item{"count", strconv.FormatUint(per, 10), "", b}.gives(strconv.FormatUint(u, 10), n, why))
	}
	return out
}

// BINARY.md §6.3, §7 (BIN-24, BIN-25): a count is at most 16,777,215, whatever its row holds.
func TestCBinCountLimit(t *testing.T) {
	t.Parallel()
	var cases []binCase
	for _, n := range []uint64{mostCount, mostCount + 1} {
		b := binary.AppendUvarint(nil, n)
		row := append(b, make([]byte, (mostCount+byteBits)/byteBits)...)
		var bad refused
		if n > mostCount {
			bad = badCount
		}
		cases = append(cases, item{"count", strconv.Itoa(byteBits), "", row}.gives(strconv.FormatUint(n, 10), len(b), bad))
	}
	runBinCases(t, cases)
}

// BINARY.md §4.1 to §4.5, §6.3 (BIN-02 to BIN-06, BIN-24), CODEGEN.md §8a.12 CBR-07: a string's length and then its bytes, both refused at the length; a bit set's bytes, then no bit past its count; a Bool byte; a float finite and not negative zero; and 512 levels, the 513th refused. After a refusal of any of them the cursor stands at the item and its output is not written (bin_main.c's item_case).
func TestCBinItems(t *testing.T) {
	t.Parallel()
	var cases []binCase
	for _, s := range []string{"\x00", "\x01a", "\x02a", "\x03h\xc3\xa9", "\x02h\xc3", "\x01\xff", "\x80\x00", "", "\x7fabc", "\x09123456789x", "\x0912345678\xe9"} {
		cases = append(cases, strCase([]byte(s)))
	}
	for n := range 2*byteBits + 2 {
		for _, last := range []byte{0x00, 0x01, 0x80, 0xff} {
			cases = append(cases, bitsCase(n, []byte{0xa5, last}), bitsCase(n, []byte{last}))
		}
	}
	for x := range byteValues {
		var bad refused
		if x > 1 {
			bad = func(file string, at int64) string { return diag.E8154.TextBoolByte(file, at, int64(x)) }
		}
		cases = append(cases, item{"byte01", "", "", []byte{byte(x), 0}}.gives(strconv.Itoa(x), 1, bad))
	}
	cases = append(cases, item{"byte01", "", "", nil}.gives("", 0, truncated))
	for _, f := range []float64{0, math.Copysign(0, -1), 1.5, 0.1, -0.1, math.MaxFloat64, math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64, math.NaN(), math.Inf(1), math.Inf(-1)} {
		cases = append(cases, floatCases(f)...)
	}
	for _, n := range []int{0, 1, levels - 1, levels, levels + 1} {
		var bad refused
		if n >= levels {
			bad = tooDeep
		}
		cases = append(cases, item{"enter", strconv.Itoa(n), "", nil}.gives(strconv.Itoa(n), 0, bad))
	}
	runBinCases(t, cases)
}

// strCase is a string read at the start of b.
func strCase(b []byte) binCase {
	n, at, bad := refUvarint(b)
	if bad == nil && n > uint64(len(b)-at) {
		bad = truncated
	}
	text := ""
	if bad == nil {
		text = string(b[at : at+int(n)])
		at += int(n)
	}
	if !utf8.ValidString(text) {
		bad = badUTF8
	}
	return item{"str", "", "", b}.gives(fmt.Sprintf(lineFmt, n, text), at, bad)
}

// bitsCase is a bit set of n bits read at the start of b.
func bitsCase(n int, b []byte) binCase {
	size := (n + byteBits - 1) / byteBits
	var bad refused
	var bits strings.Builder
	switch {
	case size > len(b):
		bad = truncated
	case n%byteBits != 0 && b[size-1]>>(n%byteBits) != 0:
		bad = badBits
	default:
		for i := range n {
			bits.WriteString(strconv.Itoa(int(b[i/byteBits] >> (i % byteBits) & 1)))
		}
	}
	return item{"bits", strconv.Itoa(n), "", b}.gives(bits.String(), size, bad)
}

// floatCases read f as a Float and as a Float32, whole and one byte short.
func floatCases(f float64) []binCase {
	b8 := binary.LittleEndian.AppendUint64(nil, math.Float64bits(f))
	b4 := binary.LittleEndian.AppendUint32(nil, math.Float32bits(float32(f)))
	return []binCase{
		item{"f64", "", "", b8}.gives(fmt.Sprintf(f64Fmt, math.Float64bits(f)), f64Bytes, refFloat(f)),
		item{"f32", "", "", b4}.gives(fmt.Sprintf(hexFmt, math.Float32bits(float32(f))), f32Bytes, refFloat(float64(float32(f)))),
		item{"f64", "", "", b8[:f64Bytes-1]}.gives("", 0, truncated), item{"f32", "", "", b4[:f32Bytes-1]}.gives("", 0, truncated),
	}
}

// refFloat is the refusal of a float that is NaN, infinite or negative zero, nil for another.
func refFloat(f float64) refused {
	if math.IsNaN(f) || math.IsInf(f, 0) || (f == 0 && math.Signbit(f)) {
		return badFloat
	}
	return nil
}
