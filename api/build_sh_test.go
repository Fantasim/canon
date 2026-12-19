package canon_test

import (
	"context"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// API.md B1b, DECISIONS 201's v0.5.1 note: TargetBash and TargetEnv are targets; a build selecting
// one of them with a valid emit of that kind returns no error and no panic.
func TestBuildTargetShell(t *testing.T) {
	for _, tc := range []struct {
		target canon.Target
		name   string
		emit   string
	}{
		{canon.TargetBash, "bash", "emit bash { out: \"@out/a/\" }\n"},
		{canon.TargetEnv, "env", "emit env { out: \"@out/a/\" }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if string(tc.target) != tc.name {
				t.Errorf("Target = %q, want %q", tc.target, tc.name)
			}
			pkg := append(tierPackage("a"), []byte(tc.emit)...)
			fsys := newMemFS(map[string][]byte{"/law/project.canon": []byte(buildTestProject), "/law/a/a.canon": pkg})
			p := openTierProject(t, fsys)
			if _, err := p.Build(context.Background(), canon.BuildOptions{Targets: []canon.Target{tc.target}}); err != nil {
				t.Fatalf("Build(%s): %v", tc.name, err)
			}
		})
	}
}
