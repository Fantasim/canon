package edit_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/value"
)

// amendHeadFS has top-level lets of every collection kind, each the last field of its records a
// weight w, and a dev layer whose lines start with a key or a position.
var amendHeadFS = mapFS{
	"law/project.canon": file("project acme {\n  canon: \"0.2\"\n}\n"),
	"law/a/a.canon": file("package a\n\nenum Kind { a, b }\n\nrecord E {\n  k: Kind\n  w: Int = 0\n}\n\n" +
		"record N {\n  n: Int\n  w: Int = 0\n}\n\nrecord T {\n  w: Int = 0\n}\n\n" +
		"let es: [E] keyed by k = [{ k: a }, { k: b }]\n\nlet ns: [N] keyed by n = [{ n: 3 }, { n: -1 }]\n\n" +
		"let xs: [T] = [{}, {}]\n\nlet tb: table T = { x {}, and {} }\n\nlet m: {String: Int} = { \"k\": 1 }\n"),
	"law/a/dev.layer.canon": file("package a\nlayer dev\n\namend es {\n  [b].w: 1\n}\n\namend ns {\n  [-1].w: 2\n  [3].w: 3\n}\n\n" +
		"amend xs {\n  [#1].w: 4\n}\n\namend tb {\n  [\"and\"].w: 5\n}\n\namend m {\n  [\"k\"]: 6\n  [\"new\"]: 7\n}\n"),
}

// EVALUATION.md 9.2, 9.3, DECISIONS 563 (D-AMENDHEAD): a line starting with `[k]` or `[#n]` amends
// the element or entry it names of a top-level enum- or Int-keyed list, plain list, table or map,
// and a last `[k]` on a map adds the key at the end; without the layer, the base values stay.
func TestAmendHeadApplies(t *testing.T) {
	cases := []struct {
		let        string
		with, base []int64
	}{
		{"es", []int64{0, 1}, []int64{0, 0}},
		{"ns", []int64{3, 2}, []int64{0, 0}},
		{"xs", []int64{0, 4}, []int64{0, 0}},
		{"tb", []int64{0, 5}, []int64{0, 0}},
		{"m", []int64{6, 7}, []int64{1}},
	}
	for _, layers := range [][]string{{"dev"}, nil} {
		s := open(t, amendHeadFS, layers, "", "a")
		for _, f := range s.a.Bag("a").Findings() {
			if f.Severity != diag.Error {
				continue
			}
			t.Errorf("layers %v: %s %s, want none", layers, f.Code, f.Message)
		}
		for _, c := range cases {
			v, ok := s.a.Force(eval.Root{Pkg: "a", Name: c.let})
			if !ok {
				t.Fatalf("layers %v: %s does not evaluate", layers, c.let)
			}
			want := c.base
			if layers != nil {
				want = c.with
			}
			if got := weights(v); !slices.Equal(got, want) {
				t.Errorf("layers %v: %s weighs %v, want %v", layers, c.let, got, want)
			}
		}
	}
}

// weights are the Ints of map v's values, or the last field of each record v's list or table holds.
func weights(v value.Value) []int64 {
	var elems []value.Value
	switch x := v.(type) {
	case *value.List:
		elems = x.Elems
	case *value.Table:
		for _, e := range x.Entries {
			elems = append(elems, e)
		}
	case *value.Map:
		elems = x.Vals
	}
	var out []int64
	for _, e := range elems {
		if r, isRec := e.(*value.Record); isRec {
			e = r.Fields[len(r.Fields)-1]
		}
		if n, isInt := e.(*value.Int); isInt {
			out = append(out, n.V)
		}
	}
	return out
}

// API.md 6.4, W11, E18, E22 (DECISIONS 563, D-AMENDHEAD; GRAMMAR.md 3.1 rule 3): a Set under an edit
// layer whose first step is a key no amend line starts with bare writes it as a key segment, which
// re-checks clean with the layer and without it, and whose Undo gives the files back.
func TestAmendHeadKeySegmentWritten(t *testing.T) {
	cases := []struct{ path, line string }{
		{"a:es[a].w", "[a].w: 9"},
		{"a:ns[-1].w", "[-1].w: 9"},
		{"a:xs[0].w", "[0].w: 9"},
		{"a:tb.and.w", `["and"].w: 9`},
		{`a:m["k"]`, `["k"]: 9`},
	}
	base := maps.Clone(amendHeadFS)
	base["law/a/dev.layer.canon"] = file("package a\nlayer dev\n\namend tb {\n  x.w: 1\n}\n")
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			got := kwLayerWritten(t, base, edit.Operation{Kind: edit.OpSet, Path: c.path, Value: edit.Int(9)})
			if !strings.Contains(got, c.line) {
				t.Errorf("dev.layer.canon holds:\n%s\nwant the line %s", got, c.line)
			}
		})
	}
}

// API.md 6.4, W11, E18, E22 (DECISIONS 563, D-AMENDHEAD): the edits the first-step rule refused
// before are written as a line starting with a key segment, into an active edit layer, an inactive
// one or a new file; each re-checks clean with that layer and without it, and its Undo applies.
func TestAmendHeadLiftedRefusals(t *testing.T) {
	t.Parallel()
	set := func(path string, v edit.Lit) edit.Operation {
		return edit.Operation{Kind: edit.OpSet, Path: path, Value: v}
	}
	cases := []struct {
		fsys           mapFS
		pkg, editLayer string
		layers         []string
		op             edit.Operation
		file, line     string
	}{
		{keyedLine, "k", "dev", []string{"dev"}, set(`k:items["a b"].n`, edit.Int(5)), "law/k/dev.layer.canon", `["a b"].n: 5`},
		{keyedLine, "k", "dev", []string{"dev"}, set("k:tones[red].n", edit.Int(5)), "law/k/dev.layer.canon", "[red].n: 5"},
		{keyedLine, "k", "dev", []string{"dev"}, set(`k:items["a b"]`, edit.Source(`{ id: "a b", n: 5 }`)), "law/k/dev.layer.canon", `["a b"]: { id: "a b", n: 5 }`},
		{refKeyLaw, "a", "dev", []string{"dev"}, set("a:ds[x].w", edit.Int(5)), refKeyLayerFile, "[x].w: 5"},
		{refKeyLaw, "a", "dev", []string{"dev"}, set("a:dds[x].w", edit.Int(5)), refKeyLayerFile, "[x].w: 5"},
		{refKeyLaw, "a", "dev", []string{"dev"}, set("a:cs[x].w", edit.Int(5)), refKeyLayerFile, "[x].w: 5"},
		{law, "a", "lc", nil, set("a:byColor[red]", edit.Int(5)), "law/a/lc.layer.canon", "[red]: 5"},
		{law, "a", "dev", []string{"dev"}, set("a:mixed[1]", edit.Int(5)), "law/a/dev.layer.canon", "[1]: 5"},
		{law, "a", "stage", []string{"dev"}, set("a:rows[7].label", edit.Str("x")), "law/a/stage.layer.canon", `[7].label: "x"`},
		{law, "a", "work", []string{"dev"}, set("a:rows[7].label", edit.Str("x")), "law/a/work.layer.canon", `[7].label: "x"`},
	}
	for _, c := range cases {
		t.Run(c.editLayer+" "+c.op.Path, func(t *testing.T) {
			s := open(t, c.fsys, c.layers, c.editLayer, c.pkg)
			plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{c.op}})
			if err != nil {
				t.Fatalf("%v: %v, want it written (DECISIONS 563)", c.op.Path, err)
			}
			after := written(c.fsys, plan)
			if got := fileText(after, c.file); !strings.Contains(got, c.line) {
				t.Errorf("%s holds:\n%s\nwant the line %s", c.file, got, c.line)
			}
			for _, layers := range [][]string{{c.editLayer}, nil} {
				for _, f := range open(t, after, layers, "", c.pkg).a.Bag(c.pkg).Findings() {
					if f.Severity == diag.Error {
						t.Errorf("layers %v: after the edit (API.md E18): %s %s", layers, f.Code, f.Message)
					}
				}
			}
			checkUndo(t, goldenCase{fsys: c.fsys, pkgs: []string{c.pkg}, layers: c.layers, editLayer: c.editLayer}, []edit.Operation{c.op}, plan)
		})
	}
}

// API.md E11, E18, E22 (DECISIONS 310, 484, 563): a Rename rewrites a line's first key segment in its
// form, whatever the new key, in a layer active or not; the rest of the line is kept, the result
// re-checks clean with the layer and without it, and its Undo restores the files.
func TestAmendHeadRename(t *testing.T) {
	fsys := maps.Clone(amendHeadFS)
	fsys["law/a/dev.layer.canon"] = file("package a\nlayer dev\n\namend ns {\n  [3].w: 1\n  [-1].w: 2\n}\n")
	cases := []struct {
		op   edit.Operation
		line string
	}{
		{edit.Operation{Kind: edit.OpRename, Path: "a:ns[3]", Key: edit.IntKey(4)}, "\n  [4].w: 1\n"},
		{edit.Operation{Kind: edit.OpRename, Path: "a:ns[-1]", Key: edit.IntKey(7)}, "\n  [7].w: 2\n"},
	}
	for _, c := range cases {
		for _, layers := range [][]string{{"dev"}, nil} {
			t.Run(c.op.Path+" "+strings.Join(layers, ","), func(t *testing.T) {
				s := open(t, fsys, layers, "", "a")
				plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{c.op}})
				if err != nil {
					t.Fatalf("%s: %v, want it renamed (DECISIONS 563)", c.op.Path, err)
				}
				after := written(fsys, plan)
				if got := fileText(after, "law/a/dev.layer.canon"); !strings.Contains(got, c.line) {
					t.Errorf("dev.layer.canon holds:\n%s\nwant the line %q", got, c.line)
				}
				for _, ls := range [][]string{{"dev"}, nil} {
					for _, f := range open(t, after, ls, "", "a").a.Bag("a").Findings() {
						if f.Severity == diag.Error {
							t.Errorf("layers %v: after the rename (API.md E18): %s %s", ls, f.Code, f.Message)
						}
					}
				}
				checkUndo(t, goldenCase{fsys: fsys, pkgs: []string{"a"}, layers: layers}, []edit.Operation{c.op}, plan)
			})
		}
	}
}
