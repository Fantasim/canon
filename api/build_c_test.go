package canon_test

import (
	"context"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

const cTestPackage = "/// a.\npackage a\n\n/// Port.\nconst PORT = 8080\n\n/// Host.\nlet host: String = \"x\"\n\n" +
	"emit c { out: \"@out/a\", mode: baked }\n"

// API.md B1b, DECISIONS 721: TargetC is a target; a build selecting it over a valid emit c passes
// the check and, its generator not being written yet, returns no error, no panic and no output.
func TestBuildTargetC(t *testing.T) {
	if canon.TargetC != "c" {
		t.Fatalf("TargetC = %q, want c", canon.TargetC)
	}
	for _, tc := range []struct {
		name    string
		targets []canon.Target
	}{
		{"c", []canon.Target{canon.TargetC}},
		{"all", nil},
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
			if len(res.Outputs) != 0 {
				t.Errorf("Build(%v): outputs %v, want none until the generator exists", tc.targets, res.Outputs)
			}
		})
	}
}
