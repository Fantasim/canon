package gogen_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	letPathLibFile = "lib/lib.canon"
	letPathAppFile = "app/app.canon"
	letPathLibSrc  = `/// Lib.
package lib

/// A sub.
record T {
  /// Its key.
  id: String
  /// A number.
  w: Int
}

/// A row.
record Q {
  /// A number.
  w: Int
}

/// The collections.
record Bag {
  /// Rows.
  rows: table Q
  /// Subs.
  subs: [T] keyed by id
}

/// The holder.
record Holder {
  /// Its bag.
  bag: Bag
}

/// The holder.
let h: Holder = Holder { bag: Bag { rows: { x { w: 1 }, y { w: 2 } }, subs: [T { id: "a", w: 1 }, T { id: "b", w: 2 }] } }

emit go { out: "@gen/lib", package: "lib" }
`
	letPathAppSrc = `/// App.
package app

import lib { h }

/// A ref.
let c: ref h.bag.subs = b
/// A row ref.
let t: ref h.bag.rows = y
/// Refs.
let l: [ref h.bag.subs] = [a, b]

/// Numbers over a table field.
let depth: {t in h.bag.rows: Int} = { x: 1, y: 2 }

/// A row.
record Row {
  /// A ref.
  s: ref h.bag.subs
  /// A row ref.
  t: ref h.bag.rows
}

/// Rows.
let rows: table Row = { r { s: a, t: x } }

emit go { out: "@gen/app", package: "app" }
`
	letPathShapeProject = "project demo {\n  canon: \"0.2\"\n  roots {\n    gen: \"gen\"\n  }\n  go_module {\n    gen: \"example.com/gen\"\n  }\n}\n"
	letPathShapeFile    = "demo/demo.canon"
	letPathShapeConfig  = "project.canon"
	letPathShapeBase    = `/// Demo.
package demo

/// A sub.
record T {
  /// Its key.
  id: String
  /// A number.
  w: Int
}

/// The collections.
record Bag {
  /// Its subs.
  subs: [T] keyed by id
}

/// The holder.
record Holder {
  /// Its bag.
  bag: Bag
}

/// The let every path starts from.
let h: Holder = Holder { bag: Bag { subs: [T { id: "a", w: 1 }, T { id: "b", w: 2 }] } }

/// A top-level table.
let top: table T2 = { p { w: 5 } }

/// A table row.
record T2 {
  /// A number.
  w: Int
}

`
	letPathShapeEmit = "\nemit go { out: \"@gen/demo\", package: \"demo\" }\n"
)

// letPathShapes are the shapes of a ref through a let path, each added to the base program: every one is a key in the Go emit, never a resolved entry (CODEGEN.md §5.8).
var letPathShapes = []struct{ name, source string }{
	{"value", "/// A ref.\nlet c: ref h.bag.subs = b\n"},
	{"list", "/// Refs.\nlet c: [ref h.bag.subs] = [a, b]\n"},
	{"keys", "/// Every key.\nlet c: [ref h.bag.subs] = h.bag.subs.keys()\n"},
	{"table row", "/// A row.\nrecord Row {\n  /// A ref.\n  s: ref h.bag.subs\n}\n\n/// Rows.\nlet rows: table Row = { r { s: a } }\n"},
	{"keyed row", "/// A row.\nrecord Row {\n  /// Its key.\n  id: String\n  /// A ref.\n  s: ref h.bag.subs\n}\n\n/// Rows.\nlet rows: [Row] keyed by id = [Row { id: \"k\", s: a }]\n"},
	{"optional row field", "/// A row.\nrecord Row {\n  /// A ref.\n  s: ref h.bag.subs?\n}\n\n/// Rows.\nlet rows: table Row = { r { s: a }, q {} }\n"},
	{"dependent map", "/// Numbers.\nlet depth: {t in h.bag.subs: Int} = { a: 1, b: 2 }\n"},
	{"map value", "/// A map.\nlet m: {String: ref h.bag.subs} = { \"k\": b }\n"},
	{"finite fn", "/// Picks.\nexport fn pick(f: Bool) -> ref h.bag.subs {\n  return if f { b } else { a }\n}\n\n/// Uses it.\nexport fn useKey(n: Int) -> ref h.bag.subs {\n  return pick(n > 1)\n}\n"},
	{"name override beside", "/// A ref.\nlet c: ref h.bag.subs = a\n\n/// Named.\n@go(name: \"C\")\nlet other: Int = 1\n"},
	{"top-level ref", "/// A ref.\nlet c: ref top = p\n"},
}

// CODEGEN.md §5.8; DECISIONS 481, 567 (TYPES.md §10.2): each shape of a ref through a let path builds in the baked Go emit on its own.
func TestLetPathShapesBuild(t *testing.T) {
	for _, c := range letPathShapes {
		t.Run(c.name, func(t *testing.T) {
			src := letPathShapeBase + c.source + letPathShapeEmit
			letPathBuildFiles(t, map[string][]byte{letPathShapeConfig: []byte(letPathShapeProject), letPathShapeFile: []byte(src)})
		})
	}
}

// CODEGEN.md §5.8; DECISIONS 315, 481, 567 (TYPES.md §10.2): a ref through the let path of another package's let builds, and its table field's id type is that package's.
func TestLetPathForeign(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	_, gen := letPathBuildFiles(t, map[string][]byte{letPathShapeConfig: []byte(letPathShapeProject), letPathLibFile: []byte(letPathLibSrc), letPathAppFile: []byte(letPathAppSrc)})
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	if out := run(t, gen, exec.Command("gofmt", "-s", "-l", ".")); len(out) > 0 {
		t.Errorf("gofmt -s would change:\n%s", out)
	}
	run(t, gen, exec.Command("go", "vet", "./..."))
}
