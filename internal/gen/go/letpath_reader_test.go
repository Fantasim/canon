package gogen_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	lpReaderLib = `/// Lib.
package lib

/// A sub.
record T {
  /// Its key.
  id: String
  /// A number.
  w: Int
}

/// A row of the table field.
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

/// The holder, the let every path starts from.
let h: Holder = Holder { bag: Bag { rows: { x { w: 1 }, y { w: 2 } }, subs: [T { id: "a", w: 1 }, T { id: "b", w: 2 }] } }

/// A top-level row.
record P {
  /// A number.
  w: Int
}

/// A top-level table.
let top: table P = { p { w: 5 }, q { w: 6 } }

/// A top-level keyed element.
record K {
  /// Its key.
  id: String
  /// A number.
  w: Int
}

/// A top-level keyed list.
let ks: [K] keyed by id = [K { id: "c", w: 1 }, K { id: "d", w: 2 }]

/// A class of lib holding refs, read by another package's reader.
record Cell {
  /// A plain table ref.
  p: ref top
  /// A let-path table field ref.
  t: ref h.bag.rows
  /// A plain keyed-list ref.
  k: ref ks
  /// A let-path keyed-list ref.
  s: ref h.bag.subs
}

emit go { out: "@gen/lib", package: "lib" }
`
	lpReaderApp = `/// App.
package app

import lib

/// A row.
record Row {
  /// A plain table ref.
  p: ref lib.top
  /// A let-path table field ref.
  t: ref lib.h.bag.rows
  /// A plain keyed-list ref.
  k: ref lib.ks
  /// A let-path keyed-list ref.
  s: ref lib.h.bag.subs
  /// A class of lib.
  c: lib.Cell
}

/// Rows.
let rows: table Row = { r { p: p, t: x, k: c, s: a, c: lib.Cell { p: q, t: y, k: d, s: b } } }

/// Rows of lib's class.
let cells: table lib.Cell = { c1 { p: p, t: x, k: c, s: a } }

emit json { out: "@gen/json" }
emit bin { out: "@gen/json" }
emit go { out: "@gen/app", package: "app", mode: data }
`
	lpReaderTyp = `/// Types.
package typ

import lib

/// A holder of lib's class.
record Box {
  /// A class of lib.
  c: lib.Cell
}

emit go { out: "@gen/typ", package: "typ", mode: types }
`
	lpReaderBak = `/// A baked holder of lib's class.
package bak

import lib

/// Rows of lib's class.
let cells: table lib.Cell = { c1 { p: q, t: y, k: d, s: b } }

emit go { out: "@gen/bak", package: "bak" }
`
	lpReaderLibFile = "lib/lib.canon"
	lpReaderBakFile = "bak/bak.canon"
	lpReaderAppFile = "app/app.canon"
	lpReaderTypFile = "typ/typ.canon"
	lpReaderData    = "json/rows.json"
	lpReaderMain    = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"example.com/gen/app"
	"example.com/gen/bak"
)

func main() {
	good, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	cases := [][3]string{
		{"valid", "", ""},
		{"p", ` + "`" + `"p": "p"` + "`" + `, ` + "`" + `"p": "zz"` + "`" + `},
		{"t", ` + "`" + `"t": "x"` + "`" + `, ` + "`" + `"t": "zz"` + "`" + `},
		{"k", ` + "`" + `"k": "c"` + "`" + `, ` + "`" + `"k": "zz"` + "`" + `},
		{"s", ` + "`" + `"s": "a"` + "`" + `, ` + "`" + `"s": "zz"` + "`" + `},
		{"c.p", ` + "`" + `"p": "q"` + "`" + `, ` + "`" + `"p": "zz"` + "`" + `},
		{"c.t", ` + "`" + `"t": "y"` + "`" + `, ` + "`" + `"t": "zz"` + "`" + `},
		{"c.k", ` + "`" + `"k": "d"` + "`" + `, ` + "`" + `"k": "zz"` + "`" + `},
		{"c.s", ` + "`" + `"s": "b"` + "`" + `, ` + "`" + `"s": "zz"` + "`" + `},
	}
	p := filepath.Join(os.Args[2], "rows.json")
	for _, c := range cases {
		data := string(good)
		if c[1] != "" {
			if !strings.Contains(data, c[1]) {
				panic(c[1])
			}
			data = strings.Replace(data, c[1], c[2], 1)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			panic(err)
		}
		if _, err := app.LoadRows(p); err != nil {
			fmt.Println(c[0], strings.TrimPrefix(err.Error(), p+": "))
		} else {
			fmt.Println(c[0], "ok")
		}
	}
	cells, err := app.LoadCells(filepath.Join(filepath.Dir(os.Args[1]), "cells.json"))
	if err != nil {
		panic(err)
	}
	row, _ := cells.Find("c1")
	fmt.Println("cells", row.TID(), row.SID(), row.P().W(), row.KID())
	baked, _ := bak.GetCells().Find("c1")
	fmt.Println("bak", baked.TID(), baked.SID(), baked.P().W(), baked.KID())
}
`
	lpReaderWant = "valid ok\n" +
		"p rows[0].p: unknown value zz\n" +
		"t ok\n" +
		"k ok\n" +
		"s ok\n" +
		"c.p rows[0].c.p: no entry zz\n" +
		"c.t ok\n" +
		"c.k rows[0].c.k: no entry zz\n" +
		"c.s ok\n" +
		"cells x a 5 c\n" +
		"bak y b 6 d\n"
)

// CODEGEN.md §5.8 (a ref through a let path is a key only wherever it is held: no loader resolves or checks it, in a class of its package or a reader of another package's class alike; the evaluator alone judges its key) and §2.8 Refs: a data emit reading another package's class that holds let-path refs, into a table field and a keyed list, compiles (it called `dst.S()`, a resolved getter lib never declares) beside a types emit reading the same class; a JSON row loads with an unknown let-path key, own or in lib's class, while the plain-ref controls still refuse an unknown key with today's texts (`unknown value` in this package's class, `no entry` in lib's). Rows of lib's class, in a data table of app and a baked table of bak (its make-hook literals), forward their getters: a let-path ref's key getter forwards the record's key getter (it forwarded `self.record.T()`, which lib never declares).
func TestLetPathReaderKeyOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	_, gen := letPathBuildFiles(t, map[string][]byte{
		letPathShapeConfig: []byte(letPathShapeProject),
		lpReaderLibFile:    []byte(lpReaderLib),
		lpReaderAppFile:    []byte(lpReaderApp),
		lpReaderTypFile:    []byte(lpReaderTyp),
		lpReaderBakFile:    []byte(lpReaderBak),
	})
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	letPathWrite(t, filepath.Join(gen, letPathRun, letPathMain), []byte(lpReaderMain))
	run(t, gen, exec.Command("go", "vet", "./..."))
	got := run(t, gen, exec.Command("go", "run", "./"+letPathRun, lpReaderData, t.TempDir()))
	if string(got) != lpReaderWant {
		t.Errorf("loads:\n%s\nwant:\n%s", got, lpReaderWant)
	}
}
