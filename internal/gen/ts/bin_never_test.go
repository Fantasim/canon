package tsgen_test

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// neverSources are records with an optional Never field, which no byte of a file holds and no property stores (CODEGEN.md §4.4), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, in a nested record, a list's element, a case, a keyed list's row, and a record of another package. They are driven over their good and directed hostile files only: a mutant may set such a presence bit, on which binwire gives no verdict (owed 113).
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

// neverAreaCase names the directed hostile files with a bit past a bit area set.
const neverAreaCase = ".bitSet.flipArea"

// TestBinDriverNeverArea is BINARY.md §4.5, §6.3 and CODEGEN.md §4.4 through the driver: a data module of records with an optional Never field, whatever else their bit area holds, compiles, and its reader still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set, and the driver gives binwire.Verdict's verdict in TypeScript mode on each good and hostile file, byte for byte.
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
	var files []driverFile
	for _, v := range s.values(t) {
		files = append(files, driverFile{v.Name + ".good", v, s.files[v.Name]})
		cases, err := bindiff.Hostile(s.files[v.Name], s.p, v, nil)
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		for _, c := range cases {
			files = append(files, driverFile{v.Name + "." + c.Name, v, c.File})
		}
		if !slices.ContainsFunc(files, func(f driverFile) bool { return f.v == v && strings.HasSuffix(f.name, neverAreaCase) }) {
			t.Errorf("%s: the hostile set holds no file with a bit past a bit area set", v.Name)
		}
	}
	reqs, want := s.write(t, files)
	got, err := s.drive(reqs)
	if err != nil {
		t.Fatalf("%s: %v", s.p.Name, err)
	}
	s.report(t, files, disagreements(t, got, want))
	accepted := 0
	for _, r := range want {
		if r.OK {
			accepted++
		}
	}
	if values := len(s.values(t)); accepted != values {
		t.Errorf("%d files accepted, want the %d good ones alone", accepted, values)
	}
}
