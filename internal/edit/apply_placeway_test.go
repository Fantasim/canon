package edit_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// placeSrc is package d: tables, keyed and unkeyed lists a load.dir reads, by globs N4 places a new
// element by or not, with @files or not, and a table a load.dir reads in a record let.
const placeSrc = "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int = 0\n}\n\n" +
	"/// K.\nrecord K {\n  /// Id.\n  k: String\n  /// V.\n  v: Int = 0\n}\n\n" +
	"/// R.\nrecord R {\n  /// Sub.\n  sub: table T\n}\n\n" +
	"/// Ts.\nlet ts: table T = load.dir(\"ts/**/*.json\")\n\n/// Us.\nlet us: table T = load.dir(\"us/*/*.json\")\n\n" +
	"/// Ks.\nlet ks: [K] keyed by k = load.dir(\"ks/**/*.json\")\n\n/// Ls.\nlet ls: [K] = load.dir(\"ls/*.json\")\n\n" +
	"/// Xs.\nlet xs: [Int] = load.dir(\"xs/*.json\")\n\n/// R.\nlet r: R = { sub: load.dir(\"rs/*.json\") }\n\n" +
	"/// Fs.\n@files(\"fs/{id}.json\")\nlet fs: table T = load.dir(\"fs/**/*.json\")\n\n/// Os.\nlet os: table T = load.dir(\"os/*.json\")\n\n" +
	"/// Ms.\nlet ms: table T = load.dir(\"ms/[ab]*.json\")\n\n/// Ns.\nlet ns: [K] keyed by k = load.dir(\"ns/[ab]*.json\")\n"

// placeElem is the object of an element v 1, keyed a where its record has a key.
const (
	placeElem  = "{\n  \"v\": 1\n}\n"
	placeKeyed = "{\n  \"k\": \"a\",\n  \"v\": 1\n}\n"
)

// placeLaw is placeSrc with one element file per collection.
var placeLaw = mapFS{
	"law/project.canon": file("project acme {\n  canon: \"0.1\"\n}\n"),
	"law/d/d.canon":     file(placeSrc),
	"law/d/ts/x/a.json": file(placeElem), "law/d/us/x/a.json": file(placeElem), "law/d/ks/x/a.json": file(placeKeyed),
	"law/d/ls/a.json": file(placeKeyed), "law/d/xs/a.json": file("1\n"), "law/d/rs/a.json": file(placeElem),
	"law/d/fs/a.json": file(placeElem), "law/d/os/a.json": file(placeElem), "law/d/ms/a.json": file(placeElem), "law/d/ns/a.json": file(placeKeyed),
}

// API.md W5, N1, N4, E23 (DECISIONS 466, 562): Editable gives the reason and way out Apply refuses
// with: a Remove whose Undo would re-add an element N1 or N4 could not give a file, and such an Add
// or AddEntry, `order`; a glob or @files that places it is editable (pins).
func TestPlaceWayParity(t *testing.T) {
	for _, c := range []struct {
		op     edit.Operation
		reason edit.Reason
		way    string
	}{
		{wayOp(edit.OpRemove, "d:ts.a"), edit.ReasonOrder, edit.WayFiles},
		{wayOp(edit.OpRemove, "d:us.a"), edit.ReasonOrder, edit.WayFiles},
		{wayOp(edit.OpRemove, "d:ks[a]"), edit.ReasonOrder, edit.WayFiles},
		{wayOp(edit.OpRemove, "d:ls[0]"), edit.ReasonOrder, edit.WayLoad},
		{wayOp(edit.OpRemove, "d:xs[0]"), edit.ReasonOrder, edit.WayLoad},
		{wayOp(edit.OpRemove, "d:r.sub.a"), edit.ReasonOrder, edit.WayLoad},
		{wayOp(edit.OpAddEntry, "d:ts"), edit.ReasonOrder, edit.WayFiles},
		{wayOp(edit.OpAdd, "d:ks"), edit.ReasonOrder, edit.WayFiles},
		{wayOp(edit.OpAdd, "d:ls"), edit.ReasonOrder, edit.WayLoad},
		{wayOp(edit.OpAddEntry, "d:r.sub"), edit.ReasonOrder, edit.WayLoad},
		{wayOp(edit.OpRemove, "d:fs.a"), edit.ReasonNone, ""},
		{wayOp(edit.OpRemove, "d:os.a"), edit.ReasonNone, ""},
		{wayOp(edit.OpAddEntry, "d:fs"), edit.ReasonNone, ""},
		{wayOp(edit.OpAddEntry, "d:os"), edit.ReasonNone, ""},
		{wayOp(edit.OpInsert, "d:ls"), edit.ReasonOrder, ""},
	} {
		got := askWay(t, placeLaw, nil, "", c.op)
		if got.editReason != c.reason || got.applyReason != c.reason || got.editWay != c.way || got.applyWay != c.way {
			t.Errorf("%d %s: Editable %d %q, Apply %d %q; want %d %q", c.op.Kind, c.op.Path, got.editReason, got.editWay, got.applyReason, got.applyWay, c.reason, c.way)
		}
	}
}

// API.md N4, W5 (DECISIONS 305, 562): a key the glob's last segment cannot match is a value
// Editable, which judges a path, does not see: Apply alone refuses it `order`, with W5's way out for
// a keyed list's field key, which @files places, and none for a table's, which is its file's stem.
func TestPlaceWayKeyMismatch(t *testing.T) {
	for _, c := range []struct {
		op  edit.Operation
		way string
	}{
		{wayOp(edit.OpAddEntry, "d:ms"), ""},
		{edit.Operation{Kind: edit.OpAdd, Path: "d:ns", Value: edit.Obj{"k": edit.Str("c"), "v": edit.Int(3)}}, edit.WayFiles},
	} {
		got := askWay(t, placeLaw, nil, "", c.op)
		if got.editReason != edit.ReasonNone || got.applyReason != edit.ReasonOrder || got.applyWay != c.way {
			t.Errorf("%d %s: Editable %d %q, Apply %d %q; want editable, Apply order %q", c.op.Kind, c.op.Path, got.editReason, got.editWay, got.applyReason, got.applyWay, c.way)
		}
	}
}
