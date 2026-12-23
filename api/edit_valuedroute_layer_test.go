package canon_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// vrLayerFile is the edit layer dev of the EditLayer rows: for a table, it amends a's v and adds aa;
// for a keyed list, whose elements no amend path names (GRAMMAR.md 12), it states nothing.
const vrLayerFile = "d/dev.layer.canon"

// vrLayerText is vrLayerFile's text for a root, a table or a keyed list.
func vrLayerText(r vrRoot) string {
	if r.keyed {
		return "package d\nlayer dev\n"
	}
	return "package d\nlayer dev\n\namend ts {\n  a.v: 9\n  aa: { v: 3 }\n}\n"
}

// vrLayerRows are r's EditLayer rows under variant, dev active and not: each op on a layer-added, a
// layer-amended and a base entry, and the op naming a new key c; the Remove of the layer-added entry's
// line must apply where dev is active and the root has a value (API.md W11, E23; DECISIONS 273).
func vrLayerRows(r vrRoot, variant vrVariant) []vrRow {
	law := vrLaw(r, variant, []vrElem{{"a", "a", 1}, {"b", "b", 2}})
	law[vrLayerFile] = vrLayerText(r)
	classes := map[string]string{"layer-added": "aa", "layer-amended": "a", "base": "b"}
	add := canon.AddEntry("d:ts", canon.Key("c"), canon.Obj{"v": canon.Int(7)})
	if r.keyed {
		classes = map[string]string{"base": "a"}
		add = canon.Add("d:ks", canon.Obj{"k": canon.Str("c"), "v": canon.Int(7)})
	}
	var rows []vrRow
	for _, active := range []bool{true, false} {
		name := fmt.Sprintf("%s, %s, EditLayer dev, active %v: ", r.name, variant, active)
		var ops []vrRow
		for _, class := range slices.Sorted(maps.Keys(classes)) {
			ops = append(ops, vrOn(name+class, law, vrPath(r, classes[class]))...)
		}
		ops = append(ops, vrRow{name: name + "add c", law: law, op: add})
		for _, row := range ops {
			row.editLayer = "dev"
			if active {
				row.layers = []string{"dev"}
			}
			row.applies = active && (variant == vrPlain || variant == vrFiles) && row.op.Kind == canon.OpRemove && row.op.Path == "d:ts.aa"
			rows = append(rows, row)
		}
	}
	return rows
}

// API.md E22, E23, W5, W11; DECISIONS 273, 474, 570, 591: under an EditLayer, AllowErrors or not, each edit is
// refused writing nothing or undone byte for byte, never ErrInternal; a `layer` refusal gives the no-layer way
// out exactly when the op made without the edit layer applies (the lines are literals: no other way out).
func TestEditValuedRouteLayerSweep(t *testing.T) {
	t.Parallel()
	var rows []vrRow
	for _, r := range vrTables {
		for _, v := range []vrVariant{vrPlain, vrFiles, vrPoisoned, vrStable} {
			rows = append(rows, vrLayerRows(r, v)...)
		}
	}
	for _, r := range vrLists {
		for _, v := range []vrVariant{vrPlain, vrFiles} {
			rows = append(rows, vrLayerRows(r, v)...)
		}
	}
	for _, row := range slices.Clone(rows) {
		row.strict = true
		rows = append(rows, row)
	}
	found := make([]vrFound, len(rows))
	each.Row(t, rows, func(row vrRow) string { return row.name }, func(t *testing.T, i int, row vrRow) {
		verdict, problem := vrOutcome(t, row)
		if problem == "" && row.applies && verdict != "applied" {
			problem = verdict + ", want it applied"
		}
		switch {
		case problem != "":
		case verdict == vrNoLayerVerdict:
			problem = vrFollowed(t, row)
		case verdict == vrNoWayVerdict:
			problem = vrWithheld(t, row)
		}
		if problem != "" {
			t.Errorf("API.md E22, W5, %s %s, AllowErrors %v: %s", row.name, row.op.Path, !row.strict, problem)
		}
		found[i] = vrFound{fmt.Sprintf("AllowErrors %v: %s", !row.strict, verdict), problem != ""}
	})
	vrTally(t, found)
}

// vrNoLayerVerdict is a refusal under an edit layer whose way out is to make the edit without one.
const vrNoLayerVerdict = `NotEditable layer "make the edit without an edit layer"`

// vrNoWayVerdict is a `layer` refusal under an edit layer with no way out.
const vrNoWayVerdict = `NotEditable layer ""`

// vrWithheld is "" when row's op, made without the edit layer in the same session and with the row's
// AllowErrors, does not apply: W5 withholds the no-layer way out only from an op that following it would
// not make pass, the re-check and the Undo check included (DECISIONS 474, 591); else what it gave.
func vrWithheld(t *testing.T, row vrRow) string {
	row.editLayer = ""
	if verdict, _ := vrOutcome(t, row); verdict == "applied" {
		return "the way out was withheld, yet without the edit layer the op applies"
	}
	return ""
}

// vrFollowed is "" when row's op, made without the edit layer in the same session and with the row's
// AllowErrors, applies: W5 gives a way out only where following it makes the same op pass, the
// re-check included (DECISIONS 591); else what it gave.
func vrFollowed(t *testing.T, row vrRow) string {
	row.editLayer = ""
	if verdict, problem := vrOutcome(t, row); verdict != "applied" || problem != "" {
		return "the way out is false: without the edit layer, " + verdict + " " + problem
	}
	return ""
}

// API.md E22, E23, N2, N4, W11; DECISIONS 273, 570: the Remove of an entry the edit layer adds to a
// load's root (a `**` glob, aa between a.json and b.json, a single file with @files) applies; its Undo,
// exactly an AddEntry of { v: 3 }, puts the line back and gives every byte back.
func TestEditLayerRemoveAdded(t *testing.T) {
	layer := map[string]string{vrLayerFile: "package d\nlayer dev\n\namend ts {\n  aa: { v: 3 }\n}\n"}
	for _, c := range []struct {
		why, let string
		files    map[string]string
	}{
		{"a ** glob", "let ts: table T = load.dir(\"ts/**/*.json\")", map[string]string{"d/ts/a.json": dirGood}},
		{"aa between a.json and b.json", "let ts: table T = load.dir(\"ts/*.json\")", map[string]string{"d/ts/a.json": dirGood, "d/ts/b.json": dirValid}},
		{"a single file with @files", "@files(\"ts/{id}.json\")\nlet ts: table T = load(\"fl.json\")", map[string]string{"d/fl.json": "{\n  \"a\": {\n    \"v\": 1\n  }\n}\n"}},
	} {
		law := drLaw(c.let, c.files)
		maps.Copy(law, layer)
		law["project.canon"] = "project acme {\n  canon: \"0.2\"\n}\n"
		opts := project(law)
		opts.Layers, opts.EditLayer = []string{"dev"}, "dev"
		p, err := canon.Open("/law", opts)
		if err != nil {
			t.Fatal(err)
		}
		m, _ := opts.FS.(*memFS)
		before := pfTree(m)
		res, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Remove("d:ts.aa")}})
		if err != nil {
			t.Errorf("API.md W11, %s: Remove d:ts.aa: %v; want it applied", c.why, err)
			continue
		}
		if undo, _ := json.Marshal(res.Undo); string(undo) != `[{"op":"addEntry","path":"d:ts","key":"aa","source":"{ v: 3 }"}]` {
			t.Errorf("API.md E23, %s: the Undo %s", c.why, undo)
		}
		if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, Ops: res.Undo}); err != nil {
			t.Errorf("API.md E22, %s: the Undo: %v", c.why, err)
		}
		sameTree(t, "API.md E22, "+c.why+": after the Undo", m, before)
		_ = p.Close()
	}
}
