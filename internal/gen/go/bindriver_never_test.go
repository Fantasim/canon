package gogen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdNeverSources are records with an optional Never field, which no byte of a file holds and no getter reads (CODEGEN.md §4.4), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, among Bools, in a nested record, a list's element, a case, a keyed list's row, and a record of another package this package's reader reads; a case and that record are values too, so their bit areas get directed files of their own.
var bdNeverSources = map[string]string{"nv/nv.canon": bdNeverSrc, "nvlib/nvlib.canon": bdNeverLibSrc}

// bdNeverSrc is the data package of bdNeverSources.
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

emit json { out: "@out/json/nv/" }
emit bin { out: "@out/bin/nv/" }
emit go { out: "@out/go/nv", package: "nv", mode: data }
`

// bdNeverLibSrc is the package of bdNeverSources whose record nv's reader reads as another package's.
const bdNeverLibSrc = `/// A record of another package.
package nvlib

/// A number and a field of no value.
record F {
  /// A number.
  w: Int
  /// Never there.
  n: Never?
}

emit go { out: "@out/go/nvlib", package: "nvlib" }
`

// BINARY.md §4.5, §6.3; CODEGEN.md §4.4; DECISIONS 690: a reader of a record whose bit area holds an optional Never field's presence bit, with or without a bit a field reads, compiles and vets, and still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set (`bitSet`) and one with a Never? field's presence bit set (`neverPresent`), m has a file of each tie of that order (bdNeverOrderFiles), and the driver refuses each of those files as binwire.Verdict does, its good file accepted as binwire accepts it. TestBinDriverVerdicts drives the same project over its mutants too.
func TestBinDriverNeverArea(t *testing.T) {
	t.Parallel()
	b := bdBuild(t, bdProjectNamed(t, bdNeverProject))
	x := bdDifferential(t, b, bdNeverProject)
	for _, v := range bdEmitted(b.d.pkgs[bdNeverProject]) {
		bv := bdValue(t, b.d, bdNeverProject, v.Name)
		cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		files := []diffFile{{v.Name, "as built", bv.file}}
		for _, prefix := range bdNeverCases {
			named := bdCasesNamed(v.Name, cases, prefix)
			if len(named) == 0 {
				t.Errorf("%s: the hostile set holds no file %s", v.Name, prefix)
			}
			files = append(files, named...)
		}
		if v.Name == bdNeverOrderValue {
			files = append(files, bdNeverOrderFiles(t, bv)...)
		}
		if n := x.compare(t, files); n != 1 {
			t.Errorf("%s: %d of %d files accepted, want the good one alone", v.Name, n, len(files))
		}
	}
}

// bdCasesNamed are the cases of value's hostile set whose name starts with prefix.
func bdCasesNamed(value string, cases []bindiff.Case, prefix string) []diffFile {
	var out []diffFile
	for _, c := range cases {
		if strings.HasPrefix(c.Name, prefix) {
			out = append(out, diffFile{value, c.Name, c.File})
		}
	}
	return out
}

// bdNeverOrderFiles are m's files of two faults each (DECISIONS 690: bitSet, absentBit, neverPresent, before any field), each refused by binwire with the first: its bit area (a 0, n 1, o 2 and 3, x 4, n2 5; 0x15 as built) set to area and, when cut, x's varint left without its last byte.
func bdNeverOrderFiles(t *testing.T, bv binValue) []diffFile {
	t.Helper()
	area, x := bv.itemAt(t, "m: bit area of 6"), bv.itemAt(t, "m.x")
	var out []diffFile
	for _, o := range bdNeverOrder {
		edits := []edit{setByte(area, o.area)}
		if o.cut {
			edits = append(edits, setByte(x, bdVarintMore))
		}
		f := sealed(bv.file, edits...)
		if _, got := bv.verdict(t, f); got != o.want {
			t.Errorf("m: %s: binwire gives %q, want %q", o.name, got, o.want)
		}
		out = append(out, diffFile{bv.v.Name, o.name, f})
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
	bdNeverProject    = "nv"
	bdNeverOrderValue = "m"
	bdVarintMore      = 0x80
)

// bdNeverCases name the directed hostile files TestBinDriverNeverArea drives: a bit past a bit area set, a Never? field's presence bit set.
var bdNeverCases = []string{"bitSet.flipArea", "neverPresent.flipArea"}
