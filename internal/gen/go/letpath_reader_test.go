package gogen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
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

emit go { out: "@out/go/lib", package: "lib" }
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

emit json { out: "@out/json/app/" }
emit bin { out: "@out/bin/app/" }
emit go { out: "@out/go/app", package: "app", mode: data }
`
	lpReaderTyp = `/// Types.
package typ

import lib

/// A holder of lib's class.
record Box {
  /// A class of lib.
  c: lib.Cell
}

emit go { out: "@out/go/typ", package: "typ", mode: types }
`
	lpReaderBak = `/// A baked holder of lib's class.
package bak

import lib

/// Rows of lib's class.
let cells: table lib.Cell = { c1 { p: q, t: y, k: d, s: b } }

emit go { out: "@out/go/bak", package: "bak" }
`
	lpReaderLibFile = "lib/lib.canon"
	lpReaderBakFile = "bak/bak.canon"
	lpReaderAppFile = "app/app.canon"
	lpReaderTypFile = "typ/typ.canon"
	lpReaderSmoke   = "testdata/smoke/letpath_reader_test.go"
	lpReaderPkgDir  = "go/app"
	lpReaderLoader  = "rows"
)

// lpReaderHeld is lib's baked table top, whose closed id a Go reader holds (BINARY.md §6.3): a ref through a let path is no table's id.
var lpReaderHeld = binwire.Held{"lib.top": {"p": true, "q": true}}

// lpReaderCases are rows.cbin with the first character of one ref's key replaced by z, and the variant of the refusal, "" for none: a plain ref into lib's table is `unknownValue`, any ref through a let path, or of app's own class into lib's keyed list, is a key only, and one of lib's class into it, which lib's hook resolves, is `noEntry` (CODEGEN.md §5.8, §2.8 Refs, §5.9).
var lpReaderCases = []struct{ name, label, variant string }{
	{"valid", "", ""},
	{"p", "rows[0].p", "unknownValue"},
	{"t", "rows[0].t", ""},
	{"k", "rows[0].k", ""},
	{"s", "rows[0].s", ""},
	{"c.p", "rows[0].c.p", "unknownValue"},
	{"c.t", "rows[0].c.t", ""},
	{"c.k", "rows[0].c.k", ownerVariant},
	{"c.s", "rows[0].c.s", ""},
}

// CODEGEN.md §5.8 (a ref through a let path is a key only wherever it is held: no reader resolves or checks it, in a class of its package or a reader of another package's class alike; the evaluator alone judges its key) and §2.8 Refs: a data emit reading another package's class that holds let-path refs, into a table field and a keyed list, compiles beside a types emit reading the same class; a binary row loads with an unknown let-path key, own or in lib's class, while the plain-ref controls still refuse an unknown key (`unknownValue`, BINARY.md §6.3; `noEntry` in lib's own keyed list, §5.9). Rows of lib's class, in a data table of app and a baked table of bak (its make-hook literals), forward their getters: a let-path ref's key getter forwards the record's key getter.
func TestLetPathReaderKeyOnly(t *testing.T) {
	t.Parallel()
	d := buildDataSources(t, map[string]string{
		lpReaderLibFile: lpReaderLib, lpReaderAppFile: lpReaderApp, lpReaderTypFile: lpReaderTyp, lpReaderBakFile: lpReaderBak,
	})
	rows := d.value(t, "app", lpReaderLoader)
	var cases []dataCase
	for _, c := range lpReaderCases {
		file := rows.file
		if c.label != "" {
			file = sealed(file, setByte(rows.itemAt(t, c.label)+1, 'z'))
		}
		cases = append(cases, dataCase{c.name, lpReaderLoader, file, c.variant})
	}
	data := d.badCases(t, "app", lpReaderHeld, cases)
	data["good/cells.cbin"] = d.value(t, "app", "cells").file
	d.runBuilt(t, lpReaderPkgDir, lpReaderSmoke, data)
}
