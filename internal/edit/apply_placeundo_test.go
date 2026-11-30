package edit_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// placeUndoSrc is package d: a keyed list a load.dir reads, without @files and with, and a table a single
// file reads, with @files.
const placeUndoSrc = "/// D.\npackage d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int = 0\n}\n\n" +
	"/// K.\nrecord K {\n  /// Id.\n  k: String\n  /// V.\n  v: Int = 0\n}\n\n" +
	"/// Ks.\nlet ks: [K] keyed by k = load.dir(\"ks/*.json\")\n\n" +
	"/// Fs.\n@files(\"fs/{id}.json\")\nlet fs: [K] keyed by k = load.dir(\"fs/*.json\")\n\n" +
	"/// Ss.\n@files(\"ss/{id}.json\")\nlet ss: table T = load(\"ss.json\")\n"

// placeUndoLaw is placeUndoSrc: ks holds z in p.json, a in a.json and a/b in q.json; fs holds b in b.json, z in
// p.json and a in q.json; the single file holds a.
var placeUndoLaw = mapFS{
	"law/project.canon": file("project acme {\n  canon: \"0.2\"\n}\n"),
	"law/d/d.canon":     file(placeUndoSrc),
	"law/d/ks/p.json":   file("{\n  \"k\": \"z\",\n  \"v\": 1\n}\n"), "law/d/ks/a.json": file("{\n  \"k\": \"a\",\n  \"v\": 1\n}\n"),
	"law/d/ks/q.json": file("{\n  \"k\": \"a/b\",\n  \"v\": 1\n}\n"),
	"law/d/fs/b.json": file("{\n  \"k\": \"b\",\n  \"v\": 1\n}\n"), "law/d/fs/p.json": file("{\n  \"k\": \"z\",\n  \"v\": 1\n}\n"),
	"law/d/fs/q.json": file("{\n  \"k\": \"a\",\n  \"v\": 1\n}\n"),
	"law/d/ss.json":   file("{\n  \"a\": {\n    \"v\": 1\n  }\n}\n"),
}

// API.md N4, N1, W5, E22 (DECISIONS 466, 583, 591): a Remove re-added out of its place or where a single
// file never reads, and that AddEntry, are `order`, Editable as Apply, with their Details; where the key
// alone places the re-added element (N4, a template reading only `{id}`: fs), Editable gives it too.
func TestPlaceUndoParity(t *testing.T) {
	for _, c := range []struct {
		op     edit.Operation
		reason edit.Reason
		way    string
	}{
		{wayOp(edit.OpRemove, "d:ks[z]"), edit.ReasonOrder, edit.WayPathOrder},
		{wayOp(edit.OpRemove, `d:ks["a/b"]`), edit.ReasonOrder, edit.WayFiles},
		{wayOp(edit.OpRemove, "d:ss.a"), edit.ReasonOrder, edit.WayOneFile},
		{wayOp(edit.OpAddEntry, "d:ss"), edit.ReasonOrder, edit.WayOneFile},
		{wayOp(edit.OpRemove, "d:fs[z]"), edit.ReasonOrder, edit.WayPathOrder}, // re-added at fs/z.json, after q.json
		{wayOp(edit.OpRemove, "d:fs[a]"), edit.ReasonOrder, edit.WayPathOrder}, // re-added at fs/a.json, before b.json
		{wayOp(edit.OpRemove, "d:ks[a]"), edit.ReasonNone, ""},
		{wayOp(edit.OpRemove, "d:fs[b]"), edit.ReasonNone, ""},
	} {
		got := askWay(t, placeUndoLaw, nil, "", c.op)
		if got.editReason != c.reason || got.applyReason != c.reason || got.editWay != c.way || got.applyWay != c.way {
			t.Errorf("%d %s: Editable %d %q, Apply %d %q; want %d %q", c.op.Kind, c.op.Path, got.editReason, got.editWay, got.applyReason, got.applyWay, c.reason, c.way)
		}
	}
}

// API.md 7.2, W5: an Add or AddEntry into a load.dir whose glob matches no `.json` name is `format`,
// Editable as Apply: each file it reads is a JSON source no edit writes.
func TestPlaceUndoForeignExt(t *testing.T) {
	law := mapFS{
		"law/project.canon": file("project acme {\n  canon: \"0.2\"\n}\n"),
		"law/d/d.canon":     file("/// D.\npackage d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int = 0\n}\n\n/// Ts.\nlet ts: table T = load.dir(\"ts/*.JSON\")\n"),
		"law/d/ts/a.JSON":   file("{\n  \"v\": 1\n}\n"),
	}
	got := askWay(t, law, nil, "", wayOp(edit.OpAddEntry, "d:ts"))
	if got.editReason != edit.ReasonFormat || got.applyReason != edit.ReasonFormat || got.editWay != "" || got.applyWay != "" {
		t.Errorf("AddEntry d:ts: Editable %d %q, Apply %d %q; want format", got.editReason, got.editWay, got.applyReason, got.applyWay)
	}
}
