package tsc

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

const (
	makefile  = "../../../Makefile"
	toolsExpr = "$(TSC_TOOLS)"
	sumExpr   = "$(TYPESCRIPT_SUM)"
	modules   = "tools/tsc/node_modules"
	worktree  = "c/w"
	noPaths   = "make's shell writes another kind of path than Go here"
	dirPerm   = 0o755
	filePerm  = 0o644
	eightUp   = "1/2/3/4/5/6/7/8"
)

// plantTools makes, under top, each directory of dirs, each empty file of files and each link by its name.
func plantTools(t *testing.T, top string, dirs, files []string, links map[string]string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(top, d), dirPerm); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(top, f), nil, filePerm); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range links {
		if err := os.Symlink(to, filepath.Join(top, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// realTemp is a temporary directory by its real path, as make's shell and tsc name it.
func realTemp(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip(noPaths)
	}
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return top
}

// The Makefile sums the TypeScript compilers of the directory the tests take them from, a parent checkout's for a
// worktree without its own: a walk, a bound or a test of a directory changed on one side alone fails a row.
func TestMakefileFindsTools(t *testing.T) {
	for _, tt := range []struct {
		name, from  string
		dirs, files []string
		links       map[string]string
		want        string // the directory holding the tools/tsc to find, under the top; "" for none
	}{
		{name: "its own first", from: worktree, dirs: []string{modules, worktree + "/" + modules}, want: worktree},
		{name: "the parent's", from: worktree, dirs: []string{modules, worktree + "/tools/tsc"}, want: "."},
		{name: "a link", from: worktree, dirs: []string{modules, worktree + "/tools/tsc"},
			links: map[string]string{worktree + "/" + modules: "../../../../" + modules}, want: worktree},
		{name: "a link to nothing", from: worktree, dirs: []string{modules, worktree + "/tools/tsc"},
			links: map[string]string{worktree + "/" + modules: "gone"}, want: "."},
		{name: "a file", from: worktree, dirs: []string{modules, worktree + "/tools/tsc"}, files: []string{worktree + "/" + modules}, want: worktree},
		{name: "as far up as the walk goes", from: eightUp, dirs: []string{modules, eightUp}, want: "."},
		{name: "one further", from: eightUp + "/9", dirs: []string{modules, eightUp + "/9"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			top := realTemp(t)
			plantTools(t, top, tt.dirs, tt.files, tt.links)
			from, want := filepath.Join(top, tt.from), ""
			if tt.want != "" {
				want = filepath.Join(top, tt.want, "tools", "tsc")
			}
			if got, ok := toolsAbove(from); got != want || ok != (want != "") {
				t.Errorf("the tests take %q, %v, want %q", got, ok, want)
			}
			if got := fixture.AskMake(t, makefile, from, toolsExpr); got != want {
				t.Errorf("the Makefile sums %q, want %q", got, want)
			}
		})
	}
}

// A compiler replaced in the parent checkout changes a worktree's sum, and so do a file added and all of them gone; what
// is the same sums the same, a directory that holds a link to itself too.
func TestMakefileSumsTools(t *testing.T) {
	top := realTemp(t)
	lib := modules + "/typescript-latest/lib"
	plantTools(t, top, []string{lib, worktree}, nil, map[string]string{modules + "/node_modules": "."})
	seen := map[string]string{}
	for _, s := range []struct {
		name string
		do   func() error
	}{
		{"a compiler", func() error { return os.WriteFile(filepath.Join(top, lib, "tsc.js"), []byte("1"), filePerm) }},
		{"another", func() error { return os.WriteFile(filepath.Join(top, lib, "tsc.js"), []byte("2"), filePerm) }},
		{"a file more", func() error { return os.WriteFile(filepath.Join(top, lib, "lib.d.ts"), nil, filePerm) }},
		{"none", func() error { return os.RemoveAll(filepath.Join(top, modules)) }},
	} {
		if err := s.do(); err != nil {
			t.Fatal(err)
		}
		sum := fixture.AskMake(t, makefile, filepath.Join(top, worktree), sumExpr)
		if again := fixture.AskMake(t, makefile, filepath.Join(top, worktree), sumExpr); again != sum {
			t.Errorf("%s: summed %q, then %q", s.name, sum, again)
		}
		if other, ok := seen[sum]; ok {
			t.Errorf("%s: the sum of %s, %q", s.name, other, sum)
		}
		seen[sum] = s.name
	}
}
