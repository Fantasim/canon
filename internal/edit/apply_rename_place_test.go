package edit_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/wire"
)

// nodesSrc is package d of B/e11: nodes naming their parent by a ref, its methods and template (%s).
const nodesSrc = "package d\n\n/// A node of the tree.\nrecord Node {\n  /// The node above it; the root names itself.\n" +
	"  parent: ref nodes\n  /// What a list shows.\n  label: String = \"x\"\n%s}\n\n/// The nodes.\n@files(\"%s\")\nlet nodes: table Node = {}\n"

// folderOfParent is a method writing its node's parent's key (B/e11m); folderTop one reading the
// renamed entry's name in its code (B/e11c).
const (
	folderOfParent = "\n  /// The folder of the node: its parent's key.\n  fn folder(self) -> String { return \"{parent}\" }\n"
	folderTop      = "\n  /// The folder of the node: Top under the root, else Sub.\n" +
		"  fn folder(self) -> String { return if parent == root { \"Top\" } else { \"Sub\" } }\n"
)

// Entry lines of the node fixtures.
const (
	rootLine = "entry nodes.root { parent: root }"
	leafLine = "entry nodes.leaf { parent: root }"
)

// renameRoot renames nodes.root to top.
var renameRoot = []edit.Operation{{Kind: edit.OpRename, Path: "nodes.root", Key: edit.Key("top")}}

// nodesLaw is nodesSrc with methods and template tpl, and an entry file per name of entries.
func nodesLaw(methods, tpl string, entries map[string]string) mapFS {
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(fmt.Sprintf(nodesSrc, methods, tpl))}
	for name, line := range entries { //canon:unordered fills a map
		fs["law/d/"+name] = file("package d\n\n" + line + "\n")
	}
	return fs
}

// e11 is B/e11: the root and a leaf, each in the folder of its parent.
func e11() mapFS {
	return nodesLaw("", "entries/{parent}/{id}.canon", map[string]string{"entries/root/root.canon": rootLine, "entries/root/leaf.canon": leafLine})
}

// renamedPath is where plan renames the file from, "" when it renames none from there.
func renamedPath(plan *edit.Plan, from string) string {
	for _, ch := range plan.Changes {
		if ch.Kind == edit.ChangeRenamed && ch.OldPath == from {
			return ch.Path
		}
	}
	return ""
}

// placeRow is a request applied to fsys in view v, and where it must rename the file from: want.
type placeRow struct {
	name       string
	fsys       mapFS
	v          undoView
	ops        []edit.Operation
	from, want string
}

// placed applies c's request and reports where the file c.from goes, c.want.
func placed(t *testing.T, c placeRow) {
	t.Helper()
	plan, _, ok := applyIn(t, c.name, c.fsys, c.v, c.ops)
	if !ok {
		return
	}
	if got := renamedPath(plan, c.from); got != c.want {
		t.Errorf("%s: %s renamed to %q, want %q (changes %+v)", c.name, c.from, got, c.want, placedChanges(plan))
	}
}

// placedChanges are plan's changes as kind and paths, for a failure's message.
func placedChanges(plan *edit.Plan) []string {
	var out []string
	for _, ch := range plan.Changes {
		out = append(out, fmt.Sprintf("%d %s<-%s", ch.Kind, ch.Path, ch.OldPath))
	}
	return out
}

// API.md E11; DECISIONS 649: a template reading a field that holds a ref to the renamed entry
// places the file by the ref as the rename rewrites it (B/e11).
func TestRenamePlacesByRenamedEntry(t *testing.T) {
	placed(t, placeRow{"B/e11", e11(), undoView{}, renameRoot, "d/entries/root/root.canon", "d/entries/top/top.canon"})
}

// API.md E11, N2; DECISIONS 649, 570: a template method reading that ref places the file the same
// way (B/e11m).
func TestRenamePlacesByRenamedMethod(t *testing.T) {
	law := nodesLaw(folderOfParent, "entries/{folder}/{id}.canon", map[string]string{"entries/root/root.canon": rootLine})
	placed(t, placeRow{"B/e11m", law, undoView{}, renameRoot, "d/entries/root/root.canon", "d/entries/top/top.canon"})
}

// API.md E11, N2; DECISIONS 649: a method whose code names the renamed entry runs as the rename
// rewrites it, so the file stays in Top (B/e11c); a pin, which the new ref run by the old code fails.
func TestRenameMethodNamingTheEntry(t *testing.T) {
	law := nodesLaw(folderTop, "entries/{folder}/{id}.canon", map[string]string{"entries/Top/root.canon": rootLine, "entries/Top/leaf.canon": leafLine})
	placed(t, placeRow{"B/e11c", law, undoView{}, renameRoot, "d/entries/Top/root.canon", "d/entries/Top/top.canon"})
}

// API.md E11, E22; DECISIONS 649, 257: the rename's Undo gives back the tree byte for byte, the
// renamed file at its old path.
func TestRenamePlaceUndoRestores(t *testing.T) {
	base := e11()
	plan, renamed, ok := applyIn(t, "B/e11", base, undoView{}, renameRoot)
	if !ok {
		return
	}
	_, back, ok := applyIn(t, "B/e11, Undo", renamed, undoView{}, plan.Undo)
	if !ok {
		return
	}
	sameFiles(t, "B/e11, Undo", base, back)
	if w, g := slices.Sorted(maps.Keys(base)), slices.Sorted(maps.Keys(back)); !slices.Equal(w, g) {
		t.Errorf("B/e11, Undo: files %v, want %v", g, w)
	}
}

// API.md E11, NFR-01; DECISIONS 649: a template whose only segment is `{id}` places by the key at
// once: its rename analyzes no state more than a rename without @files does, while one reading a
// field analyzes the state the rename leaves once more. Analyses are counted through Env.Host.
func TestRenamePlaceIDOnlyNoSettle(t *testing.T) {
	entries := map[string]string{"entries/root.canon": rootLine, "entries/leaf.canon": leafLine}
	plain := analyses(t, nodesLaw("", "entries/{id}.canon", entries))
	free := nodesLaw("", "entries/{id}.canon", entries)
	free["law/d/d.canon"] = file(strings.Replace(string(free["law/d/d.canon"].Data), "@files(\"entries/{id}.canon\")\n", "", 1))
	none := analyses(t, free)
	field := analyses(t, e11())
	if plain != none {
		t.Errorf("an {id}-only template: %d analyses, want %d, as without @files", plain, none)
	}
	if field != none+1 {
		t.Errorf("a template reading a field: %d analyses, want %d", field, none+1)
	}
}

// analyses is how many times Apply of renameRoot on fsys calls Env.Host: once per analysis.
func analyses(t *testing.T, fsys mapFS) int {
	t.Helper()
	s := open(t, fsys, nil, "", "d")
	n := 0
	s.env.Host = func(a *build.Analysis) wire.Host {
		n++
		return hostOf(a)
	}
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameRoot}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	return n
}

// API.md E11, N3; DECISIONS 649: the path the template gives the renamed entry is an existing
// file, so the Rename is ErrPathCollision, though the path the old ref gives is free.
func TestRenamePlaceCollision(t *testing.T) {
	law := e11()
	law["law/d/entries/top/top.canon"] = file("package d\n\nentry nodes.other { parent: leaf }\n")
	s := open(t, law, nil, "", "d")
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameRoot})
	var ce *edit.CollisionError
	if !errors.Is(err, edit.ErrPathCollision) || !errors.As(err, &ce) || !slices.Equal(ce.Paths, []string{"d/entries/top/top.canon"}) {
		t.Errorf("rename onto d/entries/top/top.canon: %v, want ErrPathCollision naming it", err)
	}
}

// linksSrc is package d: nodes, and a list keyed by a ref to them whose files a second ref names.
const linksSrc = "package d\n\n/// A node.\nrecord Node {\n  /// What a list shows.\n  label: String = \"x\"\n}\n\n" +
	"/// The nodes.\nlet nodes: table Node = {\n  root { label: \"r\" }\n  leaf { label: \"l\" }\n}\n\n" +
	"/// A link.\nrecord Link {\n  /// Its node.\n  node: ref nodes\n  /// The node it sits near.\n  near: ref nodes\n}\n\n" +
	"/// The links, each in the folder of the node it sits near.\n@files(\"links/{near}/{id}.canon\")\nlet links: [Link] keyed by node = []\n"

// API.md E11; DECISIONS 649, 310: an element a rename cascade moves, whose template reads another
// field holding the renamed ref, lands at the path its template gives it after the rename.
func TestRenamePlaceCascade(t *testing.T) {
	law := mapFS{
		"law/project.canon":           file(projectCanon),
		"law/d/d.canon":               file(linksSrc),
		"law/d/links/root/root.canon": file("package d\n\nentry links.root { near: root }\n"),
		"law/d/links/root/leaf.canon": file("package d\n\nentry links.leaf { near: root }\n"),
	}
	placed(t, placeRow{"cascade", law, undoView{}, renameRoot, "d/links/root/root.canon", "d/links/top/top.canon"})
}

// missionSrc is package d of B/lay and B/lay2: missions filed by rarity.
const missionSrc = "package d\n\n/// How hard a quest is to come by.\nenum Rarity { common, rare }\n\n/// A quest.\nrecord Mission {\n" +
	"  /// What players read.\n  name: String(1..)\n  /// How hard it is to come by.\n  rarity: Rarity\n}\n\n" +
	"/// The missions, each in the folder of its rarity.\n@files(\"store/{rarity}/{id}.canon\")\nlet missions: table Mission = {}\n"

// questLaw is missionSrc with hunt, rare, in the file at, and a staging layer making it common.
func questLaw(at string) mapFS {
	return mapFS{
		"law/project.canon":         file(projectCanon),
		"law/d/d.canon":             file(missionSrc),
		"law/d/staging.layer.canon": file("// The staging deployment: every quest is common.\npackage d\nlayer staging\n\namend missions {\n  hunt.rarity: common\n}\n"),
		"law/d/" + at:               file("package d\n\nentry missions.hunt { name: \"Hunt\", rarity: rare }\n"),
	}
}

// API.md E11, L7; DECISIONS 494, 650: under a layer changing the field the template reads, a Rename
// places by the value without layers: B/lay's base path stays the base path, B/lay2's layered path its
// name; a pin, which placing by the layered value fails (store/common/chase.canon for B/lay).
func TestRenameUnderLayersPlacesByBase(t *testing.T) {
	ops := []edit.Operation{{Kind: edit.OpRename, Path: "missions.hunt", Key: edit.Key("chase")}}
	staging := undoView{layers: []string{"staging"}}
	placed(t, placeRow{"B/lay", questLaw("store/rare/hunt.canon"), staging, ops, "d/store/rare/hunt.canon", "d/store/rare/chase.canon"})
	plan, _, ok := applyIn(t, "B/lay2", questLaw("store/common/hunt.canon"), staging, ops)
	if !ok {
		return
	}
	for _, ch := range plan.Changes {
		if ch.Kind == edit.ChangeRenamed || ch.Path != "d/store/common/hunt.canon" && ch.Path != "d/staging.layer.canon" {
			t.Errorf("B/lay2: change %d %s <- %q, want the file's name kept", ch.Kind, ch.Path, ch.OldPath)
		}
	}
}
