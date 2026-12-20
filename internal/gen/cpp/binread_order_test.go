package cppgen_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// orderSrc is package q, in data mode: a table of six rows holding each shape a row-level tie needs (BINARY.md §6): an absent optional before a String, a refined Int, a keyed list keyed by a refined Int, a map, a ref into the table, a coded ref and an absent Bool; and a keyed list of six parts, whose rows hold their key field.
const orderSrc = `/// The row-level ties of the total order: ADR-0028 §6, TestBinReadOrder.
package q

/// A kind, coded.
record Kind {
  /// Its code.
  code: UInt8 @stable
}

/// The kinds.
let kinds: stable table Kind = {
  a { code: 1 }
  b { code: 2 }
}

/// A part.
record Part {
  /// Its key.
  k: Int(0..9)
  /// Its weight.
  w: Int
}

/// A row.
record Row {
  /// A note, maybe.
  note: String?
  /// Its number.
  n: Int(0..99)
  /// Its parts.
  parts: [Part] keyed by k
  /// Weights by name.
  m: {String: Int}
  /// The next row, maybe.
  next: (ref rows)?
  /// Its kind.
  kind: ref kinds
  /// Hot, maybe.
  hot: Bool?
  /// Its text, last: a String after the map's keys.
  s: String
}

/// The rows.
let rows: table Row = {
  r0 { hot: true, s: "zero", n: 0, parts: [{ k: 1, w: 1 }, { k: 2, w: 2 }, { k: 3, w: 3 }, { k: 4, w: 4 }], m: { "a": 1, "b": 2, "c": 3 }, next: r1, kind: a }
  r1 { note: "x", s: "one", n: 1, parts: [{ k: 1, w: 1 }, { k: 2, w: 2 }], m: { "a": 1, "b": 2 }, next: r2, kind: b }
  r2 { s: "two", n: 2, parts: [{ k: 1, w: 1 }, { k: 2, w: 2 }], m: { "a": 1 }, next: r3, kind: a }
  r3 { s: "three", n: 3, parts: [{ k: 1, w: 1 }], m: {}, next: r4, kind: b }
  r4 { s: "four", n: 4, parts: [{ k: 1, w: 1 }], m: {}, next: r5, kind: a }
  r5 { s: "five", n: 5, parts: [], m: {}, kind: b }
}

/// Parts keyed by their key.
let plist: [Part] keyed by k = [{ k: 1, w: 1 }, { k: 2, w: 2 }, { k: 3, w: 3 }, { k: 4, w: 4 }, { k: 5, w: 5 }, { k: 6, w: 6 }]

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/q", namespace: "od::q", mode: data }
`

// orderDriver opens each `<value> <path>` pair's bytes as q's rows or plist and prints its verdict as bindiff.Parse reads it.
const orderDriver = `#include "q/q.gen.h"
#include <cstdio>
#include <string>
#include <vector>

int main(int argc, char** argv) {
    for (int i = 1; i + 1 < argc; i += 2) {
        std::vector<unsigned char> b;
        std::FILE* f = nullptr;
#ifdef _MSC_VER
        if (fopen_s(&f, argv[i + 1], "rb") != 0) f = nullptr;
#else
        f = std::fopen(argv[i + 1], "rb");
#endif
        if (f != nullptr) {
            unsigned char block[4096];
            for (std::size_t n; (n = std::fread(block, 1, sizeof block, f)) > 0;) b.insert(b.end(), block, block + n);
            std::fclose(f);
        }
        std::printf("== %s\n", argv[i + 1]);
        std::string e;
        const bool ok = std::string(argv[i]) == "rows" ? od::q::Rows::Open(b.data(), b.size(), e) != nullptr
                                                       : od::q::Plist::Open(b.data(), b.size(), e) != nullptr;
        if (ok) {
            std::printf("OK\n");
        } else {
            std::printf("ERR %s\n", e.c_str());
        }
    }
    return 0;
}
`

// orderTie is two variants of E8154 a file holds a fault of each of: first, the one BINARY.md §6's total order meets first, is the refusal.
type orderTie struct{ first, second string }

// orderTies are the row-level ties ADR-0028 §6 names (TestBinReadOrder): an absent bit and a later bad String, a key field and a later truncated row, a refinement and a later structural fault, a key's refinement and a repeat, a map key repeat and a later key's failure, a keyed-list repeat and a bad later field, noEntry and a later structural fault.
var orderTies = []orderTie{
	{"absentBit", "utf8"},
	{"keyField", "truncated"},
	{"value", "truncated"},
	{"keyRepeat", "value"},
	{"keyRepeat", "utf8"},
	{"noEntry", "truncated"},
}

// orderAlone are the variants a single fault must give, not another: a coded ref past its code type (intRange, not unknownValue), a String whose non-minimal length runs past its row (varintPadded).
var orderAlone = []string{"intRange", "varintPadded"}

// orderComposed is good with the bytes b changes, then those a changes (a's win where both change one), resealed (bindiff.Reseal): the two faults in one file; false when the files differ in length.
func orderComposed(good, a, b []byte) ([]byte, bool) {
	if len(a) != len(good) || len(b) != len(good) {
		return nil, false
	}
	out := slices.Clone(good)
	for i := range good {
		switch {
		case a[i] != good[i]:
			out[i] = a[i]
		case b[i] != good[i]:
			out[i] = b[i]
		}
	}
	return bindiff.Reseal(out), true
}

// orderVariant is binwire.Verdict's variant on file, "" when it accepts it.
func orderVariant(t *testing.T, p *ir.Package, v *ir.Value, file []byte) string {
	t.Helper()
	_, err := binwire.Verdict(p, v, file, binwire.Reader{Label: v.Name + binExt, Mode: binwire.Strict})
	var r *binwire.RefusalError
	if errors.As(err, &r) {
		return r.Variant
	}
	return ""
}

// BIN-24, BINARY.md §6, CODEGEN.md §5.9 (ADR-0028 §6, Tests: TestBinReadOrder): files of two row-level faults, each pair of the directed hostile set's single faults composed and resealed, among them every tie orderTies names, and the single faults orderAlone names, are refused by the generated C++ reader, built with every compiler, with binwire.Verdict's text, byte for byte: the fault the total order meets first.
func TestBinReadOrder(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "project.canon"), []byte(stProject))
	writeBytes(t, filepath.Join(dir, "q", "q.canon"), []byte(orderSrc))
	b := brAnalyze(t, dir)
	var files []brFile
	var names []string
	var want []bindiff.Result
	found := map[string]bool{}
	for _, name := range orderValues {
		p, v := b.value(t, "q", name)
		byVariant := orderSingles(t, p, v, b.bins[name])
		byVariant[orderTruncated] = append([][]byte{orderLateTruncation(t, p, v, b.bins[name])}, byVariant[orderTruncated]...)
		add := func(label string, file []byte) {
			files, names = append(files, brFile{name, file}), append(names, name+": "+label)
			want = append(want, brWant(t, p, v, file, nil))
			found[label] = true
		}
		ov := orderValue{p: p, v: v, good: b.bins[name], byVariant: byVariant}
		for _, tie := range orderTies {
			if file, ok := ov.tieFile(t, tie); ok {
				add(tie.first+" then "+tie.second, file)
			}
		}
		for _, variant := range orderAlone {
			if len(byVariant[variant]) > 0 {
				add(variant, byVariant[variant][0])
			}
		}
	}
	for _, tie := range orderTies {
		if !found[tie.first+" then "+tie.second] {
			t.Errorf("no file of %s then %s refused %s", tie.first, tie.second, tie.first)
		}
	}
	for _, variant := range orderAlone {
		if !found[variant] {
			t.Errorf("no hostile file of variant %s", variant)
		}
	}
	brCompare(t, brRun(t, b, orderDriver, nil, files), want, names)
}

// orderValues are package q's values the test reads.
var orderValues = []string{"rows", "plist"}

// orderSingles are the directed hostile files of value v of package p in strict mode, by the variant binwire.Verdict refuses each with.
func orderSingles(t *testing.T, p *ir.Package, v *ir.Value, good []byte) map[string][][]byte {
	t.Helper()
	cases, err := bindiff.Hostile(good, p, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	byVariant := map[string][][]byte{}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			byVariant[c.Want] = append(byVariant[c.Want], c.File)
		}
	}
	return byVariant
}

// orderValue is a value of package q, its good file and its directed hostile files by variant.
type orderValue struct {
	p         *ir.Package
	v         *ir.Value
	good      []byte
	byVariant map[string][][]byte
}

// tieFile is a composition of a file of tie.first's fault (a hostile file binwire.Verdict refuses with it) with one of tie.second's that binwire.Verdict refuses with tie.first.
func (o orderValue) tieFile(t *testing.T, tie orderTie) ([]byte, bool) {
	t.Helper()
	for _, a := range o.byVariant[tie.first] {
		for _, c := range o.byVariant[tie.second] {
			file, ok := orderComposed(o.good, a, c)
			if ok && orderVariant(t, o.p, o.v, file) == tie.first {
				return file, true
			}
		}
	}
	return nil, false
}

// The late truncation orderLateTruncation writes: the third row's last value, a String's length or an Int's varint, made to run past its row (BINARY.md §6.3 `truncated`).
const (
	orderTruncated = "truncated"
	orderLateRow   = 2
	orderPastRow   = 0x7f // a String length past any row's end
	orderMoreBit   = 0x80 // a varint byte's continuation bit
)

// orderLateTruncation is good, value v of package p, with its third row's last value running past the row's end: the byte found where good and the file of the same value with that value changed differ (rows: r2's s "two", then "twx", its length three bytes before; plist: the third part's w 3, its svarint 6, then 42, 84), resealed.
func orderLateTruncation(t *testing.T, p *ir.Package, v *ir.Value, good []byte) []byte {
	t.Helper()
	vv := *v
	var from, to byte
	var back int
	switch x := v.V.(type) {
	case *value.Table:
		row := *x.Entries[orderLateRow]
		row.Fields = slices.Clone(row.Fields)
		row.Fields[len(row.Fields)-1] = &value.Str{V: "twx", T: types.StringType}
		tbl := *x
		tbl.Entries = slices.Clone(x.Entries)
		tbl.Entries[orderLateRow], vv.V = &row, &tbl
		from, to, back = 'o', 'x', len("two")
	case *value.List:
		row := *x.Elems[orderLateRow].(*value.Record)
		row.Fields = slices.Clone(row.Fields)
		row.Fields[len(row.Fields)-1] = &value.Int{V: 42, T: types.IntType}
		l := *x
		l.Elems = slices.Clone(x.Elems)
		l.Elems[orderLateRow], vv.V = &row, &l
		from, to = 6, 84
	default:
		t.Fatalf("%s: no table or list", v.Name)
	}
	alt := bvEncode(t, p, &vv)
	for i := range min(len(good), len(alt)) {
		if good[i] != from || alt[i] != to {
			continue
		}
		out := slices.Clone(good)
		if back > 0 {
			out[i-back] = orderPastRow
		} else {
			out[i] |= orderMoreBit
		}
		return bindiff.Reseal(out)
	}
	t.Fatalf("%s: the third row's last value is not where the files differ", v.Name)
	return nil
}
