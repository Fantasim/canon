package load_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/load"
	"github.com/fantasim/canonlang/internal/project"
	"golang.org/x/tools/txtar"
)

// passNoLinks is a wrapper file system that has the method EvalSymlinks yet resolves no link, as edit's overlay and the workspace snapshots do: it passes ErrNoLinks through.
type passNoLinks struct{ project.FS }

func (passNoLinks) EvalSymlinks(string) (string, error) { return "", project.ErrNoLinks }

// DECISIONS 419, 420, WIRE.md §6.5: on a file system that resolves no link a file is its own real path, even when the file system has the method EvalSymlinks and answers ErrNoLinks.
func TestFilesOnWrapperWithoutLinks(t *testing.T) {
	files := newMemFS(&txtar.Archive{Files: []txtar.File{
		{Name: "d/a.json", Data: []byte("{}")}, {Name: "d/b.json", Data: []byte("{}")},
	}})
	fsys, layout := passNoLinks{files}, layoutAt(t, projectDir)
	tests := []struct {
		name, call string
		want       []string
	}{
		{"single file", `load("../d/a.json")`, []string{"d/a.json"}},
		{"load.dir", `load.dir("../d/*.json")`, []string{"d/a.json", "d/b.json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			call := callOf(t, tt.call)
			for name, got := range map[string][]load.File{
				"JSONFiles": load.JSONFiles(fsys, layout, "a", call, diag.NewBag(nil, "")),
				"Files":     load.Files(fsys, layout, "a", call, diag.NewBag(nil, "")),
			} {
				var disp []string
				for _, f := range got {
					disp = append(disp, f.Display)
				}
				if !slices.Equal(disp, tt.want) {
					t.Errorf("%s = %q, want %q", name, disp, tt.want)
				}
			}
		})
	}
	if real, ok := load.Inside(fsys, layout, "/p/d/a.json"); !ok || real != "/p/d/a.json" {
		t.Errorf("Inside = %q, %v; want its own path, true", real, ok)
	}
}

// forwardLinks is a wrapper that has EvalSymlinks and forwards it to the file system it wraps.
type forwardLinks struct{ project.FS }

func (f forwardLinks) EvalSymlinks(name string) (string, error) {
	return project.EvalSymlinks(f.FS, name)
}

// DECISIONS 419, 420, WIRE.md §6.5: on a file system that resolves links, bare or through a forwarding wrapper, a link whose target leaves the roots is still refused.
func TestInsideRefusesLinkOutsideOnResolver(t *testing.T) {
	skipWithoutSymlinks(t)
	root := filepath.ToSlash(t.TempDir())
	mkTree(t, root, map[string]string{"proj/d/a.json": "{}", "outside/o.json": "{}"},
		map[string]string{"proj/d/out.json": "outside/o.json"})
	layout := layoutAt(t, root+"/proj")
	for name, fsys := range map[string]project.FS{"bare": project.OS(), "forwarding wrapper": forwardLinks{project.OS()}} {
		t.Run(name, func(t *testing.T) {
			if _, ok := load.Inside(fsys, layout, root+"/proj/d/out.json"); ok {
				t.Error("Inside a link out of the roots")
			}
			if _, ok := load.Inside(fsys, layout, root+"/proj/d/a.json"); !ok {
				t.Error("Inside a plain file refused")
			}
		})
	}
}
