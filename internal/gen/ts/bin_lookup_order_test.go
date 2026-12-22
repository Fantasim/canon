package tsgen_test

import (
	"path"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const lookupOrderOwner = `/// Lookup domains, baked.
package b

/// A badge.
record Badge {
  /// Its code.
  code: UInt16 @stable
}

/// Badges whose codes do not follow their entry order.
let badges: stable table Badge = {
  veteran { code: 2 }
  founder { code: 1 }
}

/// A kind, its members out of name order.
enum Kind { zeta, alpha }

/// A holder of lookups over a coded table and an enum.
record Holder {
  /// Its base.
  base: Int
  /// A bonus per badge.
  export fn perBadge(self, x: ref badges) -> Int { return self.base }
  /// A bonus per kind.
  export fn perKind(self, k: Kind) -> Int { return self.base }
}

emit ts { out: "@features/b/b.ts" }
`

const lookupOrderReader = `/// A holder, in data mode.
package a

import b { Holder }

/// A place.
record Place {
  /// Its holder.
  holder: Holder
}

/// The place.
let place: Place = { holder: { base: 3 } }

emit json { out: "@features/a/data/" }
emit bin { out: "@features/a/data/" }
emit ts { out: "@features/a/a.ts", mode: data }
`

// lookupOrder is a lookup a case's value holds, by its path, and the keys its object must have, in order.
type lookupOrder struct {
	name, value string
	path, keys  []string
}

// CODEGEN.md §8.3 and §5.10 (TS-BINDRIVERS' review, ruled): a lookup object a data-mode row holds is keyed in its domain's order, as baked writes it, whatever order the file stores its cells in (BINARY.md §4.12: a ref domain's keys in increasing key order): ref_lookup_data's band.bonus over tiers { low, high } is ["low", "high"], not the file's ["high", "low"]; a coded table's domain is in entry order, not code order; an enum's in member order. deepEqual ignores key order, so Object.keys is compared.
func TestBinaryLookupOrder(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	cases := &binCases{}
	loaded, err := golden.Load("testdata/ts/ref_lookup_data.txtar", golden.Expected(generatedTS))
	if err != nil {
		t.Fatal(err)
	}
	worlds := []struct {
		dir   string
		files []txtar.File
		want  []lookupOrder
	}{
		{"ref_lookup_data", loaded[0].Archive.Files, []lookupOrder{
			{"a ref domain", "zone", []string{"band", "bonus"}, []string{"low", "high"}},
			{"a ref domain then a Bool's", "zone", []string{"band", "gated"}, []string{"low", "high"}},
		}},
		{"lookup_order", []txtar.File{{Name: "b/b.canon", Data: []byte(lookupOrderOwner)}, {Name: "a/a.canon", Data: []byte(lookupOrderReader)}}, []lookupOrder{
			{"a coded domain", "place", []string{"holder", "perBadge"}, []string{"veteran", "founder"}},
			{"an enum domain", "place", []string{"holder", "perKind"}, []string{"zeta", "alpha"}},
		}},
	}
	for _, wc := range worlds {
		w := buildWorld(t, wc.files)
		dir := filepath.Join(src, wc.dir)
		cases.modules = append(cases.modules, writeOutputs(t, dir, w.generate(t))...)
		p := w.pkgs[slices.IndexFunc(w.pkgs, func(p *ir.Package) bool { return p.Name == "a" })]
		files := binFiles(t, w, p)
		for _, o := range wc.want {
			c := binCase{Name: wc.dir + " " + o.name, Module: "./" + path.Join(wc.dir, "features/a/a.js"), Open: binOpenPrefix + ir.UpperCamel(o.value), Path: o.path, Keys: o.keys}
			cases.add(t, c, binRead{p: p, v: binValueOf(p, o.value), file: files[o.value], held: binHeld(w, p.Name)})
		}
	}
	binRun(t, tc, src, cases, binVectorsJS)
}
