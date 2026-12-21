package canon_test

import (
	"context"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

const cTestPackage = "/// a.\npackage a\n\n/// Port.\nconst PORT = 8080\n\n/// Host.\nlet host: String = \"x\"\n\n" +
	"emit c { out: \"@out/a\", mode: baked }\nemit json { out: \"@out/a/\" }\n"

// API.md B1b, DECISIONS 721: TargetC is a target; a build selecting it over a valid emit c passes
// the check, returns no error and no panic, and writes no output of another target (DECISIONS 201:
// selecting c filters); every output it does report is named c, which BUILD-CTARGET's generator
// will produce (BUILD-CTARGET adds the exact list).
func TestBuildTargetC(t *testing.T) {
	if canon.TargetC != "c" {
		t.Fatalf("TargetC = %q, want c", canon.TargetC)
	}
	for _, tc := range []struct {
		name    string
		targets []canon.Target
		json    int
	}{
		{"c", []canon.Target{canon.TargetC}, 0},
		{"all", nil, 1},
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
			got := 0
			for _, o := range res.Outputs {
				switch o.Target {
				case canon.TargetC:
				case canon.TargetJSON:
					got++
				default:
					t.Errorf("Build(%v): output %v, want target c or json", tc.targets, o)
				}
			}
			if got != tc.json {
				t.Errorf("Build(%v): %d json outputs in %v, want %d", tc.targets, got, res.Outputs, tc.json)
			}
		})
	}
}
