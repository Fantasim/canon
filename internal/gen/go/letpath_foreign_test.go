package gogen_test

import (
	"io/fs"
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
	letPathDataCbin   = "rows.cbin"
	letPathDataMain   = "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n\t\"example.com/gen/app\"\n)\n\nfunc main() {\n\trows, err := app.LoadRows(os.Args[1])\n\tif err != nil {\n\t\tfmt.Println(err)\n\t\treturn\n\t}\n\tr, _ := rows.Find(\"r\")\n\tq, _ := rows.Find(\"q\")\n\to, ok := r.OID()\n\t_, qok := q.OID()\n\tfmt.Println(rows.Len(), r.TID(), o, ok, qok)\n}\n"
	letPathDataWant   = "2 x y true false\n"
)

// letPathFind is the path of the file named name under dir, the only one.
func letPathFind(t *testing.T, dir, name string) string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == name {
			found = append(found, p)
		}
		return err
	})
	if err != nil || len(found) != 1 {
		t.Fatalf("%s under %s: %v, %v", name, dir, found, err)
	}
	return found[0]
}

// CODEGEN.md §5.8; DECISIONS 315, 481, 567 (TYPES.md §10.2): a data-mode emit holds a ref through another package's let path, a table field, as its key; its generated Go equals the golden and compiles, and its value's rows.cbin is read through the generated reader (owed 68).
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
	letPathWrite(t, filepath.Join(gen, letPathRun, letPathMain), []byte(letPathDataMain))
	cbin := letPathFind(t, gen, letPathDataCbin)
	if got := run(t, gen, exec.Command("go", "run", "./"+letPathRun, cbin)); string(got) != letPathDataWant {
		t.Errorf("rows.cbin read by the generated reader prints %q, want %q", got, letPathDataWant)
	}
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
