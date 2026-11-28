package edit_test

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// draftRemoved is a Remove the judge refuses for its Undo alone (removeWay), and the way out it prints.
type draftRemoved struct {
	law mapFS
	op  edit.Operation
	way string
}

// API.md V13, N1, N4, W5 (DECISIONS 474, 583, 591): Editable and an edit refuse each Remove `order` with
// its way out, its Undo could not re-add the element; a Draft of it, which builds no Undo, is planned.
func TestDraftDirRemoveNotRefused(t *testing.T) {
	for _, c := range []draftRemoved{
		{placeLaw, wayOp(edit.OpRemove, "d:ts.a"), edit.WayFiles},
		{placeLaw, wayOp(edit.OpRemove, "d:us.a"), edit.WayFiles},
		{placeLaw, wayOp(edit.OpRemove, "d:ks[a]"), edit.WayFiles},
		{placeLaw, wayOp(edit.OpRemove, "d:ls[0]"), edit.WayLoad},
		{placeLaw, wayOp(edit.OpRemove, "d:xs[0]"), edit.WayLoad},
		{placeLaw, wayOp(edit.OpRemove, "d:r.sub.a"), edit.WayLoad},
		{placeUndoLaw, wayOp(edit.OpRemove, "d:ss.a"), edit.WayOneFile},
		{placeUndoLaw, wayOp(edit.OpRemove, "d:ks[z]"), edit.WayPathOrder},
		{placeUndoLaw, wayOp(edit.OpRemove, "d:fs[a]"), edit.WayPathOrder},
	} {
		got := askWay(t, c.law, nil, "", c.op)
		if got.editReason != edit.ReasonOrder || got.applyReason != edit.ReasonOrder || got.editWay != c.way || got.applyWay != c.way {
			t.Errorf("%s: Editable %d %q, Apply %d %q; want order %q", c.op.Path, got.editReason, got.editWay, got.applyReason, got.applyWay, c.way)
		}
		draftPlanned(t, c.law, c.op)
	}
}

// draftPlanned fails the test unless op, as a Draft on law, is planned, writes a change, and has no Undo.
func draftPlanned(t *testing.T, law mapFS, op edit.Operation) {
	t.Helper()
	s := open(t, law, nil, "", "d")
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, Draft: true})
	if err != nil || plan == nil || len(plan.Changes) == 0 || plan.Undo != nil {
		t.Errorf("%s as a Draft: %v, want planned with no Undo", op.Path, err)
	}
}

// staticLaw is jobNoneSrc's items without a value: bad's job is no Job (a static finding, DECISIONS 508);
// two has no job.
var staticLaw = mapFS{
	"law/project.canon":            file(projectCanon),
	"law/d/d.canon":                file(jobNoneSrc),
	"law/d/items/KNIGHT/one.canon": file("package d\n\n/// One.\nentry items.one { job: KNIGHT }\n"),
	"law/d/items/any/two.canon":    file("package d\n\n/// Two.\nentry items.two {}\n"),
	"law/d/items/any/bad.canon":    file("package d\n\n/// Bad.\nentry items.bad { job: 5 }\n"),
}

// API.md N2, E19, E22, V13 (DECISIONS 508, 570): on a root with no value, a Remove of an entry its @files
// template cannot place is `order` with the way out, nothing written, as on a valued root; the entry held in
// error removes, its Undo leaving it out; a Draft of the refused Remove is planned.
func TestStaticFilesRemove(t *testing.T) {
	two := wayOp(edit.OpRemove, "d:items.two")
	for _, allow := range []bool{false, true} {
		s := open(t, staticLaw, nil, "", "d")
		plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{two}, AllowErrors: allow})
		var ne *edit.NotEditableError
		if !errors.As(err, &ne) || ne.Reason != edit.ReasonOrder || ne.Detail != edit.WayFix || plan != nil {
			t.Errorf("AllowErrors %v: %v, want order %q, nothing written", allow, err, edit.WayFix)
		}
	}
	s := open(t, staticLaw, nil, "", "d")
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{wayOp(edit.OpRemove, "d:items.bad")}})
	if err != nil || len(plan.Undo) != 0 {
		t.Errorf("held in error: %v, want removed with no Undo", err)
	}
	draftPlanned(t, staticLaw, two)
}

// API.md V13, N4, E19 (DECISIONS 474, 508, 591): on a load.dir with no value, a Remove whose Undo N4
// could not place is refused `order` with the way out; as a Draft, which builds no Undo, it is planned.
func TestDraftStaticDirRemove(t *testing.T) {
	law := maps.Clone(placeLaw)
	law["law/d/ts/x/b.json"] = file("{\n  \"v\": \"x\"\n}\n") // no Int: ts has no value
	op := wayOp(edit.OpRemove, "d:ts.a")
	s := open(t, law, nil, "", "d")
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
	var ne *edit.NotEditableError
	if !errors.As(err, &ne) || ne.Reason != edit.ReasonOrder || ne.Detail != edit.WayFiles {
		t.Errorf("an edit: %v, want order %q", err, edit.WayFiles)
	}
	draftPlanned(t, law, op)
}

// API.md V13, E19 (DECISIONS 474, 508): on a root with no value, a Remove whose old text is no literal an
// inverse can carry (an expression) keeps the root's refusal as an edit; as a Draft, which builds no Undo,
// it is planned.
func TestDraftStaticExprRemove(t *testing.T) {
	law := maps.Clone(staticLaw)
	law["law/d/items/any/calc.canon"] = file("package d\n\n/// Calc.\nentry items.calc { job: KNIGHT, target: \"a\" + \"b\" }\n")
	op := wayOp(edit.OpRemove, "d:items.calc")
	s := open(t, law, nil, "", "d")
	if _, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}}); !errors.Is(err, edit.ErrNoValue) {
		t.Errorf("an edit: %v, want the root's ErrNoValue", err)
	}
	draftPlanned(t, law, op)
}
