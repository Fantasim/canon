package canon

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
)

// The files of the inactive-layer rename rows: p, and its layers dev, qa, a and b.
const (
	inlProject = "/law/project.canon"
	inlMain    = "/law/p/p.canon"
	inlDev     = "/law/p/dev.layer.canon"
	inlQA      = "/law/p/qa.layer.canon"
	inlA       = "/law/p/a.layer.canon"
	inlB       = "/law/p/b.layer.canon"
	inlBBX     = "p:bb.oo[x]"
	inlHK      = "p:hk"
)

// inlSrc is p: bb's oo holds x (w 3) and y, and hk tests x through bb; {more} adds declarations.
const inlSrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\nrecord A {\n  oo: [S] keyed by name\n}\n\n" +
	"let bb: A = { oo: [{ name: \"x\", w: 3 }, { name: \"y\" }] }\n\nlet hk: Bool = bb.oo.hasKey(\"x\")\n{more}"

// inlCopySrc is p: src's oo holds x and y, bb copies src, and hk tests x through bb (probe RE/ai2).
const inlCopySrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\nrecord A {\n  oo: [S] keyed by name\n}\n\n" +
	"let src: A = { oo: [{ name: \"x\", w: 3 }, { name: \"y\" }] }\n\nlet bb: A = src\n\nlet hk: Bool = bb.oo.hasKey(\"x\")\n"

// The layers: dev replacing bb's oo whole with z and q, or with q alone, or src's with z and q; qa
// amending y's w; dev restating x in place (DECISIONS 574); dev amending another let; dev replacing
// bb's oo whole with a literal of its own x, which stands for no base entry (DECISIONS 574).
const (
	inlDevZQ      = "package p\nlayer dev\n\namend bb {\n  oo: [{ name: \"z\", w: 1 }, { name: \"q\", w: 9 }]\n}\n"
	inlDevQ       = "package p\nlayer dev\n\namend bb {\n  oo: [{ name: \"q\", w: 9 }]\n}\n"
	inlDevSrc     = "package p\nlayer dev\n\namend src {\n  oo: [{ name: \"z\", w: 1 }, { name: \"q\", w: 9 }]\n}\n"
	inlQAY        = "package p\nlayer qa\n\namend bb {\n  oo.y.w: 4\n}\n"
	inlDevInPlace = "package p\nlayer dev\n\namend bb {\n  oo.x: { name: \"x\", w: 5 }\n}\n"
	inlDevOther   = "package p\nlayer dev\n\namend other {\n  oo: [{ name: \"q\" }]\n}\n"
	inlDevXQ      = "package p\nlayer dev\n\namend bb {\n  oo: [{ name: \"x\", w: 1 }, { name: \"q\", w: 9 }]\n}\n"
	inlOther      = "\nlet other: A = { oo: [] }\n"
)

// inlLaw is the project with p's source src and the layer files, formatted.
func inlLaw(t *testing.T, src string, layers map[string]string) map[string][]byte {
	t.Helper()
	law := map[string][]byte{inlProject: []byte("project acme {\n  canon: \"0.2\"\n}\n")}
	law[inlMain] = []byte(formattedText(t, inlMain, src))
	for _, name := range slices.Sorted(maps.Keys(layers)) {
		law[name] = []byte(formattedText(t, name, layers[name]))
	}
	return law
}

// formattedText is src as canon fmt writes it.
func formattedText(t *testing.T, name, src string) string {
	t.Helper()
	out, err := Format(name, []byte(src))
	if err != nil {
		t.Fatalf("the fixture %s does not format: %v", name, err)
	}
	return string(out)
}

// inlRefusedRow is a rename the inactive layer refuses: its files, the session's layers, the target,
// and the Detail the refusal gives.
type inlRefusedRow struct {
	name   string
	files  map[string][]byte
	active []string
	target string
	detail string
}

// inlReplacedSrc is DECISIONS 574's fixture: second's oo holds x, bb spreads second; {more} reads x.
const inlReplacedSrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\n" +
	"record A {\n  id: String\n  oo: [S] keyed by name\n}\n\n" +
	"let aa: [A] keyed by id = [\n  { id: \"first\", oo: [{ name: \"x\", w: 2 }] },\n" +
	"  { id: \"second\", oo: [{ name: \"x\", w: 3 }] },\n]\n\n" +
	"let bb: A = { ...aa.second, id: \"third\" }\n\n{more}"

// inlWhole replaces bb's oo whole (layer a); inlEntry replaces bb's x in place (layer b).
const (
	inlWhole = "package p\nlayer a\n\namend bb {\n  oo: [{ name: \"x\" }]\n}\n"
	inlEntry = "package p\nlayer b\n\namend bb {\n  oo.x: { name: \"x\", w: 5 }\n}\n"
)

// inlRefusedRows are the renames an inactive layer refuses; in (h) dev's own x, from a list replacing oo
// whole, stands for no entry the base states (DECISIONS 574, 652).
func inlRefusedRows(t *testing.T) []inlRefusedRow {
	t.Helper()
	plain := strings.ReplaceAll(inlSrc, "{more}", "")
	underDev := inlBBX + ", under layer dev, which is not active"
	rows := []inlRefusedRow{
		{"(a) an inactive layer holding z, not x", inlLaw(t, plain, map[string]string{inlDev: inlDevZQ}), nil, inlBBX, underDev},
		{"(b) an inactive layer holding neither", inlLaw(t, plain, map[string]string{inlDev: inlDevQ}), nil, inlBBX, underDev},
		{"(c) qa active, dev inactive", inlLaw(t, plain, map[string]string{inlDev: inlDevZQ, inlQA: inlQAY}), []string{"qa"}, inlBBX, underDev},
		{"(h) an inactive layer replacing oo whole with its own x", inlLaw(t, plain, map[string]string{inlDev: inlDevXQ}), nil, inlBBX, underDev},
		{"(g) a copy of the amended let", inlLaw(t, inlCopySrc, map[string]string{inlDev: inlDevSrc}), nil, "p:src.oo[x]",
			"p:src.oo[x], under layer dev, which is not active"},
	}
	reads := []struct{ name, more string }{
		{"hasKey", "let hk: Bool = bb.oo.hasKey(\"x\")\n"},
		{"get", "let g: Bool = bb.oo.get(\"x\") != none\n"},
		{"find", "let g: Bool = bb.oo.find(\"x\") != none\n"},
	}
	for _, r := range reads {
		src := strings.ReplaceAll(inlReplacedSrc, "{more}", r.more)
		rows = append(rows, inlRefusedRow{"(d) [b, a] inactive, " + r.name, inlLaw(t, src, map[string]string{inlA: inlWhole, inlB: inlEntry}), nil,
			"p:aa[second].oo[x]", inlBBX + ", under layer a, which is not active"})
	}
	return rows
}

// API.md E12, E18 (DECISIONS 652): a key token whose base reading reaches the renamed entry while
// its reading with an inactive layer stacked last does not refuses the rename `computed`, Detail
// naming the refs then the layer, Layer empty, nothing written.
func TestRenameRefusedUnderInactiveLayer(t *testing.T) {
	for _, r := range inlRefusedRows(t) {
		t.Run(r.name, func(t *testing.T) {
			fsys := newWriteFS(r.files, nil)
			p, _ := logged(t, fsys, r.active...)
			_, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(r.target, Key("z"))}})
			var ne *NotEditableError
			if !errors.As(err, &ne) || ne.Reason != ReasonComputed || ne.Layer != "" || ne.Detail != r.detail {
				t.Errorf("API.md E12 (DECISIONS 652): the rename gives %v, want computed, Layer empty, Detail %q", err, r.detail)
			}
			inlSame(t, fsys, r.files)
		})
	}
}

// inlSame fails unless fsys holds files unchanged.
func inlSame(t *testing.T, fsys *writeFS, files map[string][]byte) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if got, err := fsys.ReadFile(name); err != nil || string(got) != string(files[name]) {
			t.Errorf("API.md E19: refused, yet %s is written:\n%s", name, got)
		}
	}
}

// API.md E11, E12 (DECISIONS 574, 652): a pin. dev, inactive, restates x in place: hk reads the
// renamed entry with dev stacked last, so the rename applies, rewrites dev's line, and hk keeps its
// value in the base and under dev. A judge refusing any rename under a layer amending bb fails it.
func TestRenameAppliesUnderInactiveInPlaceLayer(t *testing.T) {
	files := inlLaw(t, strings.ReplaceAll(inlSrc, "{more}", ""), map[string]string{inlDev: inlDevInPlace})
	fsys := newWriteFS(files, nil)
	p, _ := logged(t, fsys)
	res, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(inlBBX, Key("z"))}})
	if err != nil || !res.Applied {
		t.Fatalf("API.md E11 (DECISIONS 574): the rename gives %+v, %v, want it applied", res, err)
	}
	dev, _ := fsys.ReadFile(inlDev)
	if want := strings.ReplaceAll(string(files[inlDev]), "x", "z"); string(dev) != want {
		t.Errorf("API.md E11 (DECISIONS 574): dev's line is\n%s\nwant\n%s", dev, want)
	}
	for _, layers := range [][]string{nil, {"dev"}} {
		fresh, err := Open("/law", Options{FS: fsys, Layers: layers})
		if err != nil {
			t.Fatal(err)
		}
		if got := valueText(t, fresh, inlHK); got != "true" {
			t.Errorf("API.md E12 (DECISIONS 652): under %v, hk is %s after the rename, want true", layers, got)
		}
		_ = fresh.Close()
	}
}

// API.md E17a, E18 (NFR-01; DECISIONS 652): a rename analyses its scope under an inactive layer
// stacked last only when one of the layer's amend lines names a let its key tokens read through:
// a layer amending another let costs nothing beyond the re-check's own analysis of it (463).
func TestRenameInactiveLayerAnalyses(t *testing.T) {
	src := strings.ReplaceAll(inlSrc, "{more}", inlOther)
	cases := []struct {
		name  string
		layer string
		want  int // checks: the scope's, the re-check's, the re-check's with dev stacked last, the token judge's
	}{
		{"a layer amending another let", inlDevOther, 3},
		{"a layer amending bb in place", inlDevInPlace, 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := newWriteFS(inlLaw(t, src, map[string]string{inlDev: c.layer}), nil)
			p, l := logged(t, fsys)
			before := l.count()
			res, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(inlBBX, Key("z"))}, DryRun: true})
			if err != nil || len(res.Changes) == 0 {
				t.Fatalf("Edit: %+v, %v", res, err)
			}
			if got := l.count() - before; got != c.want {
				t.Errorf("API.md E17a (DECISIONS 652): %d checks, want %d", got, c.want)
			}
		})
	}
}

// API.md E12, E21 (DECISIONS 503, 652): bb copies src, so the editability gate refuses renaming bb's x
// `computed`; its Detail lists what a rename past the gate would, dev's world included: hk's token reads
// no x there, alone or with qa active. Without dev the gate's refusal lists nothing.
func TestRenameGateNamesInactiveLayer(t *testing.T) {
	rows := []struct {
		name   string
		layers map[string]string
		active []string
		detail string
	}{
		{"no layer", nil, nil, ""},
		{"dev inactive", map[string]string{inlDev: inlDevZQ}, nil, inlBBX + ", under layer dev, which is not active"},
		{"qa active, dev inactive", map[string]string{inlDev: inlDevZQ, inlQA: inlQAY}, []string{"qa"}, inlBBX + ", under layer dev, which is not active"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			files := inlLaw(t, inlCopySrc, r.layers)
			fsys := newWriteFS(files, nil)
			p, _ := logged(t, fsys, r.active...)
			_, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(inlBBX, Key("z"))}})
			var ne *NotEditableError
			if !errors.As(err, &ne) || ne.Reason != ReasonComputed || ne.Layer != "" || ne.Detail != r.detail {
				t.Errorf("API.md E12, E21 (DECISIONS 652): the rename gives %v, want computed, Layer empty, Detail %q", err, r.detail)
			}
			inlSame(t, fsys, files)
		})
	}
}

// inlComputedSrc is p: cc's st names y of bb; inlDevComputed amends bb's y and computes cc's st from bb's x.
const (
	inlComputedSrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\nrecord A {\n  oo: [S] keyed by name\n}\n\n" +
		"record C {\n  st: ref bb.oo\n}\n\nlet bb: A = { oo: [{ name: \"x\", w: 3 }, { name: \"y\" }] }\n\nlet cc: C = { st: y }\n"
	inlDevComputed = "package p\nlayer dev\n\namend bb {\n  oo.y.w: 4\n}\n\namend cc {\n  st: bb.oo.x\n}\n"
)

// API.md E11, E12, E17a (DECISIONS 652): the inactive layer's world judges key tokens only, never a
// computed ref: cc's st, computed under dev from a key token the rename rewrites, refuses nothing,
// whatever else dev amends; the rename applies and rewrites dev's token.
func TestRenameAppliesUnderInactiveComputedLine(t *testing.T) {
	files := inlLaw(t, inlComputedSrc, map[string]string{inlDev: inlDevComputed})
	fsys := newWriteFS(files, nil)
	p, _ := logged(t, fsys)
	res, err := p.Edit(context.Background(), Edit{Ops: []Op{Rename(inlBBX, Key("z"))}})
	if err != nil || !res.Applied {
		t.Fatalf("API.md E12 (DECISIONS 652): the rename gives %+v, %v, want it applied", res, err)
	}
	dev, _ := fsys.ReadFile(inlDev)
	if want := strings.Replace(string(files[inlDev]), "bb.oo.x", "bb.oo.z", 1); string(dev) != want {
		t.Errorf("API.md E11: dev's line is\n%s\nwant\n%s", dev, want)
	}
}

// API.md E1, E17a (DECISIONS 652): the layer's world judges each Rename on the state the ops before it
// leave: once the first rename moved x and dev's in-place line to z, the second renames z, which that
// state alone holds, under dev too; judged on the state before the ops, dev's world would lack z.
func TestRenameInactiveLayerJudgesStateReached(t *testing.T) {
	files := inlLaw(t, strings.ReplaceAll(inlSrc, "{more}", ""), map[string]string{inlDev: inlDevInPlace})
	fsys := newWriteFS(files, nil)
	p, _ := logged(t, fsys)
	ops := []Op{Rename(inlBBX, Key("z")), Rename("p:bb.oo[z]", Key("v"))}
	res, err := p.Edit(context.Background(), Edit{Ops: ops})
	if err != nil || !res.Applied {
		t.Fatalf("API.md E1, E17a (DECISIONS 652): the renames give %+v, %v, want them applied", res, err)
	}
	dev, _ := fsys.ReadFile(inlDev)
	if want := strings.ReplaceAll(string(files[inlDev]), "x", "v"); string(dev) != want {
		t.Errorf("API.md E11: dev's line is\n%s\nwant\n%s", dev, want)
	}
}
