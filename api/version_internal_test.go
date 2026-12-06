package canon

import (
	"context"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
)

// API.md T3: Commit is the compiler's revision, not the embedding program's; "" when unknown.
func TestCommitOf(t *testing.T) {
	stamped := func(modified string) []debug.BuildSetting {
		return []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"}, {Key: "vcs.modified", Value: modified}}
	}
	dep := func(version string, replaced bool) []*debug.Module {
		m := &debug.Module{Path: modulePath, Version: version}
		if replaced {
			m.Replace = &debug.Module{Path: "../canonlang"}
		}
		return []*debug.Module{{Path: "golang.org/x/tools", Version: "v0.1.0"}, m}
	}
	cases := []struct {
		name string
		info debug.BuildInfo
		want string
	}{
		{"canon built clean", debug.BuildInfo{Main: debug.Module{Path: modulePath}, Settings: stamped("false")}, "0123456789abcdef0123456789abcdef01234567"},
		{"canon built from a modified tree", debug.BuildInfo{Main: debug.Module{Path: modulePath}, Settings: stamped("true")}, ""},
		{"canon built without VCS", debug.BuildInfo{Main: debug.Module{Path: modulePath}}, ""},
		{"embedder's own revision", debug.BuildInfo{Main: debug.Module{Path: "example.com/studio"}, Settings: stamped("false")}, ""},
		{"pseudo-version", debug.BuildInfo{Main: debug.Module{Path: "example.com/studio"}, Deps: dep("v0.0.0-20260923120000-abcdef123456", false)}, "abcdef123456"},
		{"pseudo-version after a tag", debug.BuildInfo{Main: debug.Module{Path: "x"}, Deps: dep("v0.1.1-0.20260923120000-abcdef123456", false)}, "abcdef123456"},
		{"pseudo-version after a pre-release", debug.BuildInfo{Main: debug.Module{Path: "x"}, Deps: dep("v0.2.0-rc.1.0.20260923120000-abcdef123456", false)}, "abcdef123456"},
		{"tag", debug.BuildInfo{Main: debug.Module{Path: "x"}, Deps: dep("v0.1.0", false)}, ""},
		{"pre-release", debug.BuildInfo{Main: debug.Module{Path: "x"}, Deps: dep("v0.1.0-rc.1", false)}, ""},
		{"upper-case revision", debug.BuildInfo{Main: debug.Module{Path: "x"}, Deps: dep("v0.0.0-20260923120000-ABCDEF123456", false)}, ""},
		{"short stamp", debug.BuildInfo{Main: debug.Module{Path: "x"}, Deps: dep("v0-2026-abcdef123456", false)}, ""},
		{"replaced", debug.BuildInfo{Main: debug.Module{Path: "x"}, Deps: dep("v0.0.0-20260923120000-abcdef123456", true)}, ""},
		{"not a dependency", debug.BuildInfo{Main: debug.Module{Path: "x"}}, ""},
	}
	for _, c := range cases {
		if got := commitOf(&c.info); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// SPEC.md §3.1, DECISIONS 568 (D-LANG02): the compiler reads language 0.2 only; Version, the manifest and the view model say so.
func TestVersionLanguages(t *testing.T) {
	if got := Version().Languages; !slices.Equal(got, []string{"0.2"}) {
		t.Errorf("Version().Languages = %v, want [0.2]", got)
	}
	src := "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n"
	fsys := newWriteFS(map[string][]byte{"/law/project.canon": []byte(revTestProject), "/law/a/a.canon": []byte(src)}, nil)
	p, err := Open("/law", Options{FS: fsys})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.b.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(a.Manifest()); !strings.Contains(got, "language 0.2\n") {
		t.Errorf("manifest lacks \"language 0.2\":\n%s", got)
	}
	m, err := p.ViewModel(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(m.JSON()); !strings.Contains(got, "\"language\": \"0.2\"") {
		t.Errorf("view model lacks \"language\": \"0.2\":\n%s", got)
	}
}

// API.md B1b-adjacent, §13.1, DECISIONS 614: a removal carries no hash; any other output carries build's.
func TestBuildResultOfSHA256(t *testing.T) {
	r := &build.BuildResult{Outputs: []build.Output{{Path: "a", SHA256: "ab"}, {Path: "b"}}}
	out := buildResultOf(r, 0)
	if out.Outputs[0].SHA256 != "ab" || out.Outputs[1].SHA256 != "" {
		t.Errorf("SHA256 = %q, %q", out.Outputs[0].SHA256, out.Outputs[1].SHA256)
	}
}
