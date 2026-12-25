package edit_test

import (
	"cmp"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// literalArmSrc has a field whose type a driver computes, two of its branches unions of one ref and literals, a text the
// literal of one of them alone, or a key too (TYPES.md 11, 13.2).
const literalArmSrc = `package d

/// A mark.
record Mark {
  /// Its id.
  id: String
}

/// The marks.
let marks: [Mark] keyed by id = [{ id: "a-b" }, { id: "all" }, { id: "c" }]

/// What a slot holds.
enum Kind { near, far, count }

/// A slot's value.
type Arm(k: Kind) = match k {
  near => ref marks | "all" | "c-d"
  far => ref marks | "all" | "a-b"
  count => Int
}

/// A ref alone.
type Brm(k: Kind) = match k {
  near => ref marks
  far => ref marks
  count => Int
}

/// A slot.
record Slot {
  /// Its driver.
  kind: Kind = near
  /// Computed.
  arm: Arm(kind)?
  /// By mark.
  k: {(ref marks | "all"): Int} = {}
  /// Computed too.
  brm: Brm(kind)?
  /// Several.
  m: {String: Brm(kind)} = {}
  /// In a list.
  l: [Arm(kind)] = []
}

/// The slot.
let slot: Slot = `

// TYPES.md 13.2, API.md E15, E22, M1; DECISIONS 790: a literal of the union a new driver computes stays, where it is one;
// a map's literal key is not the ref of its text; a ref is a literal beside it only in its own branch.
func TestLiteralOfComputedUnion(t *testing.T) {
	t.Parallel()
	whole := func(text string) []edit.Operation { return []edit.Operation{setAt("slot", edit.Source(text))} }
	set := func(field, text string) edit.Operation { return setAt("slot."+field, edit.Source(text)) }
	for _, c := range []besideCase{
		{name: "driver, then value", fields: "kind: count; arm: 4", ops: []edit.Operation{set("kind", "far"), set("arm", `"all"`)}, want: `kind: far; arm: "all"`},
		{name: "the record, its driver given", fields: "kind: count; arm: 4", ops: whole(`{ kind: far, arm: "a-b" }`), want: `kind: far; arm: "a-b"`},
		{name: "the record, its driver a default", fields: "kind: count; arm: 4", ops: whole(`{ arm: "c-d" }`), want: `arm: "c-d"`},
		{name: "a literal both branches have", fields: `kind: far; arm: "all"`, ops: []edit.Operation{set("kind", "near")}, want: `arm: "all"`},
		{name: "a literal the new branch lacks", fields: `arm: "c-d"; k: { all: 1 }`, ops: []edit.Operation{set("kind", "count")}, want: "kind: count; k: { all: 1 }"},
		{name: "a ref another branch has as a literal", fields: `arm: "a-b"`, ops: []edit.Operation{set("arm", `"c"`)}, want: `arm: "c"`},
		{name: "a ref another branch has as a literal, its record", fields: `arm: "a-b"`, ops: whole(`{ kind: count, arm: 1 }`), want: "kind: count; arm: 1"},
		{name: "a map's key, from the ref to the literal", fields: "k: { all: 1 }", ops: []edit.Operation{set("k", `{ "all": 1 }`)}, want: `k: { "all": 1 }`},
	} {
		literalArm(t, c)
	}
}

// TYPES.md 11, API.md E11; DECISIONS 790: a Rename leaves a string in a list whose element type a driver computes, where the
// branch computed reads it as the ref, and refuses one another branch would read as a literal.
func TestRenameInComputedList(t *testing.T) {
	t.Parallel()
	to := []edit.Operation{renameAt("marks[\"c\"]", edit.Key("c-d"))}
	literalArm(t, besideCase{name: "a ref's string", fields: `kind: far; l: ["c", "all"]`, ops: to, want: `kind: far; l: ["c-d", "all"]`})
	near := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(literalArmSrc + besidePlan(`l: ["c", "all"]`))}
	besideRefused(t, "a literal's string", open(t, near, nil, "", "d"), to, besideAt(t, near, "d/d.canon", "  l: [", "c-d"))
}

// literalArm runs c on a slot with its fields: the slot it leaves, then the one its Undo leaves, every value given back.
func literalArm(t *testing.T, c besideCase) {
	t.Helper()
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(literalArmSrc + besidePlan(c.fields))}
	slot := func(fsys mapFS) string {
		_, text, _ := strings.Cut(fileText(fsys, "law/d/d.canon"), "let slot: Slot = ")
		return text
	}
	edited, ok := applied(t, c.name, fs, c.ops)
	if !ok {
		return
	}
	if got := slot(edited.fsys); got != besidePlan(c.want) {
		t.Errorf("TYPES.md 13.2, %s: the slot is\n%swant\n%s", c.name, got, besidePlan(c.want))
	}
	back, ok := applied(t, c.name+", Undo", edited.fsys, asJSON(t, c.name, edited.plan.Undo))
	if !ok {
		return
	}
	sameValues(t, c.name+", Undo", fs, back.fsys)
	if got, want := slot(back.fsys), besidePlan(cmp.Or(c.back, c.fields)); got != want {
		t.Errorf("API.md E22, %s, Undo: the slot is\n%swant\n%s", c.name, got, want)
	}
}

// DECISIONS 496, 790: a record whose computed field names a ref's key a name in scope hides writes it as a string, and is
// refused where that string is a literal of the computed union, as a Set of the field alone is.
func TestHiddenKeyOfComputedType(t *testing.T) {
	t.Parallel()
	const hides = "\n/// Hides.\nlet all: ref marks = \"c\"\n"
	fs := mapFS{"law/project.canon": file(projectCanon), "law/d/d.canon": file(literalArmSrc + besidePlan("kind: count") + hides)}
	for _, c := range []struct{ name, value, want string }{
		{"a ref", "{ brm: all }", "{ brm: \"all\" }"},
		{"a map's value", "{ kind: far, m: { \"x\": all } }", "{ kind: far m: { \"x\": \"all\" } }"},
		{"a ref beside a literal", "{ arm: all }", ""},
		{"a ref beside a literal, its driver given", "{ kind: far, arm: all }", ""},
	} {
		ops := []edit.Operation{setAt("slot", edit.Source(c.value))}
		if c.want == "" {
			besideRefused(t, c.name, open(t, fs, nil, "", "d"), ops, "value")
			continue
		}
		edited, ok := applied(t, c.name, fs, ops)
		if !ok {
			continue
		}
		_, got, _ := strings.Cut(fileText(edited.fsys, "law/d/d.canon"), "let slot: Slot = ")
		if got = strings.Join(strings.Fields(strings.TrimSuffix(got, hides)), " "); got != c.want {
			t.Errorf("DECISIONS 496, %s: the slot is %s, want %s", c.name, got, c.want)
		}
		if back, ok := applied(t, c.name+", Undo", edited.fsys, edited.plan.Undo); ok {
			sameValues(t, c.name+", Undo", fs, back.fsys)
		}
	}
}
