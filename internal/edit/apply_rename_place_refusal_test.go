package edit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// sizeByParent is a field whose default divides by zero once a node's parent is named top.
const sizeByParent = "  /// A size, which a parent named top leaves with no value.\n  size: Int = 12 / (\"{parent}\".len() - 3)\n"

// API.md E11, E19, L7; DECISIONS 649: a Rename that leaves the renamed entry's root with no value
// keeps its file at its name, the errors it leaves the re-check's to judge.
func TestRenamePlacePoisonedKeepsName(t *testing.T) {
	base := nodesLaw(sizeByParent, "entries/{parent}/{id}.canon", map[string]string{"entries/root/root.canon": rootLine, "entries/root/leaf.canon": leafLine})
	s := open(t, base, nil, "", "d")
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameRoot, AllowErrors: true})
	if err != nil {
		t.Fatalf("rename under AllowErrors: %v", err)
	}
	if got := renamedPath(plan, "d/entries/root/root.canon"); got != "" {
		t.Errorf("the file is renamed to %q, want its name kept (changes %v)", got, placedChanges(plan))
	}
	if after := open(t, written(base, plan), nil, "", "d"); after.a.Result().Summary.Errors == 0 {
		t.Errorf("the renamed state holds no error: the re-check would accept it without AllowErrors")
	}
}

// API.md E11, N2; DECISIONS 649, 570: a template method that cannot place the entry as the rename
// leaves it refuses the Rename with ErrBadValue, though it placed the entry before.
func TestRenamePlaceBadValue(t *testing.T) {
	folder := "\n  /// The folder: none under top.\n  fn folder(self) -> String { return if \"{parent}\" == \"top\" { \"\" } else { \"{parent}\" } }\n"
	law := nodesLaw(folder, "entries/{folder}/{id}.canon", map[string]string{"entries/root/root.canon": rootLine})
	s := open(t, law, nil, "", "d")
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameRoot})
	var ve *edit.ValueError
	if !errors.Is(err, edit.ErrBadValue) || !errors.As(err, &ve) {
		t.Errorf("rename to an empty folder: %v, want ErrBadValue", err)
	}
}

// API.md E11, N4; DECISIONS 649, 591: a load.dir keyed list whose template reads a field refuses a
// Rename whose file the glob would not read, `order` with its way out; a pin of the pending path.
func TestRenamePlaceLoadDirOrder(t *testing.T) {
	law := mapFS{
		"law/project.canon": file(projectCanon),
		"law/d/d.canon": file("package d\n\n/// K.\nrecord K {\n  /// Its key.\n  k: String\n  /// Its group.\n  g: String\n}\n\n" +
			"/// Ks.\n@files(\"ks/{g}/{id}.json\")\nlet ks: [K] keyed by k = load.dir(\"ks/*/x*.json\")\n"),
		"law/d/ks/a/x1.json": file("{\n  \"k\": \"x1\",\n  \"g\": \"a\"\n}\n"),
	}
	s := open(t, law, nil, "", "d")
	ops := []edit.Operation{{Kind: edit.OpRename, Path: "ks[x1]", Key: edit.Key("y1")}}
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops})
	var ne *edit.NotEditableError
	if !errors.As(err, &ne) || ne.Reason != edit.ReasonOrder || ne.Detail != edit.WayRenameKey {
		t.Errorf("rename to d/ks/a/y1.json: %v, want NotEditable order with %q", err, edit.WayRenameKey)
	}
}
