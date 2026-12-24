package edit_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

const (
	undoRule = "API.md E37, E22: "
	undoA    = `/// A.
package a

/// The top.
const TOP = 9

/// A level.
type Level = Int(1..=99)

/// How rare.
enum Rarity { common, rare }

/// A quest.
record Quest {
  /// Its name.
  name: String

  /// Its level.
  level: Level @json("lvl") // on the wire
  /// Its rarity.
  rarity: Rarity
  /// The next one.
  next: ref quests?

  /// Its label.
  fn label(self) -> String { return "{name} ({level})" }
}

/// The quests.
@files("store/{rarity}/{id}.canon")
let quests: table Quest = {
  intro { name: "First", level: 1, rarity: common, next: hunt }

  second {
    name: "Second" // its name

    level: 2
    rarity: rare
  }
}

/// What the layer changes.
let first: Quest = { name: "Own", level: 1, rarity: common }

/// Xp.
export fn xpFor(level: Int, extra: Int = 0) -> Int {
  if level > 1 {
    let step = level - 1
    return step + extra
  }

  let step = level
  return step * TOP // done
}

emit json { out: "out/", values: [quests] }
`
	undoFR    = "package a\ntranslation fr\n\nQuest.help \"Une quete.\"\n\nQuest.name \"Nom\"\nQuest.level \"Niveau\"\n"
	undoViewA = "package a\n\nview Quest {\n  title \"{name}\"\n\n  subtitle \"{rarity}\"\n}\n"
	undoLayer = "package a\nlayer dev\n\namend first {\n  name: \"Dev\"\n\n  level: 2\n}\n"
	undoEntry = "package a\n\n/// The hunt.\nentry quests.hunt {\n  name: \"Hunt\"\n  level: 5\n\n  rarity: rare\n}\n"
	undoB     = `/// B.
package b

import a { Level, Quest, Rarity, TOP, quests, xpFor }

/// An offer.
record Offer {
  /// Its quest.
  quest: ref quests
  /// Its level.
  level: Level

  /// Its rarity.
  rarity: Rarity
}

/// The offers.
let offers: [Offer] = [{ quest: intro, level: xpFor(level: 1, extra: TOP), rarity: rare }]

/// A quest.
let own: Quest = { name: quests.intro.label(), level: 3, rarity: rare }
`
	undoC = `package c

import a as x
import b

/// Its name.
let named: String = x.quests.intro.name

/// A quest.
let own: x.Quest = { name: b.own.name, level: x.xpFor(level: 3), rarity: common }
`
)

// undoLaw is three packages that name a's declarations by an import list and through an alias, in an entry file, a
// layer, a view, a translation and an @files template.
var undoLaw = map[string]string{
	"law/a/a.canon":               undoA,
	"law/a/a.fr.canon":            undoFR,
	"law/a/a.view.canon":          undoViewA,
	"law/a/dev.layer.canon":       undoLayer,
	"law/a/store/rare/hunt.canon": undoEntry,
	"law/b/b.canon":               undoB,
	"law/c/c.canon":               undoC,
}

// undoRenames are renames of one name of each kind, a local by its position (E27), none making a line pass the formatter's width (E37's exception): a
// name sorted elsewhere in an import list, a reserved translation segment (I18N.md K4), a wire name dropped (E34).
var undoRenames = []struct{ name, to string }{
	{"a:TOP", "zed"},
	{"a:Level", "Tier"},
	{"a:Rarity", "Ab"},
	{"a:Quest", "Zed"},
	{"a:Quest.name", "help"},
	{"a:Quest.level", "lvl"},
	{"a:Quest.level", "tier"},
	{"a:Quest.rarity", "how"},
	{"a:Quest.next", "after"},
	{"a:Quest.label", "text"},
	{"a:quests", "all"},
	{"a:first", "own"},
	{"a:xpFor", "Xp"},
	{"a:xpFor.level", "step2"},
	{"a/a.canon:48:9", "inner"},
	{"a/a.canon:52:7", "outer"},
	{"b:Offer.quest", "of"},
	{"b:own", "mine"},
	{"c:own", "mine"},
}

// undoEnds are the ways a file ends; canonical, in the formatter's layout (FORMATTER.md §4).
var undoEnds = []struct {
	name, end string
	canonical bool
}{
	{"one newline", "\n", true},
	{"a comment", "\n// end\n", true},
	{"comments between blank lines", "\n\n// end\n\n// more\n", true},
	{"a comment on the last line", " // end\n", true},
	{"no newline", "", false},
	{"a blank line", "\n\n", false},
	{"blank lines after a comment", "\n// end\n\n\n", false},
	{"a carriage return", "\r\n", false},
}

// API.md E37, E22, M9, DECISIONS 785 (1): whatever a file ends in, the Undo of a RenameName over three packages gives every
// byte of every file back, but for a file the edit first normalized, which the plan names. E37's other exceptions are a wire
// name's (TestRenameNameWireNameUndo) and a line M5 broke, which no name here makes.
func TestRenameNameUndoBytes(t *testing.T) {
	t.Parallel()
	for _, e := range undoEnds {
		t.Run(e.name, func(t *testing.T) {
			fsys := mapFS{"law/project.canon": file(roleProject)}
			for name, text := range undoLaw { //canon:unordered builds a map
				fsys[name] = file(strings.TrimSuffix(text, "\n") + e.end)
			}
			s := open(t, fsys, nil, "")
			if s.a.Result().Summary.Errors > 0 {
				t.Fatalf("the base: %+v", s.a.Result().List)
			}
			for _, r := range undoRenames {
				plan, _, back := renameUndone(t, s, fsys, edit.Operation{Kind: edit.OpRenameName, Path: r.name, Name: r.to})
				label := r.name + " -> " + r.to
				checkNamed(t, label, plan, e.canonical)
				checkBytesBack(t, label, plan, fsys, back)
			}
		})
	}
}

// checkNamed is API.md M9: the plan names each file it writes that was not in canonical layout, and no other.
func checkNamed(t *testing.T, label string, plan *edit.Plan, canonical bool) {
	t.Helper()
	if len(plan.Changes) == 0 {
		t.Errorf("%s%s: no file written", undoRule, label)
	}
	for _, ch := range plan.Changes {
		if slices.Contains(plan.NotCanonical, ch.Path) == canonical {
			t.Errorf("API.md M9, %s: %s, in canonical layout %v; the plan names %v", label, ch.Path, canonical, plan.NotCanonical)
		}
	}
}

// checkBytesBack is API.md E37: every file of fsys the plan does not name is in back byte for byte.
func checkBytesBack(t *testing.T, label string, plan *edit.Plan, fsys, back mapFS) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(fsys)) {
		got, want := fileText(back, name), fileText(fsys, name)
		if got != want && !slices.Contains(plan.NotCanonical, strings.TrimPrefix(name, "law/")) {
			t.Errorf("%s%s: %s does not come back:\n%q\nwant\n%q", undoRule, label, name, got, want)
		}
	}
}

// renameUndone is the plan of op on s, the session of fsys, the files it leaves, and those its Undo leaves.
func renameUndone(t *testing.T, s session, fsys mapFS, op edit.Operation) (*edit.Plan, mapFS, mapFS) {
	t.Helper()
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
	if err != nil {
		t.Fatalf("%s -> %s: %v", op.Path, op.Name, err)
	}
	after := written(fsys, plan)
	b := open(t, after, nil, "")
	if b.a.Result().Summary.Errors > 0 {
		t.Fatalf("%s -> %s: %+v", op.Path, op.Name, b.a.Result().List)
	}
	undo, err := edit.Apply(context.Background(), b.env, b.snap, edit.Request{Ops: plan.Undo})
	if err != nil || len(undo.NotCanonical) > 0 {
		t.Fatalf("%sthe Undo %+v: %v, normalizes %+v", undoRule, plan.Undo, err, undo)
	}
	return plan, after, written(after, undo)
}
