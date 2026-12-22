package tsgen_test

import (
	"bytes"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const zeroDepthSource = `/// Empty records deep down.
package z

/// A record of no field, written in no byte.
record E {}

/// A chain whose list holds optional empty records.
record Node {
  /// The next level.
  next: Node?
  /// Optional empty records.
  l: [E?]
}

/// A chain whose lookups' cells are empty records.
record Cell {
  /// The next level.
  next: Cell?
  /// An empty record or none, by a flag.
  export fn maybe(self, b: Bool) -> E? { return if b { {} } else { none } }
  /// An empty record, by a flag.
  export fn always(self, b: Bool) -> E { return {} }
}

/// The list chain.
let tree: Node = { next: none, l: [] }

/// The lookup chain.
let cells: Cell = { next: none }

emit ts { out: "@features/z/z.ts", mode: data }
emit json { out: "@features/z/data/" }
emit bin { out: "@features/z/data/" }
`

const (
	zeroDir = "zero"
	// zeroChain is the levels the chain's records take, the innermost one at level 511: its list or lookup at 512, their elements or cells at 513.
	zeroChain = 511
	// zeroPresent is a presence bit set whose first two elements are present.
	zeroPresent = 3
)

// zeroRow is a chain of records levels deep, each with its next present but the innermost's (a one-byte bit area, its first bit next's presence), its value between that bit area and tail, the innermost one's tail inner (BINARY.md §4.5).
func zeroRow(levels int, inner, tail []byte) []byte {
	row := bytes.Repeat([]byte{1}, levels-1)
	row = append(append(row, 0), inner...)
	for range levels - 1 {
		row = append(row, tail...)
	}
	return row
}

// BINARY.md §6.3, §7 (depth), adjudicated in TS-BINREAD's review: a value written in no byte, an element or a lookup cell whose type is zero-size (ir.ZeroSize), is never refused for depth, as binwire's decoder exempts it. A present E {} in a [E?] at level 513, the cells E? and E of a lookup at level 513, are accepted, as binwire.Verdict accepts them in TypeScript mode; one level deeper, the list or the lookup itself is depth.
func TestBinaryZeroSizeDepth(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	w := buildWorld(t, []txtar.File{{Name: "z/z.canon", Data: []byte(zeroDepthSource)}})
	src := t.TempDir()
	cases := &binCases{modules: writeOutputs(t, filepath.Join(src, zeroDir), w.generate(t))}
	p := w.pkgs[slices.IndexFunc(w.pkgs, func(p *ir.Package) bool { return p.Name == "z" })]
	module := "./" + path.Join(zeroDir, "features/z/z.js")
	rows := []struct {
		name, value string
		row         []byte
		want        string
	}{
		{"a present E at level 513", "tree", zeroRow(zeroChain, []byte{1, 1}, []byte{0}), ""},
		{"a list at level 513", "tree", zeroRow(zeroChain+1, []byte{1, 1}, []byte{0}), "depth"},
		{"lookup cells E? and E at level 513", "cells", zeroRow(zeroChain, []byte{zeroPresent}, []byte{0}), ""},
		{"a lookup at level 513", "cells", zeroRow(zeroChain+1, []byte{zeroPresent}, []byte{0}), "depth"},
	}
	for _, r := range rows {
		v := binValueOf(p, r.value)
		read := binRead{p: p, v: v, file: binValueFile(v.Schema, r.row)}
		if r.want != "" {
			binPin(t, r.name, read, r.want)
		} else if _, err := binwire.Verdict(p, v, read.file, binwire.Reader{Label: v.Name + types.BinaryDataExt, Mode: binwire.TypeScript}); err != nil {
			t.Errorf("%s: %v, want accepted", r.name, err)
		}
		cases.add(t, binCase{Name: r.name, Module: module, Open: binOpenPrefix + ir.UpperCamel(r.value)}, read)
	}
	binRun(t, tc, src, cases, binVectorsJS)
}
