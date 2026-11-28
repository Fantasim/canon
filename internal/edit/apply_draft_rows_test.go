package edit_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
)

// draftRow is an op a judge row refuses an edit for, in a session (layers active, edit layer), Editable's
// and the edit's reason and blocking layer, and a text its Draft writes, "" where the Draft is refused alike.
type draftRow struct {
	name   string
	law    mapFS
	layers []string
	layer  string
	op     edit.Operation
	reason edit.Reason
	by     string
	writes string
}

// draftRows runs each row: Editable and an edit refuse it with its reason and layer; its Draft is planned
// with no Undo and writes its text, or, with no text, is refused with the same reason and layer.
func draftRows(t *testing.T, rows []draftRow) {
	t.Helper()
	for _, c := range rows {
		pkg, _, _ := strings.Cut(c.op.Path, ":")
		s := open(t, c.law, c.layers, c.layer, pkg)
		e, err := s.snap.Editable(resolve(t, fixture{Snapshot: s.snap, files: s.a.Files()}, c.op.Path), c.op.Kind, c.layer)
		if err != nil || e.Mode != edit.ModeNone || e.Reason != c.reason || c.reason == edit.ReasonLayered && e.Layer != c.by {
			t.Errorf("%s: Editable %+v, %v; want %v %q", c.name, e, err, c.reason, c.by)
		}
		_, err = edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{c.op}})
		refusedAs(t, c.name+" as an edit", err, c.reason, c.by)
		plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{c.op}, Draft: true})
		switch {
		case c.writes == "":
			refusedAs(t, c.name+" as a Draft", err, c.reason, c.by)
		case err != nil || plan == nil || plan.Undo != nil || !writesText(plan, c.writes):
			t.Errorf("%s as a Draft: %v, want planned with no Undo, writing %q", c.name, err, c.writes)
		}
	}
}

// refusedAs fails the test unless err is a NotEditableError with reason, naming layer by where layered.
func refusedAs(t *testing.T, name string, err error, reason edit.Reason, by string) {
	t.Helper()
	var ne *edit.NotEditableError
	if !errors.As(err, &ne) || ne.Reason != reason || reason == edit.ReasonLayered && ne.Layer != by {
		t.Errorf("%s: %v, want %v %q", name, err, reason, by)
	}
}

// writesText reports a change of plan whose new bytes hold text.
func writesText(plan *edit.Plan, text string) bool {
	for _, ch := range plan.Changes {
		if strings.Contains(string(ch.After), text) {
			return true
		}
	}
	return false
}

// setCase is a SetCase of path to the case named c with fields.
func setCase(path, c string, fields edit.Obj) edit.Operation {
	return edit.Operation{Kind: edit.OpSetCase, Path: path, Case: c, Value: fields}
}

// keptCaseSrc has a case literal spreading v0 (hs.v) and a field a spread supplies (hd.v), whose cases
// share x, which hot amends on each source.
const keptCaseSrc = `package d

/// A two-case value.
variant V {
  /// A.
  a {
    /// X.
    x: Int = 0
    /// Y.
    y: Int = 0
  }
  /// B.
  b {
    /// X.
    x: Int = 0
    /// Z.
    z: Int = 0
  }
}

/// A holder.
record H {
  /// V.
  v: V = a {}
}

/// The source.
let v0: V.a = a { x: 1, y: 2 }

/// A holder whose v spreads v0.
let hs: H = { v: a { ...v0 } }

/// A holder another spreads.
let base: H = { v: a { x: 1 } }

/// Its v supplied by a spread.
let hd: H = { ...base }
`

var keptCaseLaw = mapFS{
	"law/project.canon":     file(projectCanon),
	"law/d/d.canon":         file(keptCaseSrc),
	"law/d/hot.layer.canon": file("package d\nlayer hot\n\namend v0 {\n  x: 5\n}\n\namend base {\n  v.x: 5\n}\n"),
}

// DECISIONS 474 (clarified), 466, 467, API.md V13, W9, W10, E14: a SetCase beside a spread hot amends is
// `layered` (Editable, an edit); its Draft is planned where it writes no field hot amends, refused alike where
// it writes one, given or kept from the base, as a Set of it and a grow op are (the edit's override hides hot).
func TestDraftSetCaseSpread(t *testing.T) {
	hot := []string{"hot"}
	draftRows(t, []draftRow{
		{"another case, a field", spreadGrowFS(), hot, "", setCase("d:derived.sh", "square", edit.Obj{"side": edit.Int(4)}), edit.ReasonLayered, "hot", "sh: square { side: 4 }"},
		{"its case, a field, hot's field given", spreadGrowFS(), hot, "", setCase("d:derived.sh", "circle", edit.Obj{"r": edit.Int(7)}), edit.ReasonLayered, "hot", ""},
		{"another case, beside the spread", spreadGrowFS(), hot, "", setCase("d:cs.sh", "square", edit.Obj{"side": edit.Int(4)}), edit.ReasonLayered, "hot", "{ sh: square { side: 4 } }"},
		{"its case, hot's field given, beside the spread", spreadGrowFS(), hot, "", setCase("d:cs.sh", "circle", edit.Obj{"r": edit.Int(7)}), edit.ReasonLayered, "hot", ""},
		{"another case, beside a stated field", spreadGrowFS(), hot, "", setCase("d:cr.sh", "square", edit.Obj{"side": edit.Int(4)}), edit.ReasonLayered, "hot", "{ sh: square { side: 4 } }"},
		{"across packages", spreadGrowFS(), hot, "", setCase("e:ed.sh", "square", edit.Obj{"side": edit.Int(4)}), edit.ReasonLayered, "hot", "sh: square { side: 4 }"},
		{"its case, a field, r written from the base", spreadGrowFS(), hot, "", setCase("d:derived.sh", "circle", edit.Obj{"tags": edit.Source(`["z"]`)}), edit.ReasonLayered, "hot", ""},
		{"a grow op beside the spread", spreadGrowFS(), hot, "", edit.Operation{Kind: edit.OpAdd, Path: "d:cs.sh.tags", Value: edit.Str("n")}, edit.ReasonLayered, "hot", ""},
		{"another case keeping x, beside the spread", keptCaseLaw, hot, "", setCase("d:hs.v", "b", edit.Obj{"z": edit.Int(3)}), edit.ReasonLayered, "hot", ""},
		{"another case, x given, beside the spread", keptCaseLaw, hot, "", setCase("d:hs.v", "b", edit.Obj{"x": edit.Int(7), "z": edit.Int(3)}), edit.ReasonLayered, "hot", ""},
		{"its case, y given, beside the spread", keptCaseLaw, hot, "", setCase("d:hs.v", "a", edit.Obj{"y": edit.Int(4)}), edit.ReasonLayered, "hot", "a { ...v0, y: 4 }"},
		{"another case leaving x, a field", keptCaseLaw, hot, "", setCase("d:hd.v", "b", edit.Obj{"z": edit.Int(3)}), edit.ReasonLayered, "hot", ""},
		{"another case, x given, a field", keptCaseLaw, hot, "", setCase("d:hd.v", "b", edit.Obj{"x": edit.Int(7), "z": edit.Int(3)}), edit.ReasonLayered, "hot", ""},
		{"its case keeping x, a field", keptCaseLaw, hot, "", setCase("d:hd.v", "a", edit.Obj{"y": edit.Int(4)}), edit.ReasonLayered, "hot", ""},
		{"its case, x given, a field", keptCaseLaw, hot, "", setCase("d:hd.v", "a", edit.Obj{"x": edit.Int(6)}), edit.ReasonLayered, "hot", ""},
	})
}

// DECISIONS 273, 474 (clarified), API.md W5, W11, W11a, V13: through an inactive edit layer, a new line's
// AddEntry, a Set over a line of an unseen entry and a list element's Remove in a line are `layer` for their
// Undo alone, their Drafts planned; a record field's Remove there is the edit's own `layer`, the Draft's too.
func TestDraftInactiveLayerRows(t *testing.T) {
	draftRows(t, []draftRow{
		{"AddEntry, a new line", wayLaw, nil, "zz", wayOp(edit.OpAddEntry, "a:tb"), edit.ReasonLayer, "", "y: { v: 3 }"},
		{"Set over a line of an unseen entry", mapLines, nil, "dev", edit.Operation{Kind: edit.OpSet, Path: "p:stacked.weights", Value: edit.Source(`{ "b": 2 }`)}, edit.ReasonLayer, "", `weights: { "b": 2 }`},
		{"Remove of a list element in a line", wayLaw, nil, "dl", wayOp(edit.OpRemove, "a:r.lst[0]"), edit.ReasonLayer, "", "lst: []"},
		{"Remove of a record field in a line", wayLaw, nil, "dl", wayOp(edit.OpRemove, "a:r.lst[0].v"), edit.ReasonLayer, "", ""},
	})
}

// listExprLaw is wayLaw with a layer whose line's list holds an expression beside a literal element.
func listExprLaw() mapFS {
	law := maps.Clone(wayLaw)
	law["law/a/lq.layer.canon"] = file("package a\nlayer lq\n\namend r {\n  lst: [{ v: 2 }, me()]\n}\n")
	return law
}

// API.md 7.2, W11, W11a, E22, V13 (DECISIONS 273, 462, 474 clarified): a Set of a nested expression, a Remove
// beside one, a Set, AddEntry or Reset beside a line's spread, an op whose Undo's Set another layer refuses:
// Undo-only, Drafts planned; a Remove the spread supplies, a Reset of a base value no literal states: refused alike.
func TestDraftActiveLayerUndoRows(t *testing.T) {
	stack := []string{"lx", "dev"}
	draftRows(t, []draftRow{
		{"Set of a nested expression", wayLaw, []string{"fx"}, "fx", setTo("a:r.w.e", "{ v: 3 }"), edit.ReasonComputed, "", "w: { e: { v: 3 } }"},
		{"Set of a nested call", wayLaw, []string{"sx"}, "sx", setTo("a:r.w.sub", "{ two { v: 4 } }"), edit.ReasonComputed, "", "two { v: 4 }"},
		{"Set beside the line's spread", spreadLineLaw(), []string{"ws"}, "ws", setTo("a:r.w.e", "{ v: 3 }"), edit.ReasonComputed, "", "w: { ...w0, e: { v: 3 } }"},
		{"AddEntry beside the line's spread", spreadLineLaw(), []string{"ws"}, "ws", wayOp(edit.OpAddEntry, "a:r.w.sub"), edit.ReasonComputed, "", "    sub: {\n      one { v: 1 }\n      y { v: 3 }\n    }"},
		{"Reset beside the line's spread", spreadLineLaw(), []string{"ws"}, "ws", wayOp(edit.OpReset, "a:r.w.e"), edit.ReasonComputed, "", "w: { ...w0, e: { v: 1 } }"},
		{"Remove of an entry the line's spread supplies", spreadLineLaw(), []string{"ws"}, "ws", wayOp(edit.OpRemove, "a:r.w.sub[one]"), edit.ReasonComputed, "", ""},
		{"Remove beside an expression", listExprLaw(), []string{"lq"}, "lq", wayOp(edit.OpRemove, "a:r.lst[0]"), edit.ReasonComputed, "", "lst: [me()]"},
		{"Set whose Undo lx blocks", mapLines, stack, "dev", edit.Operation{Kind: edit.OpSet, Path: "p:stacked.weights", Value: edit.Source(`{ "b": 2 }`)}, edit.ReasonLayered, "lx", `weights: { "b": 2 }`},
		{"Reset whose Undo lx blocks", mapLines, stack, "dev", edit.Operation{Kind: edit.OpReset, Path: `p:stacked.weights["zz"]`}, edit.ReasonLayered, "lx", "amend loaded {\n  weights[\"a\"]: 5\n}\n\namend src"},
		{"Reset of a base value no literal states", wayLaw, []string{"rl"}, "rl", wayOp(edit.OpReset, "a:r.g.rg"), edit.ReasonComputed, "", ""},
		{"Reset of a base value no literal states, inactive", wayLaw, nil, "rl", wayOp(edit.OpReset, "a:r.g.rg"), edit.ReasonComputed, "", ""},
	})
}

// spreadLineLaw is wayLaw with a layer whose line spreads w0 into r.w.
func spreadLineLaw() mapFS {
	law := maps.Clone(wayLaw)
	law["law/a/w0.canon"] = file("package a\n\n/// A W.\nlet w0: W = { e: { v: 5 } }\n")
	law["law/a/ws.layer.canon"] = file("package a\nlayer ws\n\namend r {\n  w: { ...w0 }\n}\n")
	return law
}

// draftVerdict is op's verdict as a Draft under hot: "planned", or its NotEditableError's reason and layer.
func draftVerdict(t *testing.T, law mapFS, op edit.Operation) string {
	t.Helper()
	s := open(t, law, []string{"hot"}, "", "d")
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, Draft: true})
	var ne *edit.NotEditableError
	switch {
	case err == nil:
		return "planned"
	case errors.As(err, &ne):
		return parityReasons[ne.Reason] + " " + ne.Layer
	}
	return err.Error()
}

// DECISIONS 466, 474 (clarified), API.md W9, E14, V13: a Draft SetCase is judged as the Set of the field it
// writes (same bytes, same verdict): a given field hot amends through the spread is `layered` both ways.
func TestDraftSetCaseAsSet(t *testing.T) {
	for _, c := range []struct {
		law          mapFS
		setCase, set edit.Operation
		want         string
	}{
		{keptCaseLaw, setCase("d:hs.v", "a", edit.Obj{"x": edit.Int(7)}), setTo("d:hs.v.x", "7"), "layered hot"},
		{keptCaseLaw, setCase("d:hd.v", "a", edit.Obj{"x": edit.Int(6)}), setTo("d:hd.v.x", "6"), "layered hot"},
		{spreadGrowFS(), setCase("d:cs.sh", "circle", edit.Obj{"r": edit.Int(7)}), setTo("d:cs.sh.r", "7"), "layered hot"},
		{spreadGrowFS(), setCase("d:derived.sh", "circle", edit.Obj{"r": edit.Int(7)}), setTo("d:derived.sh.r", "7"), "layered hot"},
		{keptCaseLaw, setCase("d:hs.v", "a", edit.Obj{"y": edit.Int(4)}), setTo("d:hs.v.y", "4"), "planned"},
	} {
		if sc, st := draftVerdict(t, c.law, c.setCase), draftVerdict(t, c.law, c.set); sc != c.want || st != c.want {
			t.Errorf("%s: Draft SetCase %q, Draft Set %q; want both %q", c.setCase.Path, sc, st, c.want)
		}
	}
}

// API.md 7.2, W11, W11a, V13 (DECISIONS 273, 474 clarified): a Set replacing a line below the path that no
// Source states (a call, a load) is `computed` for an edit, its Undo unable to write the line back; its Draft,
// the edit layer active or not, writes the one new line and touches no data file.
func TestDraftSetOverUnstatedLine(t *testing.T) {
	op := setTo("a:r.w", "{ e: { v: 3 } }")
	for _, below := range []string{"mk2()", `load("s.json")`} {
		law := maps.Clone(wayLaw)
		law["law/a/lb.layer.canon"] = file("package a\nlayer lb\n\namend r {\n  w.sub: " + below + "\n}\n")
		for _, layers := range [][]string{{"lb"}, nil} {
			s := open(t, law, layers, "lb", "a")
			_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
			refusedAs(t, below+" as an edit", err, edit.ReasonComputed, "")
			plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, Draft: true})
			want := "package a\nlayer lb\n\namend r {\n  w: {\n    e: { v: 3 }\n  }\n}\n"
			if err != nil || plan.Undo != nil || len(plan.Changes) != 1 || string(plan.Changes[0].After) != want {
				t.Errorf("%s under %v as a Draft: %v, %+v; want only the layer file, %q", below, layers, err, plan, want)
			}
		}
	}
}
