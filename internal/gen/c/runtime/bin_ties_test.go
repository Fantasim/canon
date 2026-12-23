package cruntime_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The files of the ties and of the Durations, and how many of a head's section words a sweep of two faults covers.
const (
	scalarsReader = 0
	scalarSpan    = 90_000 // vector 1's d, 90s, in milliseconds
	miscSpan      = 2_000  // vector 6's span, 2s
	mostDuration  = 9_223_372_036_854
	pastDuration  = "intRange"
	shortCoded    = "noRow.dropRow" // bindiff's file of a coded table one row short of its members
	paddingFault  = "padding"
	sweptWords    = 24
	flipped       = 0xff
)

// flip is file with the byte at each place inverted, sealed again.
func flip(file []byte, places ...int) []byte {
	out := slices.Clone(file)
	for _, at := range places {
		out[at] ^= flipped
	}
	return bindiff.Reseal(out)
}

// shortOf is bindiff's directed file of x whose table lacks a member's row.
func shortOf(t *testing.T, x vector) []byte {
	t.Helper()
	hostile, err := bindiff.Hostile(x.file, x.p, x.v, nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(hostile, func(c bindiff.Case) bool { return c.Name == shortCoded })
	if i < 0 {
		t.Fatalf("%s: bindiff has no %s", x.name, shortCoded)
	}
	return hostile[i].File
}

// BINARY.md §6.1 steps 11 and 12 (BIN-24), CODEGEN.md §8a.12 CBR-02: two ties of the total order that the committed files do not hold: the schema's padding is judged before a directory that does not fit, and the order's padding before a member with no row. Each second fault alone gives its own refusal.
func TestCBinTies(t *testing.T) {
	t.Parallel()
	statuses, badges := vectors(t)[statusesReader], vectors(t)[badgesReader]
	short := shortOf(t, badges)
	schemaEnd := schemaTextAt + len(cruntime.SchemaOf(statuses.file))
	orderEnd := orderAt(short) + wordBytes*int(binary.LittleEndian.Uint32(short[rowCountAt:]))
	var cases []cruntime.BinCase
	for _, tie := range []struct {
		x      vector
		file   []byte
		places []int
		want   string
	}{
		{statuses, statuses.file, []int{rowCountAt + 1}, "section"},
		{statuses, statuses.file, []int{rowCountAt + 1, schemaEnd}, paddingFault},
		{badges, short, nil, "noRow"},
		{badges, short, []int{orderEnd}, paddingFault},
	} {
		c, got := tie.x.verdict(t, flip(tie.file, tie.places...))
		if got != tie.want {
			t.Errorf("%s with %v inverted: binwire gives %q, want %q", tie.x.name, tie.places, got, tie.want)
		}
		cases = append(cases, c)
	}
	cruntime.RunBinCases(t, cases)
}

// headPlaces are the bytes of a head a sweep inverts: each of its fixed fields, the schema's first byte and padding, then the first byte of each word of its sections and checksum, and of the first chunk's first word.
func headPlaces(file []byte) []int {
	var out []int
	for at := range schemaTextAt + 1 {
		out = append(out, at)
	}
	dir, head := directoryOf(file), int(binary.LittleEndian.Uint32(file[headSizeAt:]))
	for at := schemaTextAt + len(cruntime.SchemaOf(file)); at < dir; at++ {
		out = append(out, at)
	}
	for at := dir; at <= min(head, dir+wordBytes*sweptWords); at += wordBytes {
		out = append(out, at)
	}
	return out
}

// BINARY.md §6.1 (BIN-24), CODEGEN.md §8a.12 CBR-02: every two bytes of a head inverted at once, in its fixed fields, its padding and its sections, give binwire's first failure at its offset: whatever two steps fail, the earlier one is the refusal.
func TestCBinHeadPairs(t *testing.T) {
	t.Parallel()
	var cases []cruntime.BinCase
	for _, x := range vectors(t) {
		if x.reader == fnsVector {
			continue
		}
		places := headPlaces(x.file)
		for i, a := range places {
			c, _ := x.verdict(t, flip(x.file, a))
			cases = append(cases, c)
			for _, b := range places[i+1:] {
				c, _ := x.verdict(t, flip(x.file, a, b))
				cases = append(cases, c)
			}
		}
	}
	cruntime.RunBinCases(t, cases)
}

// withSpan is a file of one row with its one Duration of was milliseconds, the last such varint of the row, written as is, its row's end, its chunk's and its checksums made right.
func withSpan(t *testing.T, file []byte, was, is int64) []byte {
	t.Helper()
	head := int(binary.LittleEndian.Uint32(file[headSizeAt:]))
	row := file[head+wordBytes:][:binary.LittleEndian.Uint32(file[head:])]
	old := binary.AppendVarint(nil, was)
	at := bytes.LastIndex(row, old)
	if at < 0 {
		t.Fatalf("no Duration of %d ms", was)
	}
	row = slices.Concat(row[:at], binary.AppendVarint(nil, is), row[at+len(old):])
	out := binary.LittleEndian.AppendUint32(slices.Clone(file[:head]), uint32(len(row)))
	out = append(out, row...)
	out = append(out, make([]byte, padded(len(out))-len(out))...)
	binary.LittleEndian.PutUint32(out[directoryOf(out):], uint32(len(out)))
	return bindiff.Reseal(out)
}

// TYPES.md §7.2, BINARY.md §4.2, §6.3 (BIN-24): a Duration is from -9,223,372,036,854 to 9,223,372,036,854 ms, both read, and one past either is `intRange`, in a record and in an optional field.
func TestCBinDurations(t *testing.T) {
	t.Parallel()
	var cases []cruntime.BinCase
	for _, x := range []struct {
		vector
		was int64
	}{{vectors(t)[scalarsReader], scalarSpan}, {vectors(t)[miscReader], miscSpan}} {
		for _, d := range []struct {
			ms   int64
			want string
		}{
			{mostDuration, ""}, {-mostDuration, ""}, {mostDuration + 1, pastDuration}, {-mostDuration - 1, pastDuration},
			{math.MaxInt64, pastDuration}, {math.MinInt64, pastDuration},
		} {
			c, got := x.verdict(t, withSpan(t, x.file, x.was, d.ms))
			if got != d.want {
				t.Errorf("%s: %d ms: binwire gives %q, want %q", x.name, d.ms, got, d.want)
			}
			cases = append(cases, c)
		}
	}
	cruntime.RunBinCases(t, cases)
}
