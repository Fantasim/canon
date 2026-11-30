package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// plainSrc is p: aa's second holds x and y, bb spreads second, ix reads x through bb by a constant
// key, cc is a record a layer amends, n is a loaded number.
const plainSrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\n" +
	"record A {\n  id: String\n  oo: [S] keyed by name\n}\n\n" +
	"let aa: [A] keyed by id = [\n  { id: \"first\", oo: [{ name: \"x\", w: 2 }] },\n" +
	"  { id: \"second\", oo: [{ name: \"x\", w: 3 }, { name: \"y\" }] },\n]\n\n" +
	"let bb: A = { ...aa.second, id: \"third\" }\n\nconst KX = \"x\"\n\nlet cc: S = { name: \"c\" }\n\n" +
	"let n: Int = load(\"n.json\")\n"

// plainIX is the read of x through bb that the dev layer masks.
const plainIX = "\nlet ix: Int = bb.oo[KX].w\n"

// plainDev replaces bb's oo with a literal holding its own x and z, never y.
const plainDev = "package p\nlayer dev\n\namend bb {\n  oo: [{ name: \"x\", w: 1 }, { name: \"z\", w: 9 }]\n}\n"

// plainQA reads x through bb in an amendment's value: only qa alone reads it.
const plainQA = "package p\nlayer qa\n\namend cc {\n  w: bb.oo[KX].w\n}\n"

// plainFS is a project of package p from main, its layers by file name.
func plainFS(t *testing.T, main string, layers map[string]string) *writeMapFS {
	t.Helper()
	files := fstest.MapFS{
		"law/project.canon": {Data: []byte("project acme {\n  canon: \"0.2\"\n}\n")},
		"law/p/p.canon":     {Data: plainFormatted(t, main)},
		"law/p/n.json":      {Data: []byte("4\n")},
	}
	for name, text := range layers {
		files["law/p/"+name] = &fstest.MapFile{Data: []byte(text)}
	}
	return &writeMapFS{clockFS: clockFS{MapFS: files}}
}

// plainFormatted is src in the canonical layout, which an edit requires of the files it writes.
func plainFormatted(t *testing.T, src string) []byte {
	t.Helper()
	set := &source.FileSet{}
	f, err := set.Add("p/p.canon", "p/p.canon", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out, err := format.Source(f, syntax.FileSource, diag.NewBag(set, ""))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// plainProject opens fsys with layers active.
func plainProject(t *testing.T, fsys *writeMapFS, layers ...string) *Project {
	t.Helper()
	b, err := build.Open(fsys, "/law", build.Options{Layers: layers})
	if err != nil {
		t.Fatal(err)
	}
	p := New(b)
	t.Cleanup(p.Close)
	return p
}

// plainRename renames second's x to z.
func plainRename(base string, allow, dry bool) EditRequest {
	op := edit.Operation{Kind: edit.OpRename, Path: "p:aa[second].oo[x]", Key: edit.Key("z")}
	return EditRequest{Changes: Changes{Host: build.EditHost, Ops: []edit.Operation{op}}, Base: base, AllowErrors: allow, DryRun: dry}
}

// worldLines are res's findings as code, place, layer and message, in its order.
func worldLines(res *build.Result) []string {
	out := make([]string, 0, len(res.List))
	for _, f := range res.List {
		line, col := res.Files.Position(f.Span.File, f.Span.Start)
		out = append(out, fmt.Sprintf("%s %s:%d:%d %q %s", f.Code, res.Files.Path(f.Span.File), line, col, f.Layer, f.Message))
	}
	return out
}

// plainSorted is reads as text, sorted: Consulted's order is none.
func plainSorted(reads []build.Read) []string {
	out := make([]string, 0, len(reads))
	for _, r := range reads {
		out = append(out, fmt.Sprintf("%+v", r))
	}
	slices.Sort(out)
	return out
}

// API.md E17a (DECISIONS 561 (D-RECHECKPLAIN)): with no layer active, the re-check analyses what it
// did before: the session, and dev stacked; what the outcome's layer analyses consulted is theirs
// alone, no plain world added. A pin: forcing the plain worlds adds the base's and dev's reads again.
func TestRecheckNoLayersNoPlainAnalysis(t *testing.T) {
	fsys := plainFS(t, plainSrc+plainIX, map[string]string{"dev.layer.canon": plainDev})
	p := plainProject(t, fsys)
	s, err := p.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	set := edit.Operation{Kind: edit.OpSet, Path: "p:aa[second].oo[x].w", Value: edit.Int(4)}
	out, err := s.edit(context.Background(), EditRequest{Changes: Changes{Host: build.EditHost, Ops: []edit.Operation{set}}, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	var stacks [][]string
	for _, a := range out.layers {
		stacks = append(stacks, a.Layers())
	}
	if len(stacks) != 1 || !slices.Equal(stacks[0], []string{"dev"}) {
		t.Fatalf("API.md E17a: the layer analyses' stacks %v, want dev's alone", stacks)
	}
	var want []build.Read
	for _, pkg := range out.layers[0].Selected() {
		want = append(want, out.layers[0].Consulted(pkg)...)
	}
	if got := plainSorted(out.layerReads); len(want) == 0 || !slices.Equal(got, plainSorted(want)) {
		t.Errorf("API.md E17a, S5: the layer reads %v, want dev's own %v", got, plainSorted(want))
	}
}

// API.md W13 (DECISIONS 561 (D-RECHECKPLAIN), 469): an edit written with AllowErrors under dev that
// breaks the base world and qa's alone reports those errors, and its event still reports Check's
// findings on the snapshot it published. A pin: the plain analyses passed to the event add qa's.
func TestEditEventKeepsCheckWorlds(t *testing.T) {
	ctx := context.Background()
	fsys := plainFS(t, plainSrc+plainIX, map[string]string{"dev.layer.canon": plainDev, "qa.layer.canon": plainQA})
	p := plainProject(t, fsys, "dev")
	out, err := p.Edit(ctx, plainRename("", true, false))
	if err != nil || !out.Applied {
		t.Fatalf("the rename with AllowErrors: %v, want it written", err)
	}
	if out.Checked.Summary.Errors != 2 {
		t.Fatalf("API.md E18: the re-check %v, want the base's and qa's missing key", worldLines(out.Checked))
	}
	event, err := Checked(ctx, out.After, out.checked)
	if err != nil {
		t.Fatal(err)
	}
	check, err := Check(ctx, out.After, out.checked.Selected(), "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := worldLines(event), worldLines(check); !slices.Equal(got, want) {
		t.Errorf("API.md W13: the edit's event reports\n%v\nwant Check's\n%v", got, want)
	}
}

// plainLook is an optional icon, an asset of ../icons, which qa sets.
const plainLook = "\ntype Icon = asset(\"../icons\", ext: [png])\n\nrecord Look {\n  icon: Icon?\n}\n\nlet look: Look = {}\n"

// plainStale is a qa layer reading a file or a listing only when bb.oo has y (never under dev's
// literal), the read's display path, and how to change it; an asset listing is no part of the
// revision (API.md S4), so its change comes with q's load, which p does not read.
type plainStale struct {
	name, qa, read string
	change         func(fstest.MapFS)
}

// plainStales are qa reading w.json by a load, and listing icons by an asset check.
var plainStales = []plainStale{
	{"load", "amend cc {\n  w: if bb.oo.hasKey(\"y\") { load(\"w.json\") } else { 0 }\n}\n", "p/w.json",
		func(m fstest.MapFS) { m["law/p/w.json"] = &fstest.MapFile{Data: []byte("50\n")} }},
	{"asset listing", "amend look {\n  icon: if bb.oo.hasKey(\"y\") { \"a.png\" } else { none }\n}\n", "icons",
		func(m fstest.MapFS) {
			m["law/icons/b.png"] = &fstest.MapFile{Data: []byte("png")}
			m["law/q/m.json"] = &fstest.MapFile{Data: []byte("10\n")}
		}},
}

// API.md S5 (DECISIONS 561 (D-RECHECKPLAIN)): what only qa alone consults (dev's literal has no y)
// joins the edit's staleness check: a change to it since Base makes the edit stale, naming it. The
// load row is a pin: a load's file is in its package's static read set, judged before the re-check.
func TestRecheckPlainReadsJoinStaleness(t *testing.T) {
	for _, c := range plainStales {
		t.Run(c.name, func(t *testing.T) { c.run(t) })
	}
}

// run renames second's x under dev, Base read before c's change: stale, naming c.read.
func (c plainStale) run(t *testing.T) {
	ctx := context.Background()
	fsys := plainFS(t, plainSrc+plainLook, map[string]string{"dev.layer.canon": plainDev, "qa.layer.canon": "package p\nlayer qa\n\n" + c.qa})
	fsys.MapFS["law/p/w.json"] = &fstest.MapFile{Data: []byte("5\n")}
	fsys.MapFS["law/icons/a.png"] = &fstest.MapFile{Data: []byte("png")}
	fsys.MapFS["law/q/q.canon"] = &fstest.MapFile{Data: []byte("package q\n\nlet m: Int = load(\"m.json\")\n")}
	fsys.MapFS["law/q/m.json"] = &fstest.MapFile{Data: []byte("1\n")}
	p := plainProject(t, fsys, "dev")
	s, err := p.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.fs.ReadFile("/law/p/w.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.fs.ReadDir("/law/icons"); err != nil {
		t.Fatal(err)
	}
	base, err := s.Revision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.change(fsys.MapFS)
	_, err = p.Edit(ctx, plainRename(base, false, true))
	var se *StaleError
	if !errors.Is(err, ErrStale) || !errors.As(err, &se) || !slices.Equal(se.Files, []string{c.read}) {
		t.Errorf("API.md S5: the edit since %s changed: %v, want stale naming it", c.read, err)
	}
}
