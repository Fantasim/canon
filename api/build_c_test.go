package canon_test

import (
	"context"
	"slices"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

const cTestPackage = "/// a.\npackage a\n\n/// Port.\nconst PORT = 8080\n\n/// Host.\nlet host: String = \"x\"\n\n" +
	"emit c { out: \"@out/a\", mode: baked }\nemit json { out: \"@out/a/\" }\n"

// cOutputs are the files CS-01 gives an emit c with no defines header, by display path.
var cOutputs = []string{"@out/a/a.gen.c", "@out/a/a.gen.h", "@out/a/canon_c.h"}

// API.md B1b, DECISIONS 721, 201: selecting c builds a valid emit c, writes no other target's output,
// and names every output it reports c: the exact list is CS-01's three files (BUILD-CTARGET).
func TestBuildTargetC(t *testing.T) {
	if canon.TargetC != "c" {
		t.Fatalf("TargetC = %q, want c", canon.TargetC)
	}
	for _, tc := range []struct {
		name    string
		targets []canon.Target
		json    int
		c       []string
	}{
		{"c", []canon.Target{canon.TargetC}, 0, cOutputs},
		{"all", nil, 1, cOutputs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := newMemFS(map[string][]byte{"/law/project.canon": []byte(buildTestProject), "/law/a/a.canon": []byte(cTestPackage)})
			p := openTierProject(t, fsys)
			res, err := p.Build(context.Background(), canon.BuildOptions{Targets: tc.targets})
			if err != nil {
				t.Fatalf("Build(%v): %v", tc.targets, err)
			}
			if res.Check.HasErrors() {
				t.Fatalf("Build(%v): findings %v", tc.targets, res.Check.Findings)
			}
			got, paths := 0, []string{}
			for _, o := range res.Outputs {
				switch o.Target {
				case canon.TargetC:
					paths = append(paths, o.Path)
				case canon.TargetJSON:
					got++
				default:
					t.Errorf("Build(%v): output %v, want target c or json", tc.targets, o)
				}
			}
			slices.Sort(paths)
			if !slices.Equal(paths, tc.c) {
				t.Errorf("Build(%v): c outputs %v, want %v", tc.targets, paths, tc.c)
			}
			if got != tc.json {
				t.Errorf("Build(%v): %d json outputs in %v, want %d", tc.targets, got, res.Outputs, tc.json)
			}
		})
	}
}
