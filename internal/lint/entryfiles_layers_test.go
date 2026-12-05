package lint_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

const layerHome = `package m

enum Kind { sword, bow }

record Item {
  kind: Kind
}

@files("items/{kind}/{id}.canon")
let items: table Item = {}

entry items.inside { kind: bow }
`

const layerStaging = "package m\nlayer staging\n\namend items {\n  hunt.kind: sword\n}\n"

// countW0006 lints the project and counts its W0006 findings, under layers when any are named.
func countW0006(t *testing.T, fsys mapFS, layers []string) int {
	t.Helper()
	fsys["p/project.canon"] = file(projectSource)
	l := analyzedWith(t, fsys, nil, build.Options{Layers: layers})
	n := 0
	for _, f := range l.res.Findings {
		if f.Code == diag.W0006.Def().Code {
			n++
		}
	}
	return n
}

// API.md L7: a run with an active layer does not judge W0006; a run without layers judges the base value.
func TestEntryFilesSkippedUnderLayers(t *testing.T) {
	cases := []struct {
		name      string
		hunt      string // where the entry items.hunt (kind: bow in the base) sits
		plain, on int    // W0006 without layers, under staging
	}{
		{"base-placed", "m/items/bow/hunt.canon", 0, 0},
		{"base-misplaced", "m/loose/hunt.canon", 1, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fixture := func() mapFS {
				return mapFS{
					"p/m/m.canon":             file(layerHome),
					"p/m/staging.layer.canon": file(layerStaging),
					"p/" + c.hunt:             file("package m\n\nentry items.hunt { kind: bow }\n"),
				}
			}
			if got := countW0006(t, fixture(), nil); got != c.plain {
				t.Errorf("no layers: %d entry-file warnings, want %d", got, c.plain)
			}
			if got := countW0006(t, fixture(), []string{"staging"}); got != c.on {
				t.Errorf("--layer staging: %d entry-file warnings, want %d", got, c.on)
			}
		})
	}
}
