package canon_test

import (
	"context"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// layerLineSrc is a String-keyed list whose keys no code reads.
const layerLineSrc = "/// P.\npackage p\n\n/// An S.\nrecord S {\n  /// Id.\n  id: String\n  /// W.\n  w: Int = 0\n}\n\n/// Ss.\nlet ss: [S] keyed by id = [{ id: \"x\" }, { id: \"y\" }]\n"

// layerLineOpen opens layerLineSrc with layer files (path, text pairs), dev active or not.
func layerLineOpen(t *testing.T, active bool, files ...string) (*canon.Project, *memFS) {
	t.Helper()
	opts := project(srcLaw(layerLineSrc, append([]string{"project.canon", editLaw["project.canon"]}, files...)...))
	if active {
		opts.Layers = []string{"dev"}
	}
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	m, _ := opts.FS.(*memFS)
	return p, m
}

// API.md E11, E22 (DECISIONS 310, 563): a Rename to a key no amend line starts with bare writes the
// first key of each line starting with the old one as a key segment, in every layer, dev active or
// not; its Undo restores the values, the key segment keeping its form.
func TestEditRenameNamesLayerLine(t *testing.T) {
	layer := "package p\nlayer dev\n\namend ss {\n  y.w: 1\n  x.w: 3\n}\n"
	qa := "package p\nlayer qa\n\namend ss {\n  x.w: 5\n}\n"
	for _, active := range []bool{false, true} {
		p, m := layerLineOpen(t, active, "p/dev.layer.canon", layer, "p/qa.layer.canon", qa)
		ctx := context.Background()
		res, err := p.Edit(ctx, canon.Edit{Ops: []canon.Op{canon.Rename("p:ss[x]", canon.Key("z z"))}})
		if err != nil {
			t.Fatalf("dev active %v: %v, want the Rename written", active, err)
		}
		if got, want := read(t, m, "p/dev.layer.canon"), strings.Replace(layer, "x.w: 3", `["z z"].w: 3`, 1); got != want {
			t.Errorf("dev active %v: dev.layer.canon holds:\n%s\nwant:\n%s", active, got, want)
		}
		if got, want := read(t, m, "p/qa.layer.canon"), strings.Replace(qa, "x.w: 5", `["z z"].w: 5`, 1); got != want {
			t.Errorf("dev active %v: qa.layer.canon holds:\n%s\nwant:\n%s", active, got, want)
		}
		if _, err := p.Edit(ctx, canon.Edit{Ops: res.Undo}); err != nil {
			t.Fatalf("dev active %v: Undo %+v: %v", active, res.Undo, err)
		}
		back := func(text, line string) string { return strings.Replace(text, line, `["x"]`+line[1:], 1) }
		if read(t, m, "p/dev.layer.canon") != back(layer, "x.w: 3") || read(t, m, "p/qa.layer.canon") != back(qa, "x.w: 5") || read(t, m, srcMain) != layerLineSrc {
			t.Errorf("dev active %v: after the Undo, dev.layer.canon holds:\n%s\nqa.layer.canon:\n%s", active, read(t, m, "p/dev.layer.canon"), read(t, m, "p/qa.layer.canon"))
		}
	}
}

// API.md E11 (DECISIONS 305, 462): the way out followed, the line
// that started with the key removed, the same Rename passes, dev active or not.
func TestEditRenameLayerLineWayFollowed(t *testing.T) {
	layer := "package p\nlayer dev\n\namend ss {\n  y.w: 1\n}\n"
	for _, active := range []bool{false, true} {
		p, _ := layerLineOpen(t, active, "p/dev.layer.canon", layer)
		if _, err := p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Rename("p:ss[x]", canon.Key("z z"))}}); err != nil {
			t.Errorf("dev active %v: %v, want the Rename to pass", active, err)
		}
	}
}
