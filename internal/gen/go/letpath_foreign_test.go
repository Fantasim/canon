package gogen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	letPathDataLibSrc = `/// Lib.
package lib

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
let h: Bag = Bag { rows: { x { w: 1 }, y { w: 2 } } }

emit go { out: "@gen/lib", package: "lib" }
`
	letPathDataAppSrc = `/// App.
package app

import lib { h }

/// A row.
record Row {
  /// A table row.
  t: ref h.rows
  /// An optional one.
  o: ref h.rows?
  /// A map keyed by them.
  m: {ref h.rows: Int}
}

/// Rows.
let rows: table Row = { r { t: x, o: y, m: { x: 1 } }, q { t: y, m: {} } }

emit json { out: "@gen/json" }
emit bin { out: "@gen/json" }
emit go { out: "@gen/app", package: "app", mode: data }
`
	letPathDataGolden = "app/app.gen.go"
)

// CODEGEN.md §5.8; DECISIONS 315, 481, 567 (TYPES.md §10.2): a data-mode emit holds a ref through another package's let path, a table field, as its key; its generated Go equals the golden and compiles.
func TestLetPathForeignData(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	_, gen := letPathBuildFiles(t, map[string][]byte{letPathShapeConfig: []byte(letPathShapeProject), letPathLibFile: []byte(letPathDataLibSrc), letPathAppFile: []byte(letPathDataAppSrc)})
	src, err := os.ReadFile(filepath.Join(gen, letPathDataGolden))
	if err != nil {
		t.Fatal(err)
	}
	checkGoldens(t, map[string][]byte{letPathDataGolden: src}, []string{letPathDataGolden}, letPathGolden+"/foreign")
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	run(t, gen, exec.Command("go", "vet", "./..."))
}

const (
	letPathFiniteMain = "package main\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/gen/demo\"\n)\n\nfunc main() {\n\tfmt.Println(demo.Pick(false), demo.Pick(true), demo.UseKey(1), demo.UseKey(2))\n}\n"
	letPathFiniteWant = "a b a b\n"
	letPathFiniteFns  = "/// Picks.\nexport fn pick(f: Bool) -> ref h.bag.subs {\n  return if f { b } else { a }\n}\n\n/// Uses it.\nexport fn useKey(n: Int) -> ref h.bag.subs {\n  return pick(n > 1)\n}\n"
)

// CODEGEN.md §5.8; DECISIONS 315, 481, 567 (TYPES.md §10.2): a finite fn returning a ref through a let path, called from a translated fn, returns the key as the evaluator does.
func TestLetPathFiniteFnRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	src := letPathShapeBase + letPathFiniteFns + letPathShapeEmit
	_, gen := letPathBuildFiles(t, map[string][]byte{letPathShapeConfig: []byte(letPathShapeProject), letPathShapeFile: []byte(src)})
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	letPathWrite(t, filepath.Join(gen, letPathRun, letPathMain), []byte(letPathFiniteMain))
	if got := run(t, gen, exec.Command("go", "run", "./"+letPathRun)); string(got) != letPathFiniteWant {
		t.Errorf("prints %q, want %q", got, letPathFiniteWant)
	}
}
