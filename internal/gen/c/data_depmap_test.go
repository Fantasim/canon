package cgen_test

import (
	"fmt"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
)

// depMaps is a package of dependent maps: of numbers, of records, and one a recursive type's cycle goes through.
const depMaps = `/// D.
package depmaps

/// The kinds.
enum Kind { num, text }

/// A side.
record Side {
  /// Its kind.
  kind: Kind
}

/// The sides.
let sides: table Side = { a { kind: num }, b { kind: text } }

/// A recursive record.
record Node {
  /// Its number.
  n: Int(1..=99)
  /// Those below it.
  by: {s in sides: Node} = {}
}

/// A record of dependent maps.
record Holder {
  /// Numbers.
  ints: {s in sides: Int(1..=9)}
  /// Records.
  nodes: {s in sides: Node}
  /// Maybe a number.
  may: {s in sides: Int?}
}

/// The holders.
let holders: table Holder = {
  h {
    ints: { a: 1, b: 2 }
    nodes: { b: { n: 1, by: { a: { n: 2, by: { b: { n: 3 } } }, b: { n: 4 } } }, a: { n: 5 } }
    may: { a: none, b: 7 }
  }
  none_ { ints: {}, nodes: {}, may: {} }
}

emit c { out: "@out/c/depmaps", mode: baked }
emit bin { out: "@out/bin/depmaps" }
`

// CODEGEN.md §8a.6 CS-14, §8a.12 CBR-04, CBR-08 (ADR-0031 §4.4): stage E refuses a dependent map in a data emit (E8019 DependentOutsideField, §5.6), so its reader is written here from the baked emit's IR: it reads one as the map its file holds, a recursive type's cycle through one too, and judges each damaged file as binwire does.
func TestCBinReadDepMap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeInto(t, dir, map[string][]byte{"project.canon": []byte(fmt.Sprintf(oneProject, "depmaps")), "depmaps/depmaps.canon": []byte(depMaps)})
	b := built(t, dir)
	p := b.pkg(t, "depmaps")
	cEmit(p).Mode = ir.ModeData
	files, err := cgen.Generate(p, cEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b.c["depmaps/"+f.Path] = f.Content
	}
	text, sources := b.driver(t, []string{"depmaps"})
	prog := cProgram{t.TempDir(), sanitized, text, sources}.linked(t)
	good := b.good(t, "depmaps")
	b.judged(t, prog, append(good, hostile(t, good, mutants)...))
}
