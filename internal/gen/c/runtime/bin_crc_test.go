package cruntime

import (
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// BINARY.md §3's checksum: its reflected polynomial, its check value, the lengths and offsets every form is compared over, and the shape of the tables.
const (
	crcPolynomial = 0x82F63B78
	crcCheckText  = "123456789"
	crcCheck      = "e3069283"
	crcMostBytes  = 4096
	crcOffsets    = 8
	crcSlices     = 8
	nibbleValues  = 16
	fnvBasis      = 2166136261
	fnvPrime      = 16777619
	hexFmt        = "%08x"
	crcCase       = "crc" + tab
	crcsCase      = "crcs" + tab
	utf8Case      = "utf8" + tab
	wordBits32    = 32
)

var (
	// reCrcTable is a table of canon_c_bin.c: its dimensions, then its numbers up to the closing brace.
	reCrcTable = regexp.MustCompile(`(?s)static const uint32_t canon_bin_crc_table((?:\[\d+\])+) = \{(.*?)\n\};`)
	reHexWord  = regexp.MustCompile(`0x([0-9a-f]{8})u`)
	castagnoli = crc32.MakeTable(crc32.Castagnoli)
)

// BINARY.md §3 (BIN-02), CODEGEN.md §8a.12 CBR-13: canon_c_bin.c's literal tables are the CRC of each byte under §3's polynomial, bit by bit, followed by 0 to 7 zero bytes, and of each four-bit value; and both forms give §3's check value, and Go's CRC-32C on every length from 0 to 4,096 at every offset from 0 to 7.
func TestCBinCRC(t *testing.T) {
	t.Parallel()
	tables := reCrcTable.FindAllStringSubmatch(BinSource, -1)
	if len(tables) != 2 {
		t.Fatalf("canon_c_bin.c holds %d CRC tables, want the eight slices and the nibbles", len(tables))
	}
	sameWords(t, tables[0], slicedTable())
	sameWords(t, tables[1], crcRow(nibbleValues, wordBits32/crcSlices))
	rng := rand.New(rand.NewPCG(seedLo, seedHi))
	data := make([]byte, crcMostBytes+crcOffsets-1)
	for i := range data {
		data[i] = byte(rng.IntN(byteValues))
	}
	h := uint32(fnvBasis)
	for at := range crcOffsets {
		for n := range crcMostBytes + 1 {
			h = (h ^ crc32.Checksum(data[at:at+n], castagnoli)) * fnvPrime
		}
	}
	runBinCases(t, []binCase{
		{crcCase + hex.EncodeToString([]byte(crcCheckText)), crcCheck},
		{crcCase, fmt.Sprintf(hexFmt, 0)},
		{crcCase + hex.EncodeToString(data), fmt.Sprintf(hexFmt, crc32.Checksum(data, castagnoli))},
		{crcsCase + hex.EncodeToString(data), fmt.Sprintf(hexFmt, h)},
	})
}

// sameWords fails t unless a table of the C text holds want.
func sameWords(t *testing.T, table []string, want []uint32) {
	t.Helper()
	got := reHexWord.FindAllStringSubmatch(table[2], -1)
	if len(got) != len(want) {
		t.Fatalf("canon_bin_crc_table%s holds %d numbers, want %d", table[1], len(got), len(want))
	}
	for i, m := range got {
		if x, err := strconv.ParseUint(m[1], hexBase, wordBits32); err != nil || uint32(x) != want[i] {
			t.Fatalf("canon_bin_crc_table%s: number %d is %s, want %08x", table[1], i, m[1], want[i])
		}
	}
}

// crcRow is the CRC register each of the first n values leaves after steps bits, from the polynomial alone.
func crcRow(n, steps int) []uint32 {
	out := make([]uint32, n)
	for v := range out {
		c := uint32(v)
		for range steps {
			c = c>>1 ^ crcPolynomial*(c&1)
		}
		out[v] = c
	}
	return out
}

// slicedTable is slicing-by-8's table: row k is each byte's CRC after k more zero bytes.
func slicedTable() []uint32 {
	first := crcRow(byteValues, crcSlices)
	out := first
	for k := 1; k < crcSlices; k++ {
		for _, c := range out[len(out)-byteValues:] {
			out = append(out, c>>crcSlices^first[c&(byteValues-1)])
		}
	}
	return out
}

// BINARY.md §4.1, §6.3 (BIN-03), WIRE.md §8.4: the runtime's UTF-8 check agrees with Go's on every one- and two-byte string's shape, on the bounds of each length, the surrogates and the overlong forms, at every place around the eight-byte step.
func TestCBinUTF8(t *testing.T) {
	t.Parallel()
	texts := []string{
		"", "\x00", "\x7f", "\x80", "\xbf", "\xc0\x80", "\xc1\xbf", "\xc2\x80", "\xdf\xbf", "\xdf", "\xe0\x9f\xbf", "\xe0\xa0\x80", "\xed\x9f\xbf",
		"\xed\xa0\x80", "\xed\xbf\xbf", "\xee\x80\x80", "\xef\xbf\xbf", "\xe1\x80", "\xf0\x8f\xbf\xbf", "\xf0\x90\x80\x80", "\xf4\x8f\xbf\xbf",
		"\xf4\x90\x80\x80", "\xf5\x80\x80\x80", "\xf8\x88\x80\x80\x80", "\xff", "\xf1\x80\x80", "\xe2\x28\xa1", "\xf0\x28\x8c\xbc", "\xf0\x90\x28\xbc",
	}
	var cases []binCase
	for _, s := range texts {
		for pad := range crcOffsets + 1 {
			for _, text := range []string{strings.Repeat("a", pad) + s, s + strings.Repeat("a", pad), strings.Repeat("b", pad) + s + strings.Repeat("c", crcOffsets)} {
				cases = append(cases, utf8CaseOf(text))
			}
		}
	}
	for lead := range byteValues {
		for next := range byteValues {
			cases = append(cases, utf8CaseOf(string([]byte{byte(lead), byte(next)})))
		}
	}
	runBinCases(t, cases)
}

// utf8CaseOf is the check of text's bytes.
func utf8CaseOf(text string) binCase {
	want := "0"
	if utf8.ValidString(text) {
		want = "1"
	}
	return binCase{utf8Case + hex.EncodeToString([]byte(text)), want}
}
