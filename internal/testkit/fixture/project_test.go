package fixture_test

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

const (
	moduleRoot = "../../.."
	projectSrc = moduleRoot + "/examples/teamboard"
)

// A test builds the copy in the source's stead: it must read the same bytes, at a real path, as a link walk would find, outside the module, where go test records nothing.
func TestProject(t *testing.T) {
	dir := fixture.Project(t, projectSrc)
	if want, got := files(t, projectSrc), files(t, dir); len(want) == 0 || len(got) != len(want) {
		t.Fatalf("%d files, want %d and not 0", len(got), len(want))
	} else {
		for name, data := range want { //canon:unordered each file is compared on its own
			if !bytes.Equal(got[name], data) {
				t.Errorf("%s differs from its source", name)
			}
		}
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(real) != dir || path.Base(dir) != path.Base(projectSrc) {
		t.Errorf("%s is not the real path %s, or not named as its source", dir, real)
	}
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(dir, filepath.ToSlash(root)+"/") {
		t.Errorf("%s lies in the module", dir)
	}
	if again := fixture.Project(t, dir); again != dir {
		t.Errorf("the absolute %s was copied to %s", dir, again)
	}
}

// files is every file under dir, by its path there.
func files(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	tree := os.DirFS(dir)
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		out[name], err = fs.ReadFile(tree, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
