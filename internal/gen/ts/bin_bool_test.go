package tsgen_test

import (
	"path"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const boolByteSource = `/// Bool bytes outside a bit set.
package bb

/// A discriminant.
enum K { a, b }

/// A Bool or an Int.
type P(k: K) = match k {
  a => Bool
  b => Int
}

/// A present optional Bool and a dependent Bool, each a byte.
record Slots {
  /// Optional flags: a present one is a byte.
  flags: [Bool?]
  /// The discriminant.
  k: K
  /// A Bool by k: its tag, then a byte.
  p: P(k)
}

/// The slots.
let slots: Slots = { flags: [true], k: a, p: true }

emit ts { out: "@features/bb/bb.ts", mode: data }
emit json { out: "@features/bb/data/" }
emit bin { out: "@features/bb/data/" }
`

const (
	boolDir = "boolbyte"
	// boolBad is a Bool or presence byte neither 00 nor 01.
	boolBad = 2
)

// BINARY.md §4.1, §4.3, §6.3 (boolByte), binwire's pin "a present [Bool?] element 2": a Bool written as a byte outside a bit set, a present [Bool?] element or a dependent value's Bool arm, is 00 or 01; 02 is boolByte at that byte, with binwire.Verdict's text in TypeScript mode (a Bool is no map key, E3011). The row is flags' count 1, its presence bit set, the element 01, then k's ordinal 0, p's tag 0 and its Bool 01 (BINARY.md §4.5, §4.7, §4.11).
func TestBinaryBoolByte(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	w := buildWorld(t, []txtar.File{{Name: "bb/bb.canon", Data: []byte(boolByteSource)}})
	if all, errors := w.findings(t); errors > 0 {
		t.Fatalf("the source does not build: %v", all)
	}
	src := t.TempDir()
	cases := &binCases{modules: writeOutputs(t, filepath.Join(src, boolDir), w.generate(t))}
	p := w.pkgs[slices.IndexFunc(w.pkgs, func(p *ir.Package) bool { return p.Name == "bb" })]
	v := binValueOf(p, "slots")
	row := []byte{1, 1, 1, 0, 0, 1}
	rows := []struct {
		name string
		at   int
		want string
	}{
		{"the row as written", -1, ""},
		{"a present [Bool?] element 2", 2, "boolByte"},
		{"a dependent Bool arm 2", 5, "boolByte"},
	}
	for _, r := range rows {
		bytes := slices.Clone(row)
		if r.at >= 0 {
			bytes[r.at] = boolBad
		}
		read := binRead{p: p, v: v, file: binValueFile(v.Schema, bytes)}
		if r.want != "" {
			binPin(t, r.name, read, r.want)
		}
		cases.add(t, binCase{Name: r.name, Module: "./" + path.Join(boolDir, "features/bb/bb.js"), Open: binOpenPrefix + ir.UpperCamel(v.Name)}, read)
	}
	if cases.cases[0].Want != binOK {
		t.Fatalf("the row as written: %s", cases.cases[0].Want)
	}
	binRun(t, tc, src, cases, binVectorsJS)
}
