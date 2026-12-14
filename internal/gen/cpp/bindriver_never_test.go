package cppgen_test

import (
	"strings"
	"testing"
)

// bdNever is a project of records with an optional Never field, which no byte of a file holds and no member stores (CODEGEN.md §4.4, §7.2), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, in a nested record, a list's element, a case, a keyed list's row, and a record of another package this package's reader reads. It is driven over its good and directed hostile files only: a mutant may set such a presence bit, on which binwire gives no verdict (owed 113).
var bdNever = bdProject{name: "nv", sources: map[string]string{"nv/nv.canon": bdNeverSrc, "nvlib/nvlib.canon": bdNeverLibSrc}, pkg: "nv", values: []string{"r", "o", "p", "h", "ks"}}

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

// bdNeverAreaCase names the directed hostile files with a bit past a bit area set.
const bdNeverAreaCase = ": bitSet.flipArea"

// BINARY.md §4.5, §6.3; CODEGEN.md §4.4, §7.2: a data reader of a record with an optional Never field is generated and builds with each compiler at C++17 with -Werror, whatever else its bit area holds, and still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set, and the driver gives binwire.Verdict's verdict on each good and hostile file, byte for byte.
func TestBinDriverNeverArea(t *testing.T) {
	t.Parallel()
	b := bdProjectOf(t, bdNever)
	bins, dir := bdBinaries(t, bdNever, nil)
	files := bdFiles(t, b, bdNever.pkg, bdNever.values, 0)
	accepted, _ := bdCompare(t, bdRun(t, bins, dir, files), files)
	if accepted != len(bdNever.values) {
		t.Errorf("%d files accepted, want the %d good ones alone", accepted, len(bdNever.values))
	}
	for _, v := range bdNever.values {
		found := false
		for _, f := range files {
			found = found || f.value == v && strings.Contains(f.name, bdNeverAreaCase)
		}
		if !found {
			t.Errorf("%s: the hostile set holds no file with a bit past a bit area set", v)
		}
	}
}
