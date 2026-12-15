package cppgen_test

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdNever is a project of records with an optional Never field, which no byte of a file holds and no member stores (CODEGEN.md §4.4, §7.2), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, among Bools, in a nested record, a list's element, a case, a keyed list's row, and a record of another package this package's reader reads; a case and that record are values too, so their bit areas get directed files of their own. It is driven over its good and directed hostile files and its mutants.
var bdNever = bdProject{name: "nv", sources: map[string]string{"nv/nv.canon": bdNeverSrc, "nvlib/nvlib.canon": bdNeverLibSrc}, pkg: "nv", values: []string{"r", "o", "p", "h", "ks", "m", "m2", "vc", "f"}}

// bdNeverSrc is the data package of bdNever.
const bdNeverSrc = `/// Fields of no value.
package nv

import nvlib

/// A field of no value between two numbers: its presence bit is the bit area's only bit.
record R {
  /// A number.
  a: Int
  /// Never there.
  n: Never?
  /// Another number.
  b: Int
}

/// Only fields of no value.
record O {
  /// Never there.
  n: Never?
  /// Never there either.
  m: Never?
}

/// A field of no value among optional fields that are not Bool.
record P {
  /// An optional number.
  x: Int?
  /// Never there.
  n: Never?
  /// An optional text.
  y: String?
}

/// R nested, R in a list, cases, and a record of another package.
record H {
  /// A nested R.
  inner: R
  /// Rs in a list.
  rs: [R]
  /// A case with no other field.
  vc: V
  /// A case with a number.
  vd: V
  /// A record of nvlib.
  f: nvlib.F
}

/// Cases holding a field of no value.
variant V {
  /// Only a field of no value.
  c {
    /// Never there.
    n: Never?
  }
  /// A number and a field of no value.
  d {
    /// A number.
    k: Int
    /// Never there.
    n: Never?
  }
}

/// A row holding a field of no value.
record K {
  /// Its key.
  id: String
  /// Never there.
  n: Never?
}

/// A field of no value beside Bools: presence bits among a Bool's value bit and an optional Bool's two bits.
record M {
  /// A Bool.
  a: Bool
  /// Never there.
  n: Never?
  /// An optional Bool.
  o: Bool?
  /// An optional number.
  x: Int?
  /// Never there either.
  n2: Never?
}

/// A case and no bit of its own.
record W {
  /// A case.
  v: V
}

/// An R.
let r: R = { a: 1, b: 2 }

/// An O.
let o: O = {}

/// A P.
let p: P = { x: 3 }

/// An H.
let h: H = { inner: { a: 4, b: 5 }, rs: [{ a: 6, b: 7 }, { a: 8, b: 9 }], vc: c {}, vd: d { k: 11 }, f: nvlib.F { w: 10 } }

/// Rows.
let ks: [K] keyed by id = [{ id: "one" }, { id: "two" }]

/// An M, its optionals present.
let m: M = { a: true, o: false, x: 5 }

/// An M, its optionals absent.
let m2: M = { a: false }

/// A case holding only a field of no value, in a record of no bit: its bit area is the file's first.
let vc: W = { v: c {} }

/// A record of nvlib, as a value: its bit area is the file's first.
let f: nvlib.F = { w: 10 }

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/nv", namespace: "nv::nv", mode: data }
`

// bdNeverLibSrc is the package of bdNever whose record nv's reader reads as another package's.
const bdNeverLibSrc = `/// A record of another package.
package nvlib

/// A number and a field of no value.
record F {
  /// A number.
  w: Int
  /// Never there.
  n: Never?
}

emit cpp { out: "@out/cpp/nvlib", namespace: "nv::nvlib", mode: baked }
`

// bdNeverCases name the directed hostile files each value's set must hold: a bit past a bit area set, a Never? field's presence bit set.
var bdNeverCases = []string{": bitSet.flipArea", ": neverPresent.flipArea"}

// BINARY.md §4.5, §6.3; CODEGEN.md §4.4, §7.2; DECISIONS 690: a data reader of a record with an optional Never field is generated and builds with each compiler at C++17 with -Werror, whatever else its bit area holds, and still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set (`bitSet`) and one with a Never? field's presence bit set (`neverPresent`), m has a file of each tie of that order (bdNeverOrderFiles), and the driver gives binwire.Verdict's verdict on each good, hostile and mutant file, byte for byte, binwire accepting no file but the good ones and its mutants.
func TestBinDriverNeverArea(t *testing.T) {
	t.Parallel()
	b := bdProjectOf(t, bdNever)
	bins, dir := bdBinaries(t, bdNever, nil)
	files := bdFiles(t, b, bdNever.pkg, bdNever.values, bdMutants)
	files = append(files, bdNeverOrderFiles(t, b)...)
	bdCompare(t, bdRun(t, bins, dir, files), files)
	accepted := 0
	for _, f := range files {
		if f.want.OK && !strings.Contains(f.name, bdMutantMark) {
			accepted++
		}
	}
	if accepted != len(bdNever.values) {
		t.Errorf("%d good and directed files accepted, want the %d good ones alone", accepted, len(bdNever.values))
	}
	for _, v := range bdNever.values {
		for _, c := range bdNeverCases {
			if !slices.ContainsFunc(files, func(f bdFile) bool { return f.value == v && strings.Contains(f.name, c) }) {
				t.Errorf("%s: the hostile set holds no file%s", v, c)
			}
		}
	}
}

// bdNeverOrderFiles are m's files of two faults each (DECISIONS 690: bitSet, absentBit, neverPresent, before any field), each refused by binwire with the first. m's row starts after its head and its row end (BINARY.md §5.2): its bit area (a 0, n 1, o 2 and 3, x 4, n2 5; 0x15 as built), set to area, then x's varint, left without its last byte when cut.
func bdNeverOrderFiles(t *testing.T, b *brProject) []bdFile {
	t.Helper()
	p, v := b.value(t, bdNever.pkg, bdNeverOrderValue)
	good := b.bins[bdNeverOrderValue]
	area := int(binary.LittleEndian.Uint32(good[bdHeadSizeAt:])) + bdRowEndBytes
	var out []bdFile
	for _, o := range bdNeverOrder {
		f := slices.Clone(good)
		f[area] = o.area
		if o.cut {
			f[area+1] = bdVarintMore
		}
		f = bindiff.Reseal(f)
		var r *binwire.RefusalError
		if _, err := binwire.Verdict(p, v, f, binwire.Reader{}); !errors.As(err, &r) || r.Variant != o.want {
			t.Errorf("m: %s: binwire gives %v, want %s", o.name, err, o.want)
		}
		out = append(out, bdFile{bdNeverOrderValue + ": " + o.name, bdNeverOrderValue, f, bdWant(t, p, v, f, brHeld(b.pkgs, p, nil))})
	}
	return out
}

// bdNeverOrder are the two faults of each of bdNeverOrderFiles: a bit past the area and n's bit, o absent with its value bit and n's bit, n's bit and x's varint cut.
var bdNeverOrder = []struct {
	name string
	area byte
	cut  bool
	want string
}{
	{"bitSet before neverPresent", 0x97, false, "bitSet"},
	{"absentBit before neverPresent", 0x1b, false, "absentBit"},
	{"neverPresent before a field's truncated", 0x17, true, "neverPresent"},
}

const (
	bdNeverOrderValue = "m"
	bdHeadSizeAt      = 16
	bdRowEndBytes     = 4
	bdVarintMore      = 0x80
	bdMutantMark      = ": mutant "
)
