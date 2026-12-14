package gogen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdNeverSources are records with an optional Never field, which no byte of a file holds and no getter reads (CODEGEN.md §4.4), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, in a nested record, a list's element, a case, a keyed list's row, and a record of another package this package's reader reads.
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

// BINARY.md §4.5, §6.3; CODEGEN.md §4.4: a reader of a record whose bit area holds an optional Never field's presence bit and no bit a field reads compiles and vets, and still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set, and the driver refuses each of those files (`bitSet`) as binwire.Verdict does, its good file accepted as binwire accepts it. TestBinDriverVerdicts drives the same project over its mutants too.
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
		for _, c := range cases {
			if strings.HasPrefix(c.Name, bdNeverAreaCase) {
				files = append(files, diffFile{v.Name, c.Name, c.File})
			}
		}
		if len(files) == 1 {
			t.Errorf("%s: the hostile set holds no file with a bit past a bit area set", v.Name)
		}
		if n := x.compare(t, files); n != 1 {
			t.Errorf("%s: %d of %d files accepted, want the good one alone", v.Name, n, len(files))
		}
	}
}

const (
	bdNeverProject  = "nv"
	bdNeverAreaCase = "bitSet.flipArea"
	bdOwed113       = "owed 113: a set presence bit of an optional Never field, which binwire gives no verdict on (ErrNoForm) and no refusal variant names yet"
)
