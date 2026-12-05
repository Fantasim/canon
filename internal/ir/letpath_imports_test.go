package ir_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
)

const (
	lpImportLibFile = "lpil/lpil.canon"
	lpImportLib     = `/// A baked owner of a let path.
package lpil

/// A row.
record Q {
  /// A number.
  w: Int
}

/// The collections.
record Bag {
  /// Rows.
  rows: table Q
}

/// The holder.
let h: Bag = Bag { rows: { x { w: 1 } } }

emit ts { out: "@features/lpil/lpil.ts", mode: baked }
`
	lpImportAppFile = "lpia/lpia.canon"
	lpImportApp     = `/// A data emit reaching lpil through a let path only.
package lpia

import lpil

/// A row.
record Row {
  /// A let-path table field ref.
  t: ref lpil.h.rows
}

emit ts { out: "@features/lpia/lpia.ts", mode: data }
`
	lpImportAppPkg = "lpia"

	lpReachBaseFile = "lprb/lprb.canon"
	lpReachBase     = `/// The field's package, with no emit.
package lprb

/// A kind.
enum K { x, y }

/// A row.
record Q {
  /// A number.
  w: Int
}

/// The collections.
record Bag%[1]s {
  /// Rows.
  rows: table Q
}

%[2]s/// The holder.
record Holder {
  /// Its kind.
  k: K
  /// Its bag.
  bag: %[3]s
}
`
	lpReachLibFile = "lprl/lprl.canon"
	lpReachLib     = `/// The let's package, with no emit.
package lprl

import lprb

/// The holder.
let h: lprb.Holder = lprb.Holder { k: x, bag: { rows: { x { w: 1 } } } }
`
	lpReachAppFile = "lpra/lpra.canon"
	lpReachApp     = `/// A go and a ts emit holding a let-path key.
package lpra

import lprl

/// A row.
record Row {
  /// A let-path table field ref.
  t: ref lprl.h.bag.rows
}

emit go { out: "@features/lpra/go", package: "lpra", mode: types }
emit ts { out: "@features/lpra/lpra.ts", mode: types }
`
	lpReachAppPkg  = "lpra"
	lpReachRecord  = "lprb.Bag"
	lpReachPkg     = "lprb"
	lpReachGoT     = "go"
	lpReachBag     = "Bag"
	lpReachFnDecl  = "/// The bag, through a type function that is no match.\ntype PB(k: K) = Bag\n\n"
	lpReachAlDecl  = "/// The bag, through an alias.\ntype BagA = Bag\n\n"
	lpReachApplied = "(k: K)"
)

// lpReachSteps are the ways the let path reaches the field's record: plainly, through a type function that is no match, an alias and an applied record (TYPES.md §10.2, §11.4): Bag's parameters, a declaration, the step's type.
var lpReachSteps = []struct{ name, params, decl, step string }{
	{"plain", "", "", lpReachBag},
	{"type function", "", lpReachFnDecl, "PB(k)"},
	{"alias", "", lpReachAlDecl, "BagA"},
	{"applied record", lpReachApplied, "", "Bag(k)"},
}

// noEmitText is the noEmit finding the registry writes for the field's record on an emit of target.
func noEmitText(target string) string {
	bag := diag.NewBag(&source.FileSet{}, lpReachAppPkg)
	diag.E8004.AtNoEmit(source.Span{}, lpReachRecord, lpReachPkg, target).Report(bag)
	return bag.Findings()[0].Message
}

// TestLetPathFieldPkgReachesGoOnly is CODEGEN.md §2.8 (a ref through a let path reaches no package by its target; a go emit alone reaches, for one into a table field, the package declaring the field's record, read through an alias, an applied record or a type function's expansion) with §4.2 and §5.8: a package whose go and ts emits hold such a key, the let's package and the field's having no emit, gets exactly one refusal, E8004 noEmit naming the field's record on its go emit; neither emit is refused for the let's package, nor its ts emit for the field's.
func TestLetPathFieldPkgReachesGoOnly(t *testing.T) {
	want := []string{noEmitText(lpReachGoT)}
	for _, st := range lpReachSteps {
		t.Run(st.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, lpReachBaseFile, []byte(fmt.Sprintf(lpReachBase, st.params, st.decl, st.step)))
			w.add(t, lpReachLibFile, []byte(lpReachLib))
			w.add(t, lpReachAppFile, []byte(lpReachApp))
			w.build(t, lpReachAppPkg)
			var got []string
			for _, f := range w.bags[lpReachAppPkg].Findings() {
				if f.Code == diag.E8004.Def().Code {
					got = append(got, f.Message)
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("refusals %q, want %q\n%s", got, want, w.findings(t))
			}
		})
	}
}

// TestTSImportsSkipLetPathRefs is CODEGEN.md §5.8 (a ref through a let path is a key only wherever it is held: it has no id enum, its key has its key type, a string for a table field) and §2.8 (a TypeScript file imports only the packages it names): a ts emit whose only reach into another package is a let-path ref imports nothing, as gen/ts's isTableRef reads it; the plan's tsTableRef took it for a table ref and listed the import.
func TestTSImportsSkipLetPathRefs(t *testing.T) {
	w := newWorld(t)
	w.add(t, lpImportLibFile, []byte(lpImportLib))
	w.add(t, lpImportAppFile, []byte(lpImportApp))
	for _, p := range w.build(t) {
		if p.Name != lpImportAppPkg {
			continue
		}
		for _, e := range p.Emits {
			if got := ir.TSImports(p, e); e.Target == ir.TargetTS && len(got) != 0 {
				t.Errorf("%s imports %v, want nothing", p.Name, got)
			}
		}
		return
	}
	t.Fatalf("no package %s built", lpImportAppPkg)
}
