package cppgen_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// sameNamesOwner is a data-mode package named %[1]s whose record Box and variant Mark are named as every other owner's and laid out otherwise: %[2]s is Box's own field, %[3]s the fields of Mark's case spot.
const sameNamesOwner = `/// Boxes and marks.
package %[1]s

/// A box.
record Box {
%[2]s}

/// A mark.
variant Mark {
  /// A spot.
  spot {
%[3]s  }
  /// Nothing.
  blank
}

emit cpp { out: "@out/cpp/%[1]s", namespace: "sn::%[1]s", mode: data }
`

// sameNamesReader is package r, in data mode, with a Box and a Mark of its own, a table and a keyed list of each owner's boxes, and a value holding a mark of each.
const sameNamesReader = `/// Reads boxes of every owner.
package r

import p
import q

/// A box.
record Box {
  /// Its label.
  label: String?
}

/// A mark.
variant Mark {
  /// A spot.
  spot {
    /// Whether it is live.
    live: Bool?
  }
}

/// Every mark.
record Marks {
  /// p's.
  p: p.Mark
  /// q's.
  q: q.Mark
  /// r's.
  r: Mark
}

/// r's boxes.
let mine: table Box = { one { label: "a" } }
/// More of them.
let more: table Box = { two {} }
/// p's boxes.
let ps: table p.Box = { one { hot: true, f: 1.5 } }
/// q's boxes, by number.
let qs: [q.Box] keyed by n = [{ n: 1, m: 2 }, { n: 2 }]
/// The marks.
let marks: Marks = { p: spot { a: 1 }, q: spot { b: "x", c: true }, r: spot {} }

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/r", namespace: "sn::r", mode: data }
`

// sameNamesValues are r's values and their classes.
var sameNamesValues = []brClass{{"mine", "sn::r::Mine"}, {"more", "sn::r::More"}, {"ps", "sn::r::Ps"}, {"qs", "sn::r::Qs"}, {"marks", "sn::r::Marks"}}

// CODEGEN.md §2.8, §7.6, §7.9, BINARY.md §7 (CPP-BINREAD round 5): a data emit reading classes of three packages named alike, its own among them, as rows and inside a class, declares one read state and one row bound for each, its package in the name of another's, and one row bound for a record two of its tables hold; it compiles and gives binwire.Verdict's verdict on every directed hostile file of each value.
func TestBinReadSameNames(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, map[string]string{
		"p/p.canon": fmt.Sprintf(sameNamesOwner, "p", "  /// Hot.\n  hot: Bool?\n  /// Wide.\n  f: Float\n", "    /// One.\n    a: Int?\n"),
		"q/q.canon": fmt.Sprintf(sameNamesOwner, "q", "  /// Its number.\n  n: Int\n  /// Another.\n  m: Int?\n", "    /// Some.\n    b: String\n    /// Maybe.\n    c: Bool?\n"),
		"r/r.canon": sameNamesReader,
	})
	for _, name := range []string{"kBoxMinRow", "kP_BoxMinRow", "kQ_BoxMinRow"} {
		if got := strings.Count(string(b.cpp["r/r.gen.h"]), " "+name+" = "); got != 1 {
			t.Errorf("%s is defined %d times, want once", name, got)
		}
	}
	var files []brFile
	var want []bindiff.Result
	var names []string
	for _, c := range sameNamesValues {
		p, v := b.value(t, "r", c.value)
		cases, err := bindiff.Hostile(b.bins[c.value], p, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range append([]bindiff.Case{{Name: "good", File: b.bins[c.value]}}, cases...) {
			if h.Mode == binwire.Strict {
				files, names = append(files, brFile{c.value, h.File}), append(names, c.value+": "+h.Name)
				want = append(want, brWant(t, p, v, h.File, h.Held))
			}
		}
	}
	driver := brShowDriver([]string{"r/r.gen.h"}, "template <class V>\nbool Found(const V&) { return true; }\n", sameNamesValues)
	brCompare(t, brRun(t, b, driver, brSanitize, files), want, names)
}
