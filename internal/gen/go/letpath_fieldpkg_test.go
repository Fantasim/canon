package gogen_test

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	lpfBaseFile = "base/base.canon"
	lpfMidFile  = "mid/mid.canon"
	lpfApp      = `/// App.
package app

import lib

/// A row.
record Row {
  /// A let-path table field ref.
  t: ref lib.h.bag.rows
}

/// Rows.
let rows: table Row = { r { t: x } }

emit json { out: "@gen/json" }
emit bin { out: "@gen/json" }
emit go { out: "@gen/app", package: "app", mode: data }
`
	lpfQ = `/// A row.
record Q {
  /// A number.
  w: Int
}
`
	lpfBag = `/// The collections.
record Bag {
  /// Rows.
  rows: table %s
}

/// The holder.
record Holder {
  /// Its bag.
  bag: Bag
}
`
	lpfStepBase = `/// A kind.
enum K { x, y }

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
	lpfFnDecl    = "/// The bag, through a type function that is no match.\ntype PB(k: K) = Bag\n\n"
	lpfAliasDecl = "/// The bag, through an alias.\ntype BagA = Bag\n\n"
	lpfAppliedP  = "(k: K)"
	lpfFnStep    = "PB(k)"
	lpfAliasStep = "BagA"
	lpfApplStep  = "Bag(k)"
	lpfStepLet   = "/// The holder.\nlet h: base.Holder = base.Holder { k: x, bag: { rows: { x { w: 1 } } } }\n"
	lpfBaseHead  = "/// Base.\npackage base\n\n"
	lpfBaseEmit  = "\nemit go { out: \"@gen/base\", package: \"base\", mode: types }\n"
	lpfLibHead   = "/// Lib.\npackage lib\n\nimport %s\n\n"
	lpfLibEmit   = "\nemit go { out: \"@gen/lib\", package: \"lib\" }\n"
	lpfLet       = "/// The holder.\nlet h: %[1]sHolder = %[1]sHolder { bag: %[1]sBag { rows: { x { w: 1 } } } }\n"
	lpfMid       = "/// Mid.\npackage mid\n\nimport base\n\n"
	lpfMidEmit   = "\nemit go { out: \"@gen/mid\", package: \"mid\", mode: types }\n"
	lpfAppGen    = "app/app.gen.go"
	lpfKeyField  = "t_id    %s.QID"
	lpfBasePkg   = "base"
	lpfLibPkg    = "lib"
	lpfMidPkg    = "mid"
	lpfRow       = "Q"
	lpfDot       = "."
	lpfNL        = "\n"
)

// lpfCase is one placement of the let, the record declaring the table field and the row record across packages.
type lpfCase struct {
	name, pkg string // pkg declares the field, hence its id type
	files     map[string]string
}

// lpfCases are the three placements, the field's record beside the row record away from the let, beside the let away from the row record, and all three apart, then a step to the field's record through a type function that is no match, an alias and an applied record (TYPES.md §10.2, §11.4).
func lpfCases() []lpfCase {
	baseQ := lpfBaseHead + lpfQ + lpfBaseEmit
	qIn := lpfBasePkg + lpfDot + lpfRow
	return []lpfCase{
		{"field and row in base, let in lib", lpfBasePkg, map[string]string{
			lpfBaseFile:    lpfBaseHead + lpfQ + lpfNL + fmt.Sprintf(lpfBag, lpfRow) + lpfBaseEmit,
			letPathLibFile: fmt.Sprintf(lpfLibHead, lpfBasePkg) + fmt.Sprintf(lpfLet, lpfBasePkg+lpfDot) + lpfLibEmit,
		}},
		{"row in base, field and let in lib", lpfLibPkg, map[string]string{
			lpfBaseFile:    baseQ,
			letPathLibFile: fmt.Sprintf(lpfLibHead, lpfBasePkg) + fmt.Sprintf(lpfBag, qIn) + lpfNL + fmt.Sprintf(lpfLet, "") + lpfLibEmit,
		}},
		{"row in base, field in mid, let in lib", lpfMidPkg, map[string]string{
			lpfBaseFile:    baseQ,
			lpfMidFile:     lpfMid + fmt.Sprintf(lpfBag, qIn) + lpfMidEmit,
			letPathLibFile: fmt.Sprintf(lpfLibHead, lpfMidPkg) + fmt.Sprintf(lpfLet, lpfMidPkg+lpfDot) + lpfLibEmit,
		}},
		lpfStepCase("a type function step, field in base, let in lib", "", lpfFnDecl, lpfFnStep),
		lpfStepCase("an alias step, field in base, let in lib", "", lpfAliasDecl, lpfAliasStep),
		lpfStepCase("an applied record step, field in base, let in lib", lpfAppliedP, "", lpfApplStep),
	}
}

// lpfStepCase is a case whose path step to Bag, base's, is the step given: Bag's parameters, a declaration the step names, the step's type.
func lpfStepCase(name, params, decl, step string) lpfCase {
	return lpfCase{name, lpfBasePkg, map[string]string{
		lpfBaseFile:    lpfBaseHead + lpfQ + lpfNL + fmt.Sprintf(lpfStepBase, params, decl, step) + lpfBaseEmit,
		letPathLibFile: fmt.Sprintf(lpfLibHead, lpfBasePkg) + lpfStepLet + lpfLibEmit,
	}}
}

// CODEGEN.md §4.2 (a table field's `<id type>` is the package's declaring the field) and §5.8 (a ref through a let path has that key type): a data emit holding `ref lib.h.bag.rows` names the id type of the package declaring Bag, wherever the let and the row record are and however the path reaches Bag (a type function's expansion, an alias, an applied record), and compiles with no unused import (it named `lib.QID` from the let's package: undefined when Bag is base's, and stage E left base out of its imports).
func TestLetPathKeyPackage(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	for _, c := range lpfCases() {
		t.Run(c.name, func(t *testing.T) {
			files := map[string][]byte{letPathShapeConfig: []byte(letPathShapeProject), letPathAppFile: []byte(lpfApp)}
			for _, name := range slices.Sorted(maps.Keys(c.files)) {
				files[name] = []byte(c.files[name])
			}
			_, gen := letPathBuildFiles(t, files)
			src, err := os.ReadFile(filepath.Join(gen, lpfAppGen))
			if err != nil {
				t.Fatal(err)
			}
			if want := fmt.Sprintf(lpfKeyField, c.pkg); !strings.Contains(string(src), want) {
				t.Errorf("%s does not hold %q", lpfAppGen, want)
			}
			letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
			run(t, gen, exec.Command("go", "vet", "./..."))
		})
	}
}
