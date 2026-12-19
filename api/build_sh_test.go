package canon_test

import (
	"context"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

const shellTestPackage = "/// a.\npackage a\n\n/// Port.\nconst PORT = 8080\n\n/// Host.\nlet host: String = \"x\"\n\n" +
	"emit bash { out: \"@out/a/a.sh\" }\nemit env { out: \"@out/a/a.env\" }\n"

// API.md B1b, DECISIONS 201's v0.5.1 note: TargetBash and TargetEnv are targets; a build selecting
// them over a valid emit bash and emit env passes the check and writes one output per selected
// target, whose Target names it (as TestBuildTargetBin does).
func TestBuildTargetShell(t *testing.T) {
	if canon.TargetBash != "bash" || canon.TargetEnv != "env" {
		t.Fatalf("TargetBash = %q, TargetEnv = %q, want bash and env", canon.TargetBash, canon.TargetEnv)
	}
	for _, tc := range []struct {
		name    string
		targets []canon.Target
		want    []canon.Target
	}{
		{"bash", []canon.Target{canon.TargetBash}, []canon.Target{canon.TargetBash}},
		{"env", []canon.Target{canon.TargetEnv}, []canon.Target{canon.TargetEnv}},
		{"all", nil, []canon.Target{canon.TargetBash, canon.TargetEnv}},
		{"both", []canon.Target{canon.TargetBash, canon.TargetEnv}, []canon.Target{canon.TargetBash, canon.TargetEnv}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := newMemFS(map[string][]byte{"/law/project.canon": []byte(buildTestProject), "/law/a/a.canon": []byte(shellTestPackage)})
			p := openTierProject(t, fsys)
			res, err := p.Build(context.Background(), canon.BuildOptions{Targets: tc.targets})
			if err != nil {
				t.Fatalf("Build(%v): %v", tc.targets, err)
			}
			got := map[canon.Target]int{}
			for _, o := range res.Outputs {
				got[o.Target]++
			}
			if res.Check.HasErrors() || len(res.Outputs) != len(tc.want) {
				t.Fatalf("Build(%v): findings %v, outputs %v, want a clean check and %v", tc.targets, res.Check.Findings, res.Outputs, tc.want)
			}
			for _, w := range tc.want {
				if got[w] != 1 {
					t.Errorf("Build(%v): outputs %v, want one of target %s", tc.targets, res.Outputs, w)
				}
			}
		})
	}
}
