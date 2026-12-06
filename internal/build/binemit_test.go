package build_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
)

const (
	binSource       = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n"
	binBesideSource = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit json { out: \"@out/\" }\nemit bin { out: \"@out/\" }\n"
	binDataExt      = ".cbin"
	binJSONOutput   = "@out/v.json"
)

// ADR-0028 §4, an interim pin that BUILD-BINOWN replaces once gen/bin writes `emit bin`: until then a build of a package declaring `emit bin` fails nothing and writes no .cbin, alone or beside an emit json writing into the same directory, which is written as before.
func TestEmitBinWritesNothingYet(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"emit bin alone", binSource, nil},
		{"beside emit json", binBesideSource, []string{binJSONOutput}},
	} {
		fsys := mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(c.src)}
		res := buildTree(t, fsys, build.BuildOptions{})
		if res.Summary.Errors != 0 {
			t.Errorf("%s: %d errors: %v", c.name, res.Summary.Errors, codes(res.List))
		}
		var paths []string
		for _, o := range res.Outputs {
			paths = append(paths, o.Path)
		}
		if !slices.Equal(paths, c.want) {
			t.Errorf("%s: outputs %v, want %v", c.name, paths, c.want)
		}
		for _, name := range slices.Sorted(maps.Keys(fsys)) {
			if strings.HasSuffix(name, binDataExt) {
				t.Errorf("%s: wrote %s", c.name, name)
			}
		}
	}
}
