package cppruntime

import (
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// The item corpus: its driver, its label, and the place of each row in its file.
const (
	cursorMain   = "bin_cursor_main.cpp"
	cursorLabel  = "cursor.cbin"
	rowAt        = 3
	okPrefix     = "ok "
	tenNines     = "ffffffffffffffffff"
	maxCountHex  = "ffffff07"
	pastCountHex = "80808008"
	countBytes   = 1 << 21
	depthLimit   = 512
)

// itemCase is one read of TestBinCursor: the read, the row's bytes in hex, zero bytes appended, its arguments, and
// what it gives (the value after okPrefix, or the refusal's text).
type itemCase struct {
	op, row string
	zeros   int
	args    []string
	want    string
}

func (c itemCase) probe() probeCase {
	fields := append([]string{c.op, strconv.Itoa(rowAt), c.row, strconv.Itoa(c.zeros)}, c.args...)
	return probeCase{strings.Join(fields, fieldSep) + newline, c.want}
}

func ok(v string) string { return okPrefix + v }

// varintCases are BINARY.md §3 and §6.3's varint rules: bytes within the row, a tenth byte 01, a minimal last byte.
func varintCases() []itemCase {
	e := diag.E8154
	return []itemCase{
		{op: "uvarint", row: "00", want: ok("0")},
		{op: "uvarint", row: "8001", want: ok("128")},
		{op: "uvarint", row: tenNines + "01", want: ok("18446744073709551615")},
		{op: "uvarint", row: tenNines + "02", want: e.TextVarintLong(cursorLabel, rowAt)},
		{op: "uvarint", row: tenNines + "00", want: e.TextVarintLong(cursorLabel, rowAt)},
		{op: "uvarint", row: tenNines + "81", want: e.TextVarintLong(cursorLabel, rowAt)},
		{op: "uvarint", row: "8100", want: e.TextVarintPadded(cursorLabel, rowAt)},
		{op: "uvarint", row: "808000", want: e.TextVarintPadded(cursorLabel, rowAt)},
		{op: "uvarint", row: "", want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "uvarint", row: "ffff", want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "svarint", row: "05", want: ok("-3")},
		{op: "svarint", row: "feffffffffffffffff01", want: ok("9223372036854775807")},
		{op: "svarint", row: tenNines + "01", want: ok("-9223372036854775808")},
		{op: "svarint", row: "8100", want: e.TextVarintPadded(cursorLabel, rowAt)},
	}
}

// rangeCases are §6.3's range rules: an integer within its type, an ordinal below its count.
func rangeCases() []itemCase {
	e := diag.E8154
	tone := typeName("Tone")
	return []itemCase{
		{op: "int", row: "ff01", args: []string{"-128", "127", "Int8"}, want: ok("-128")},
		{op: "int", row: "8102", args: []string{"-128", "127", "Int8"}, want: e.TextIntRange(cursorLabel, rowAt, typeName("Int8"))},
		{op: "int", row: "ebeb82bdef9804", args: []string{"-9223372036854", "9223372036854", "Duration"}, want: ok("-9223372036854")},
		{op: "int", row: "eeeb82bdef9804", args: []string{"-9223372036854", "9223372036854", "Duration"}, want: e.TextIntRange(cursorLabel, rowAt, typeName("Duration"))},
		{op: "uint", row: "ff01", args: []string{"255", "UInt8"}, want: ok("255")},
		{op: "uint", row: "8002", args: []string{"255", "UInt8"}, want: e.TextIntRange(cursorLabel, rowAt, typeName("UInt8"))},
		{op: "uint", row: "80", args: []string{"255", "UInt8"}, want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "ordinal", row: "02", args: []string{"3", "member", "Tone"}, want: ok("2")},
		{op: "ordinal", row: "03", args: []string{"3", "member", "Tone"}, want: e.TextMember(cursorLabel, rowAt, 3, tone)},
		{op: "ordinal", row: "03", args: []string{"3", "case", "Tone"}, want: e.TextCase(cursorLabel, rowAt, 3, tone)},
		{op: "ordinal", row: "03", args: []string{"3", "selector", "Tone"}, want: e.TextSelector(cursorLabel, rowAt, 3, tone)},
		{op: "ordinal", row: "8001", args: []string{"3", "arm", "Tone"}, want: e.TextArm(cursorLabel, rowAt, 128, tone)},
	}
}

// countCases are §6.3's count rule and §7's limit: at most 16,777,215 and the bytes left, times 8 only when asked.
func countCases() []itemCase {
	e := diag.E8154
	return []itemCase{
		{op: "count", row: "04", zeros: 4, args: []string{"1"}, want: ok("4")},
		{op: "count", row: "05", zeros: 4, args: []string{"1"}, want: e.TextCount(cursorLabel, rowAt)},
		{op: "count", row: "20", zeros: 4, args: []string{"8"}, want: ok("32")},
		{op: "count", row: "21", zeros: 4, args: []string{"8"}, want: e.TextCount(cursorLabel, rowAt)},
		{op: "count", row: maxCountHex, zeros: countBytes, args: []string{"8"}, want: ok("16777215")},
		{op: "count", row: pastCountHex, zeros: countBytes, args: []string{"8"}, want: e.TextCount(cursorLabel, rowAt)},
		{op: "count", row: "80", args: []string{"1"}, want: e.TextTruncated(cursorLabel, rowAt)},
	}
}

// formCases are §6.3's form rules: a bit set's spare bits, a Bool byte, a float, a string as two items, the nesting.
func formCases() []itemCase {
	e := diag.E8154
	return []itemCase{
		{op: "bits", row: "07", args: []string{"3"}, want: ok("07")},
		{op: "bits", row: "08", args: []string{"3"}, want: e.TextBitSet(cursorLabel, rowAt)},
		{op: "bits", row: "ff", args: []string{"9"}, want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "bits", row: "", args: []string{"0"}, want: ok("")},
		{op: "byte01", row: "01", want: ok("1")},
		{op: "byte01", row: "02", want: e.TextBoolByte(cursorLabel, rowAt, 2)},
		{op: "byte01", row: "", want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "f64", row: "9a9999999999b93f", want: ok("9a9999999999b93f")},
		{op: "f64", row: "000000000000f87f", want: e.TextFloat(cursorLabel, rowAt)},
		{op: "f64", row: "000000000000f07f", want: e.TextFloat(cursorLabel, rowAt)},
		{op: "f64", row: "000000000000f0ff", want: e.TextFloat(cursorLabel, rowAt)},
		{op: "f64", row: "0000000000000080", want: e.TextFloat(cursorLabel, rowAt)},
		{op: "f64", row: "00000000000000", want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "f32", row: "0000c03f", want: ok("0000c03f")},
		{op: "f32", row: "0000c07f", want: e.TextFloat(cursorLabel, rowAt)},
		{op: "f32", row: "0000807f", want: e.TextFloat(cursorLabel, rowAt)},
		{op: "f32", row: "00000080", want: e.TextFloat(cursorLabel, rowAt)},
		{op: "f32", row: "0000c0", want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "str", row: "02c3a9", want: ok("é")},
		{op: "str", row: "03c3a9", want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "str", row: "8100", want: e.TextVarintPadded(cursorLabel, rowAt)},
		{op: "str", row: "01c0", want: e.TextUtf8(cursorLabel, rowAt)},
		{op: "str", row: "02c080", want: e.TextUtf8(cursorLabel, rowAt)},
		{op: "str", row: "03eda080", want: e.TextUtf8(cursorLabel, rowAt)},
		{op: "enter", row: "", args: []string{strconv.Itoa(depthLimit)}, want: ok(strconv.Itoa(depthLimit))},
		{op: "enter", row: "", args: []string{strconv.Itoa(depthLimit + 1)}, want: e.TextDepth(cursorLabel, rowAt)},
		{op: "leaf", row: "", args: []string{strconv.Itoa(depthLimit - 1)}, want: ok(strconv.Itoa(depthLimit - 1))},
		{op: "leaf", row: "", args: []string{strconv.Itoa(depthLimit)}, want: e.TextDepth(cursorLabel, rowAt)},
	}
}

// shortCases pin each read's common case (a one- or two-byte varint) to its whole rules, BINARY.md §6.3.
func shortCases() []itemCase {
	e := diag.E8154
	tone := typeName("Tone")
	return []itemCase{
		{op: "int", row: "04", args: []string{"-1", "1", "Int8"}, want: e.TextIntRange(cursorLabel, rowAt, typeName("Int8"))},
		{op: "int", row: "8001", args: []string{"-64", "64", "Int8"}, want: ok("64")},
		{op: "int", row: "8201", args: []string{"-64", "64", "Int8"}, want: e.TextIntRange(cursorLabel, rowAt, typeName("Int8"))},
		{op: "int", row: "8000", args: []string{"-64", "64", "Int8"}, want: e.TextVarintPadded(cursorLabel, rowAt)},
		{op: "uint", row: "ff7f", args: []string{"16383", "UInt16"}, want: ok("16383")},
		{op: "uint", row: "ff7f", args: []string{"16382", "UInt16"}, want: e.TextIntRange(cursorLabel, rowAt, typeName("UInt16"))},
		{op: "uint", row: "808001", args: []string{"65535", "UInt16"}, want: ok("16384")},
		{op: "ordinal", row: "8101", args: []string{"200", "member", "Tone"}, want: ok("129")},
		{op: "ordinal", row: "8101", args: []string{"129", "member", "Tone"}, want: e.TextMember(cursorLabel, rowAt, 129, tone)},
		{op: "ordinal", row: "81", args: []string{"200", "member", "Tone"}, want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "count", row: "8001", zeros: 128, args: []string{"1"}, want: ok("128")},
		{op: "count", row: "8001", zeros: 127, args: []string{"1"}, want: e.TextCount(cursorLabel, rowAt)},
		{op: "count", row: "8001", zeros: 16, args: []string{"8"}, want: ok("128")},
		{op: "str", row: "0161", want: ok("a")},
		{op: "str", row: "0261", want: e.TextTruncated(cursorLabel, rowAt)},
		{op: "str", row: "00", want: ok("")},
		{op: "byte01", row: "00", want: ok("0")},
		{op: "f64", row: "0000000000000000", want: ok("0000000000000000")},
		{op: "f32", row: "00000000", want: ok("00000000")},
	}
}

// noteCases are ADR-0028 §6.6's judgements kept in encoding order: few in place, more past the inline ones.
func noteCases() []itemCase {
	seq := func(n int) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(strconv.Itoa(i) + "." + strconv.Itoa(i+1) + "." + strconv.Itoa(i+2) + ",")
		}
		return b.String()
	}
	var out []itemCase
	for _, n := range []int{0, 3, 8, 9, 20} {
		out = append(out, itemCase{op: "notes", row: "", args: []string{strconv.Itoa(n)}, want: ok(seq(n))})
	}
	return out
}

// TestBinCursor proves BINARY.md §6.3 for canon_runtime_bin.h's Cursor on every compiler row: each item's bytes, form and range in that order, refused at its first byte, counted from the file's first byte, with diag's text.
func TestBinCursor(t *testing.T) {
	var cases []probeCase
	for _, group := range [][]itemCase{varintCases(), rangeCases(), countCases(), formCases(), shortCases(), noteCases()} {
		for _, c := range group {
			cases = append(cases, c.probe())
		}
	}
	eachCompiler(t, cursorMain, checkedFlags(), func(t *testing.T, exe string) {
		compareOutput(t, cursorMain, exe, cases)
	})
}
