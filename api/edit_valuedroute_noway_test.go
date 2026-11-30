package canon_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// vrRootNamed is the sweep root named name, a table or a keyed list.
func vrRootNamed(t *testing.T, name string) vrRoot {
	t.Helper()
	roots := slices.Concat(vrTables, vrLists)
	i := slices.IndexFunc(roots, func(r vrRoot) bool { return r.name == name })
	if i < 0 {
		t.Fatalf("no sweep root %s", name)
	}
	return roots[i]
}

// vrLayerRow is the EditLayer row of root under variant, dev active or not, named what.
func vrLayerRow(t *testing.T, root string, variant vrVariant, active bool, what string) vrRow {
	t.Helper()
	suffix := fmt.Sprintf("active %v: %s", active, what)
	for _, row := range vrLayerRows(vrRootNamed(t, root), variant) {
		if strings.HasSuffix(row.name, suffix) {
			return row
		}
	}
	t.Fatalf("no row %s, %s, %s", root, variant, suffix)
	return vrRow{}
}

// vrNoWay is a `layer` refusal with no way out: the same op without the edit layer does not pass.
const vrNoWay = `NotEditable layer ""`

// API.md W5; DECISIONS 462, 583, 591: under an edit layer, "make the edit without an edit layer" is
// given only where the same op, made without it in the same session, passes Apply's whole judge: not
// where the new key's file is one the glob misses (N4, E11), nor where an active layer's line blocks it.
func TestEditNoLayerWayChecked(t *testing.T) {
	for _, c := range []struct {
		root    string
		variant vrVariant
		active  bool
		what    string
	}{
		{"ts/[ab]*.json", vrPlain, true, "base, rename to c"}, {"ts/[ab]*.json", vrPlain, false, "base, rename to c"},
		{"ts/[ab]*.json", vrFiles, true, "base, rename to c"}, {"ts/[ab]*.json", vrFiles, false, "base, rename to c"},
		{"ts/[ab]*.json", vrPlain, true, "layer-amended, rename to c"}, {"ts/[ab]*.json", vrPlain, false, "layer-amended, rename to c"},
		{"ts/[ab]*.json", vrFiles, true, "layer-amended, rename to c"}, {"ts/[ab]*.json", vrFiles, false, "layer-amended, rename to c"},
		{"ks/[ab]*.json", vrFiles, true, "base, rename to c"}, {"ks/[ab]*.json", vrFiles, false, "base, rename to c"},
		{"ts/[ab]*.json", vrPlain, false, "add c"}, {"ts/[ab]*.json", vrFiles, false, "add c"}, {"ts/[ab]*.json", vrStable, false, "add c"},
		{"ks/[ab]*.json", vrPlain, true, "add c"}, {"ks/[ab]*.json", vrPlain, false, "add c"},
		{"ks/[ab]*.json", vrFiles, true, "add c"}, {"ks/[ab]*.json", vrFiles, false, "add c"},
		{"*.json", vrPlain, true, "layer-amended, remove"}, {"*.json", vrFiles, true, "layer-amended, remove"},
		{"ts/*.json", vrPlain, true, "layer-amended, remove"}, {"ts/*.json", vrFiles, true, "layer-amended, remove"},
		{"ts/**/*.json", vrFiles, true, "layer-amended, remove"}, {"ts/[ab]*.json", vrPlain, true, "layer-amended, remove"},
		{"ts/[ab]*.json", vrFiles, true, "layer-amended, remove"}, {"ts/?.json", vrPlain, true, "layer-amended, remove"},
		{"ts/?.json", vrFiles, true, "layer-amended, remove"}, {"ts/*", vrPlain, true, "layer-amended, remove"},
		{"ts/*", vrFiles, true, "layer-amended, remove"}, {"fl.json", vrPlain, true, "layer-amended, remove"},
	} {
		row := vrLayerRow(t, c.root, c.variant, c.active, c.what)
		if verdict, problem := vrOutcome(t, row); verdict != vrNoWay || problem != "" {
			t.Errorf("API.md W5, %s %s: %s %s; want %s", row.name, row.op.Path, verdict, problem, vrNoWay)
		}
	}
}

// API.md W5, E11; DECISIONS 591: a Rename in a single file with @files passes without the edit layer
// (TestEditRenameOneFile), so under one its way out is given, and followed, the Rename applies.
func TestEditNoLayerWayGiven(t *testing.T) {
	for _, active := range []bool{true, false} {
		for _, what := range []string{"base, rename to c", "layer-amended, rename to c"} {
			row := vrLayerRow(t, "fl.json", vrFiles, active, what)
			verdict, problem := vrOutcome(t, row)
			if problem == "" && verdict == vrNoLayerVerdict {
				problem = vrFollowed(t, row)
			}
			if verdict != vrNoLayerVerdict || problem != "" {
				t.Errorf("API.md W5, %s %s: %s %s; want %s, followed", row.name, row.op.Path, verdict, problem, vrNoLayerVerdict)
			}
		}
	}
}

// API.md E11, E23, N1, N8: a table a single file reads, with @files, renames a member's key in its one
// file, AllowErrors or not, no file renamed (the file is no template's path for the old key), and the
// Undo renames it back, every byte; a keyed list there likewise (a pin: it renamed no file before).
func TestEditRenameOneFile(t *testing.T) {
	table := drLaw("@files(\"ts/{id}.json\")\nlet ts: table T = load(\"fl.json\")", map[string]string{"d/fl.json": "{\n  \"a\": {\n    \"v\": 1\n  },\n  \"b\": {\n    \"v\": 2\n  }\n}\n"})
	keyed := vrKeyed("@files(\"ks/{id}.json\")\nlet ks: [K] keyed by k = load(\"fl.json\")", map[string]string{"d/fl.json": "[\n  " + strings.ReplaceAll(strings.TrimSuffix(vrKFile("a", "1"), "\n"), "\n", "\n  ") + "\n]\n"})
	for _, c := range []struct {
		why, path, undo string
		law             map[string]string
		after           string
	}{
		{"a table", "d:ts.b", `[{"op":"rename","path":"d:ts.c","key":"b"}]`, table, "{\n  \"a\": {\n    \"v\": 1\n  },\n  \"c\": {\n    \"v\": 2\n  }\n}\n"},
		{"a keyed list", "d:ks[a]", `[{"op":"rename","path":"d:ks[c]","key":"a"}]`, keyed, "[\n  {\n    \"k\": \"c\",\n    \"v\": 1\n  }\n]\n"},
	} {
		for _, allow := range []bool{false, true} {
			p, m := openEdit(t, c.law)
			before := pfTree(m)
			res, err := p.Edit(context.Background(), canon.Edit{AllowErrors: allow, Ops: []canon.Op{canon.Rename(c.path, canon.Key("c"))}})
			if err != nil || !res.Applied {
				t.Errorf("API.md E11, %s, AllowErrors %v: Rename %s: %+v, %v; want it applied", c.why, allow, c.path, res, err)
				continue
			}
			after := pfTree(m)
			if undo, _ := json.Marshal(res.Undo); string(undo) != c.undo || after["/law/d/fl.json"] != c.after || len(after) != len(before) {
				t.Errorf("API.md E11, %s: Undo %s, d/fl.json %q, %d files (was %d); want %s, %q", c.why, undo, after["/law/d/fl.json"], len(after), len(before), c.undo, c.after)
			}
			if _, err := p.Edit(context.Background(), canon.Edit{Base: res.Revision, AllowErrors: allow, Ops: res.Undo}); err != nil {
				t.Errorf("API.md E22, %s: the Undo: %v", c.why, err)
			}
			sameTree(t, "API.md E22, "+c.why+": after the Undo", m, before)
		}
	}
}

// vrRefLaw is package d whose table tb holds one and two, a ref r naming one, and an empty layer dev.
func vrRefLaw() map[string]string {
	src := dirRecord + "let tb: table T = {\n  one { v: 1 }\n  two { v: 2 }\n}\n\n/// R.\nlet r: ref tb = one\n"
	return map[string]string{"project.canon": "project acme {\n  canon: \"0.2\"\n}\n", "d/d.canon": src, vrLayerFile: "package d\nlayer dev\n"}
}

// API.md W5, E18, E19; DECISIONS 591: the no-layer way out of a Remove whose ref the re-check would
// then find broken: without AllowErrors none is given, since that op without the layer is rejected;
// with AllowErrors it is given and, followed with AllowErrors, the Remove applies.
func TestEditNoLayerWayRecheck(t *testing.T) {
	for _, active := range []bool{true, false} {
		row := vrRow{name: fmt.Sprintf("dev active %v", active), law: vrRefLaw(), op: canon.Remove("d:tb.one"), editLayer: "dev"}
		if active {
			row.layers = []string{"dev"}
		}
		strict := row
		strict.strict = true
		if verdict, problem := vrOutcome(t, strict); verdict != vrNoWay || problem != "" {
			t.Errorf("API.md W5, %s, AllowErrors off: %s %s; want %s", row.name, verdict, problem, vrNoWay)
		}
		if followed := vrFollowed(t, strict); followed == "" {
			t.Errorf("API.md E19, %s: the Remove without the edit layer and AllowErrors applies; want it rejected", row.name)
		}
		verdict, problem := vrOutcome(t, row)
		if problem == "" {
			problem = vrFollowed(t, row)
		}
		if verdict != vrNoLayerVerdict || problem != "" {
			t.Errorf("API.md W5, %s, AllowErrors on: %s %s; want %s, followed", row.name, verdict, problem, vrNoLayerVerdict)
		}
	}
}
