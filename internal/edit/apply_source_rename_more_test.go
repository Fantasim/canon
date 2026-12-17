package edit_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// API.md E11, E19, E22; DECISIONS 649, 697: an @files template that reads only {id} moves the entry's
// file with its key on a root with no value too, so the AllowErrors Rename that poisons its root and
// its Undo give back every byte and path.
func TestSourceRenameIDOnlyMoves(t *testing.T) {
	base := nodesLaw(sizeByParent, "entries/{id}.canon", map[string]string{"entries/root.canon": rootLine, "entries/leaf.canon": leafLine})
	want := map[string]string{
		"d/entries/top.canon":  "package d\n\nentry nodes.top { parent: top }\n",
		"d/entries/leaf.canon": "package d\n\nentry nodes.leaf { parent: top }\n",
	}
	renamedAndBack(t, renameRow{"DECISIONS 697", base, renameRoot, want, false})
}

// API.md E11, E19; DECISIONS 697: on a load.dir table with no value, whose file's stem is the entry's
// key, a Rename keeps the root's error.
func TestSourceRenameLoadDir(t *testing.T) {
	law := mapFS{
		"law/project.canon": file(projectCanon),
		"law/d/d.canon":     file("package d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int\n}\n\n/// Ts.\nlet ts: table T = load.dir(\"ts/*.json\")\n"),
		"law/d/ts/a.json":   file("{\n  \"v\": 1\n}\n"),
		"law/d/ts/b.json":   file("{\n  \"v\": \"x\"\n}\n"),
	}
	s := open(t, law, nil, "", "d")
	ops := []edit.Operation{{Kind: edit.OpRename, Path: "d:ts.a", Key: edit.Key("c")}}
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops, AllowErrors: true}); !errors.Is(err, edit.ErrNoValue) {
		t.Errorf("DECISIONS 697: Rename in a load.dir table with no value: %v, want ErrNoValue", err)
	}
}

// API.md M9, E21; DECISIONS 485: on a root with no value too, an operation that must write a .canon file
// that does not parse prints nothing into it and lists it in Plan.Unparsed, which the edit refuses with ErrSyntax.
func TestSourceOpsUnparsed(t *testing.T) {
	law := mobsLaw(mobsSrc + "\n/// Broken.\nlet bad: Int =\n")
	for _, op := range []edit.Operation{
		{Kind: edit.OpRemove, Path: "d:ms.bat"},
		setAt("d:ms.bat.hp", edit.Int(3)),
		{Kind: edit.OpMove, Path: "d:ms.bat", Index: 0},
		{Kind: edit.OpAddEntry, Path: "d:ms", Key: edit.Key("cat"), Value: edit.Source("{ hp: 1, next: wolf }")},
		renameBat[0],
	} {
		s := open(t, law, nil, "", "d")
		plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, AllowErrors: true})
		if err != nil || len(plan.Unparsed) != 1 || len(plan.Changes) != 0 {
			t.Errorf("API.md M9, op %d %s: %+v, %v, want one unparsed file and nothing written", op.Kind, op.Path, plan, err)
		}
	}
}

// API.md R7, E11; DECISIONS 697: on a root with no value, a Rename rewrites the names another package
// writes in code; a value of another package that could hold a ref and has none keeps the root's error.
func TestSourceRenameOtherPackage(t *testing.T) {
	law := mobsLaw(mobsSrc)
	law["law/e/e.canon"] = file("package e\n\nimport d\n\n/// No mob below zero.\ncheck {\n  if d.ms.bat.hp < 0 {\n    fail(d.ms.bat, \"x\")\n  }\n}\n")
	s := open(t, law, nil, "", "d", "e")
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameBat, AllowErrors: true})
	if err != nil {
		t.Fatalf("DECISIONS 697: %v", err)
	}
	if got := string(written(law, plan)["law/e/e.canon"].Data); !strings.Contains(got, "d.ms.owl.hp") || strings.Contains(got, "bat") {
		t.Errorf("API.md R7: e/e.canon after the Rename:\n%s", got)
	}
	law["law/e/e.canon"] = file("package e\n\nimport d\n\n/// The lead.\nlet lead: ref d.ms = bat\n")
	s = open(t, law, nil, "", "d", "e")
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameBat, AllowErrors: true}); !errors.Is(err, edit.ErrNoValue) {
		t.Errorf("API.md E19: a ref of another package with no value: %v, want ErrNoValue", err)
	}
}

// API.md E11, E12, E19; DECISIONS 697: on a root with no value, a Rename rewrites the name an inactive
// layer's line writes in code, never a String key of the same text; a layer amending the root itself
// keeps the root's error.
func TestSourceRenameInactiveLayer(t *testing.T) {
	law := mobsLaw(mobsSrc + "\n/// Names.\nlet names: {String: Int} = {}\n")
	law["law/d/staging.layer.canon"] = file("package d\nlayer staging\n\namend names {\n  bat: ms.bat.hp\n}\n")
	want := map[string]string{"d/staging.layer.canon": "package d\nlayer staging\n\namend names {\n  bat: ms.owl.hp\n}\n"}
	renamedAndBack(t, renameRow{"API.md E11", law, renameBat, want, true})
	law["law/d/staging.layer.canon"] = file("package d\nlayer staging\n\namend ms {\n  bat.hp: 3\n}\n")
	s := open(t, law, nil, "", "d")
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameBat, AllowErrors: true}); !errors.Is(err, edit.ErrNoValue) {
		t.Errorf("API.md E19: a layer amending the root: %v, want ErrNoValue", err)
	}
}
