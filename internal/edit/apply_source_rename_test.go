package edit_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// mobsSrc is package d: mobs following one another by a ref, bat missing its hp (E3302), so d:ms
// has no value (R6); a check names bat in code.
const mobsSrc = "package d\n\n/// A mob.\nrecord M {\n  /// Its hit points.\n  hp: Int\n  /// The mob it follows.\n  next: ref ms\n}\n\n" +
	"/// The mobs.\nlet ms: table M = {\n  wolf { hp: 1, next: bat }\n  bat { next: wolf }\n}\n\n" +
	"/// No mob has negative hit points.\ncheck {\n  if ms.bat.hp < 0 {\n    fail(ms.bat, \"x\")\n  }\n}\n"

// mobsLaw is a project whose package d is src.
func mobsLaw(src string) mapFS {
	return mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(src)}
}

// renameBat renames d:ms.bat to owl.
var renameBat = []edit.Operation{{Kind: edit.OpRename, Path: "d:ms.bat", Key: edit.Key("owl")}}

// renameRow is a request applied with AllowErrors to base, the files it must write, and whether its
// Undo is applied with AllowErrors.
type renameRow struct {
	name  string
	base  mapFS
	ops   []edit.Operation
	want  map[string]string
	allow bool
}

// renamedAndBack applies r's request, which must write r.want, then the plan's Undo, which must
// give every byte of r.base back.
func renamedAndBack(t *testing.T, r renameRow) *edit.Plan {
	t.Helper()
	s := open(t, r.base, nil, "", "d")
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: r.ops, AllowErrors: true})
	if err != nil {
		t.Errorf("%s: %v", r.name, err)
		return nil
	}
	after := written(r.base, plan)
	for _, f := range slices.Sorted(maps.Keys(r.want)) {
		if got := string(after["law/"+f].Data); got != r.want[f] {
			t.Errorf("%s: %s is\n%s\nwant\n%s", r.name, f, got, r.want[f])
		}
	}
	back := open(t, after, nil, "", "d")
	undo, err := edit.Apply(context.Background(), back.env, back.snap, edit.Request{Ops: plan.Undo, AllowErrors: r.allow})
	if err != nil {
		t.Errorf("%s: the Undo %+v: %v", r.name, plan.Undo, err)
		return plan
	}
	restored := written(after, undo)
	sameFiles(t, r.name+", Undo", r.base, restored)
	if w, g := slices.Sorted(maps.Keys(r.base)), slices.Sorted(maps.Keys(restored)); !slices.Equal(w, g) {
		t.Errorf("%s, Undo: files %v, want %v", r.name, g, w)
	}
	return plan
}

// API.md E19, E22, L7; DECISIONS 697: the Undo of an AllowErrors Rename that leaves its root with no
// value renames back from the root's items, the refs its sibling states with it: accepted without
// AllowErrors, it gives every byte back, the file at the name it kept.
func TestSourceRenameUndoRestores(t *testing.T) {
	base := nodesLaw(sizeByParent, "entries/{parent}/{id}.canon", map[string]string{"entries/root/root.canon": rootLine, "entries/root/leaf.canon": leafLine})
	want := map[string]string{
		"d/entries/root/root.canon": "package d\n\nentry nodes.top { parent: top }\n",
		"d/entries/root/leaf.canon": "package d\n\nentry nodes.leaf { parent: top }\n",
	}
	plan := renamedAndBack(t, renameRow{"DECISIONS 697", base, renameRoot, want, false})
	if plan != nil && (len(plan.Undo) != 1 || plan.Undo[0].Kind != edit.OpRename || plan.Undo[0].Path != "d:nodes.top") {
		t.Errorf("API.md E23: Undo %+v, want one Rename of d:nodes.top", plan.Undo)
	}
}

// API.md E11, E19, E23; DECISIONS 697: on a .canon literal table with no value, a Rename writes the
// entry's key, the ref a sibling's item states and the name a check writes, from the sources alone;
// its Undo renames it back and gives the bytes back.
func TestSourceRenameLiteral(t *testing.T) {
	want := strings.NewReplacer("bat {", "owl {", "next: bat", "next: owl", "ms.bat", "ms.owl").Replace(mobsSrc)
	plan := renamedAndBack(t, renameRow{"API.md E19", mobsLaw(mobsSrc), renameBat, map[string]string{"d/d.canon": want}, true})
	if plan != nil && (len(plan.Undo) != 1 || plan.Undo[0].Path != "d:ms.owl" || plan.Undo[0].Key != edit.PathKey("bat")) {
		t.Errorf("API.md E23: Undo %+v, want Rename(d:ms.owl, bat)", plan.Undo)
	}
}

// API.md E19, R7; DECISIONS 697: a Rename on a root with no value keeps the root's error, ErrNoValue,
// when listing its refs would need a value: a ref an entry computes, a ref a default computes,
// another let holding a ref with no value, and a JSON source holding refs to its own entries.
func TestSourceRenameNeedsValue(t *testing.T) {
	jsonRef := mapFS{
		"law/project.canon": file(projectCanon),
		"law/d/d.canon":     file("package d\n\n/// A mob.\nrecord M {\n  /// Its hit points.\n  hp: Int\n  /// The mob it follows.\n  next: ref ms\n}\n\n/// The mobs.\nlet ms: table M = load(\"ms.json\")\n"),
		"law/d/ms.json":     file("{\n  \"wolf\": {\n    \"hp\": 1,\n    \"next\": \"bat\"\n  },\n  \"bat\": {\n    \"next\": \"wolf\"\n  }\n}\n"),
	}
	cases := []struct {
		name string
		fsys mapFS
	}{
		{"a ref an entry computes", mobsLaw(strings.Replace(mobsSrc, "bat { next: wolf }", "bat { next: if true { wolf } else { bat } }", 1))},
		{"a ref a default computes", mobsLaw(strings.Replace(mobsSrc, "next: ref ms\n", "next: ref ms = if true { wolf } else { bat }\n", 1))},
		{"another let with no value", mobsLaw(mobsSrc + "\n/// The lead.\nlet lead: ref ms = bat\n")},
		{"a JSON source", jsonRef},
	}
	for _, c := range cases {
		s := open(t, c.fsys, nil, "", "d")
		_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: renameBat, AllowErrors: true})
		if !errors.Is(err, edit.ErrNoValue) {
			t.Errorf("API.md E19, %s: %v, want ErrNoValue", c.name, err)
		}
	}
}

// API.md E4, E11, E13; DECISIONS 591, 697: a Rename on a root with no value is judged as on the valued
// path: a key another entry holds is ErrKeyExists, a key that is no name ErrBadValue, an entry the
// sources do not state ErrNoPath.
func TestSourceRenameRefused(t *testing.T) {
	cases := []struct {
		name string
		op   edit.Operation
		want error
	}{
		{"a key that exists", edit.Operation{Kind: edit.OpRename, Path: "d:ms.bat", Key: edit.Key("wolf")}, edit.ErrKeyExists},
		{"a key that is no name", edit.Operation{Kind: edit.OpRename, Path: "d:ms.bat", Key: edit.Key("a/b")}, edit.ErrBadValue},
		{"no such entry", edit.Operation{Kind: edit.OpRename, Path: "d:ms.cat", Key: edit.Key("owl")}, edit.ErrNoPath},
	}
	for _, c := range cases {
		s := open(t, mobsLaw(mobsSrc), nil, "", "d")
		_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{c.op}, AllowErrors: true})
		if !errors.Is(err, c.want) {
			t.Errorf("API.md E11, %s: %v, want %v", c.name, err, c.want)
		}
	}
}

// stableSrc is package d: a stable table of ids, two missing its label, so d:ids has no value; the
// lock holds one.
const stableSrc = "package d\n\n/// An id.\nrecord Id {\n  /// Its label.\n  label: String\n}\n\n/// Ids.\nlet ids: stable table Id = {\n  one { label: \"One\" }\n  two {}\n}\n"

// API.md E4, E13, E20; DECISIONS 697: on a stable table with no value, a Rename of an id the lock
// holds is ErrStableKey; one of an id it lacks applies as on the valued path, adding no lock line
// and leaving canon.lock alone, and its Undo gives the bytes back.
func TestSourceRenameStable(t *testing.T) {
	law := mobsLaw(stableSrc)
	law["law/d/canon.lock"] = file("# canon.lock v1\ntable  d.ids  one\n")
	s := open(t, law, nil, "", "d")
	held := []edit.Operation{{Kind: edit.OpRename, Path: "d:ids.one", Key: edit.Key("three")}}
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: held, AllowErrors: true}); !errors.Is(err, edit.ErrStableKey) {
		t.Errorf("API.md E13: Rename of a held id: %v, want ErrStableKey", err)
	}
	pending := []edit.Operation{{Kind: edit.OpRename, Path: "d:ids.two", Key: edit.Key("three")}}
	want := map[string]string{"d/d.canon": strings.Replace(stableSrc, "two {}", "three {}", 1), "d/canon.lock": "# canon.lock v1\ntable  d.ids  one\n"}
	if plan := renamedAndBack(t, renameRow{"API.md E20", law, pending, want, true}); plan != nil && len(plan.Locked) != 0 {
		t.Errorf("API.md E20: Rename of an id the lock lacks locks %v, want none", plan.Locked)
	}
}

// fileSrc is package d whose table T a single file reads; fileBad is d/ts.json with b's v no Int
// (E7110), which leaves d:ts with no value.
const (
	fileSrc = "package d\n\n/// T.\nrecord T {\n  /// V.\n  v: Int\n}\n\n/// Ts.\nlet ts: table T = load(\"ts.json\")\n"
	fileBad = "{\n  \"a\": {\n    \"v\": 1\n  },\n  \"b\": {\n    \"v\": \"x\"\n  }\n}\n"
)

// fileLaw is package d with d/ts.json holding content.
func fileLaw(content string) mapFS {
	return mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(fileSrc), "law/d/ts.json": file(content)}
}

// API.md E11, E19, E23; DECISIONS 562, 697: on a single-file JSON table with no value, a Rename gives
// the entry's member its new name in place; its Undo renames it back and gives the bytes back. A file
// that does not parse or states the key twice, and a key the load refuses (E22, E7114), keep the root's error.
func TestSourceRenameFile(t *testing.T) {
	ops := []edit.Operation{{Kind: edit.OpRename, Path: "d:ts.a", Key: edit.Key("c")}}
	want := map[string]string{"d/ts.json": strings.Replace(fileBad, "\"a\"", "\"c\"", 1)}
	renamedAndBack(t, renameRow{"DECISIONS 697", fileLaw(fileBad), ops, want, true})
	for _, content := range []string{"{\n  \"a\": {\n    \"v\": 1\n  },\n  \"b\": {\n    \"v\": \n", strings.Replace(fileBad, "\"b\"", "\"a\"", 1)} {
		s := open(t, fileLaw(content), nil, "", "d")
		if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops, AllowErrors: true}); !errors.Is(err, edit.ErrNoValue) {
			t.Errorf("API.md E19: Rename in %q: %v, want ErrNoValue", content, err)
		}
	}
	s := open(t, fileLaw(strings.Replace(fileBad, "\"a\"", "\"a b\"", 1)), nil, "", "d")
	refused := []edit.Operation{{Kind: edit.OpRename, Path: "d:ts[\"a b\"]", Key: edit.Key("c")}}
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: refused, AllowErrors: true}); !errors.Is(err, edit.ErrNoValue) {
		t.Errorf("API.md E22: Rename of a key the load refuses: %v, want ErrNoValue", err)
	}
}
