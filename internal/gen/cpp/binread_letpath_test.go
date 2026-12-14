package cppgen_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// letPathSrc is package lp, in data mode: a record value h whose rows, keyed by a coded ref and by a String, and whose table are named by let-path refs in h's own file, from h itself and from its rows.
const letPathSrc = `/// Refs through a let path, in the file of the let.
package lp

/// A kind.
record Kind {
  /// Its code.
  code: UInt8 @stable
}

/// The kinds.
let kinds: stable table Kind = {
  x { code: 9 }
  y { code: 4 }
}

/// A row keyed by a kind.
record CodedRow {
  /// Its key.
  kind: ref kinds
}

/// A row keyed by a name.
record NamedRow {
  /// Its key.
  name: String
}

/// Rows and refs into them.
record Hold {
  /// Rows by kind.
  coded: [CodedRow] keyed by kind
  /// Rows by name.
  named: [NamedRow] keyed by name
  /// A table.
  tbl: table NamedRow
  /// A row by kind.
  c: ref h.coded
  /// Rows by kind.
  cs: [ref h.coded]
  /// A row by name.
  n: ref h.named
  /// Counts by name.
  ns: {ref h.named: Int}
  /// An entry.
  t: ref h.tbl
}

/// The value.
let h: Hold = {
  coded: [{ kind: x }], named: [{ name: "a" }], tbl: { one { name: "o" } }
  c: x, cs: [x], n: "a", ns: { "a": 1 }, t: one
}

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/lp", namespace: "lp", mode: data }
`

// BINARY.md §6.3, CODEGEN.md §5.8, TYPES.md §10.2 (CPP-BINREAD round 5, item 6b): a ref through a let path, read in the file of the record value the path starts at, is a key and is not looked up: the file has no key column. The build's own file is accepted, its keys a coded id's, a String and a table field's; so is one whose keys name no row; a code no member holds stays `unknownValue`. Each directed hostile file gives binwire.Verdict's verdict.
func TestBinReadLetPathSelf(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, map[string]string{"lp/lp.canon": letPathSrc})
	p, v := b.value(t, "lp", "h")
	other := bvFile(t, p, v, `{"coded": [{"kind": "x"}], "named": [{"name": "a"}], "tbl": {"one": {"name": "o"}}, "c": "y", "cs": ["y"], "n": "zz", "ns": {"zz": 1}, "t": "zz"}`)
	files, names := []brFile{{"h", b.bins["h"]}, {"h", other}}, []string{"good", "keys of no row"}
	want := []bindiff.Result{brWant(t, p, v, b.bins["h"], nil), brWant(t, p, v, other, nil)}
	for i, r := range want {
		if !r.OK {
			t.Errorf("%s: binwire refuses it: %s", names[i], r.Err)
		}
	}
	cases, err := bindiff.Hostile(b.bins["h"], p, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			files, names = append(files, brFile{"h", c.File}), append(names, c.Name)
			want = append(want, brWant(t, p, v, c.File, nil))
		}
	}
	if !slices.ContainsFunc(want, func(r bindiff.Result) bool { return strings.Contains(r.Err, "unknown value") }) {
		t.Error("no file holds a code of no member")
	}
	driver := brShowDriver([]string{"lp/lp.gen.h"}, "bool Found(const lp::Hold& h) { return h.GetCsKeys().size() == 1; }\n", []brClass{{"h", "lp::Hold"}})
	brCompare(t, brRun(t, b, driver, brSanitize, files), want, names)
}
