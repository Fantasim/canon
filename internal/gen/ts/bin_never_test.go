package tsgen_test

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// neverSources are records with an optional Never field, which no byte of a file holds and no property stores (CODEGEN.md §4.4), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, among Bools, in a nested record, a list's element, a case, a keyed list's row, and a record of another package; a case and that record are values too, so their bit areas get directed files of their own. They are driven over their good and directed hostile files and their mutants.
var neverSources = []txtar.File{{Name: "nv/nv.canon", Data: []byte(neverSrc)}, {Name: "nvlib/nvlib.canon", Data: []byte(neverLibSrc)}}

// neverSrc is the data package of neverSources.
const neverSrc = `/// Fields of no value.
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

emit ts { out: "@features/nv/nv.ts", mode: data }
emit json { out: "@features/nv/data/" }
emit bin { out: "@features/nv/data/" }
`

// neverLibSrc is the package of neverSources whose record nv's reader reads as another package's.
const neverLibSrc = `/// A record of another package.
package nvlib

/// A number and a field of no value.
record F {
  /// A number.
  w: Int
  /// Never there.
  n: Never?
}

emit ts { out: "@features/nvlib/nvlib.ts" }
`

// neverCases name the directed hostile files each value's set must hold: a bit past a bit area set, a Never? field's presence bit set.
var neverCases = []string{".bitSet.flipArea", ".neverPresent.flipArea"}

// neverMutantMark is in the name of each mutant driverSubject.corpus writes, which binwire may accept.
const neverMutantMark = ".mutant"

// TestBinDriverNeverArea is BINARY.md §4.5, §6.3, CODEGEN.md §4.4 and DECISIONS 690 through the driver: a data module of records with an optional Never field, whatever else their bit area holds, compiles, and its reader still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set (`bitSet`) and one with a Never? field's presence bit set (`neverPresent`), m has a file of each tie of that order (neverOrderFiles), and the driver gives binwire.Verdict's verdict in TypeScript mode on each good, hostile and mutant file, byte for byte, binwire accepting no file but the good ones and its mutants.
func TestBinDriverNeverArea(t *testing.T) {
	tc := tsc.Find(t)
	w := buildWorld(t, neverSources)
	if _, errs := w.findings(t); errs > 0 {
		t.Fatalf("the sources do not check: %d errors", errs)
	}
	subs, left := worldSubjects(t, tc, []namedWorld{{"nv", w}})
	if len(subs) != 1 || len(left) > 0 {
		t.Fatalf("%d drivers, left out %v: want the one of nv", len(subs), left)
	}
	s := subs[0]
	files := append(s.corpus(t), neverOrderFiles(t, s)...)
	for _, v := range s.values(t) {
		for _, c := range neverCases {
			if !slices.ContainsFunc(files, func(f driverFile) bool { return f.v == v && strings.HasSuffix(f.name, c) }) {
				t.Errorf("%s: the hostile set holds no file%s", v.Name, c)
			}
		}
	}
	reqs, want := s.write(t, files)
	got, err := s.drive(reqs)
	if err != nil {
		t.Fatalf("%s: %v", s.p.Name, err)
	}
	s.report(t, files, disagreements(t, got, want))
	accepted := 0
	for i, r := range want {
		if r.OK && !strings.Contains(files[i].name, neverMutantMark) {
			accepted++
		}
	}
	if values := len(s.values(t)); accepted != values {
		t.Errorf("%d good and directed files accepted, want the %d good ones alone", accepted, values)
	}
}

// neverOrderFiles are m's files of two faults each (DECISIONS 690: bitSet, absentBit, neverPresent, before any field), each refused by binwire with the first. m's row starts after its head and its row end (BINARY.md §5.2): its bit area (a 0, n 1, o 2 and 3, x 4, n2 5; 0x15 as built), set to area, then x's varint, left without its last byte when cut.
func neverOrderFiles(t *testing.T, s *driverSubject) []driverFile {
	t.Helper()
	i := slices.IndexFunc(s.values(t), func(v *ir.Value) bool { return v.Name == neverOrderValue })
	if i < 0 {
		t.Fatalf("no value %s", neverOrderValue)
	}
	v, good := s.values(t)[i], s.files[neverOrderValue]
	area := int(binary.LittleEndian.Uint32(good[neverHeadSizeAt:])) + neverRowEndBytes
	var out []driverFile
	for _, o := range neverOrder {
		f := slices.Clone(good)
		f[area] = o.area
		if o.cut {
			f[area+1] = neverVarintMore
		}
		f = bindiff.Reseal(f)
		var r *binwire.RefusalError
		if _, err := binwire.Verdict(s.p, v, f, binwire.Reader{Mode: binwire.TypeScript}); !errors.As(err, &r) || r.Variant != o.want {
			t.Errorf("m: %s: binwire gives %v, want %s", o.name, err, o.want)
		}
		out = append(out, driverFile{neverOrderValue + "." + o.name, v, f})
	}
	return out
}

// neverOrder are the two faults of each of neverOrderFiles: a bit past the area and n's bit, o absent with its value bit and n's bit, n's bit and x's varint cut.
var neverOrder = []struct {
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
	neverOrderValue  = "m"
	neverHeadSizeAt  = 16
	neverRowEndBytes = 4
	neverVarintMore  = 0x80
)
