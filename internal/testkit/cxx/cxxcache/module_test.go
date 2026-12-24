package cxxcache_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	jobEnv   = "CANON_CXXCACHE_TEST_JOB"
	ranFmt   = "ran=%d\n"
	unitFile = "pkg/main.cpp"
	repeats  = 5
)

// job is what a child process compiles, in order, each command from the directory Dir with Env added to the environment; it
// writes Front, when it names a file, before the last one.
type job struct {
	Cache, Dir, Front string
	Env               []string
	Commands          [][]string
}

// TestChild is the process child starts: it runs the job of jobEnv and prints how many compiles really ran.
func TestChild(t *testing.T) {
	data := os.Getenv(jobEnv)
	if data == "" {
		return
	}
	var j job
	if err := json.Unmarshal([]byte(data), &j); err != nil {
		t.Fatal(err)
	}
	n := 0
	for i, args := range j.Commands {
		if j.Front != "" && i == len(j.Commands)-1 {
			(&project{dir: filepath.Dir(j.Front)}).write(t, filepath.Base(j.Front), changed)
		}
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir, cmd.Env = j.Dir, append(os.Environ(), j.Env...)
		n += ran(t, j.Cache, cmd)
	}
	fmt.Printf(ranFmt, n)
}

// child runs j in a process of its own, whose package lies in tree and whose temporary directory holds neither tree nor
// anything beside it, and returns how many compiles ran. The process logs the files it asks for in log, as go test has it do.
func child(t *testing.T, tree, log string, j job) int {
	t.Helper()
	data, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestChild$", "-test.count=1", "-test.testlogfile="+log)
	cmd.Dir = filepath.Join(tree, "pkg")
	cmd.Env = append(os.Environ(), jobEnv+"="+string(data), "TMPDIR="+t.TempDir())
	out, err := cmd.CombinedOutput()
	var n int
	if _, serr := fmt.Sscanf(string(out), ranFmt, &n); err != nil || serr != nil {
		t.Fatalf("child: %v, %v\n%s", err, serr, out)
	}
	return n
}

// newTree writes a module holding texts, over files() with the sources under pkg, at a path of its own.
func newTree(t *testing.T, texts map[string]string) string {
	t.Helper()
	p := &project{dir: filepath.Join(t.TempDir(), "tree")}
	for name, text := range map[string]string{
		"go.mod": "module m\n", unitFile: mainText, "pkg/other.cpp": otherText, headerFile: headerText, deepFile: "",
	} {
		p.write(t, name, text)
	}
	for name, text := range texts {
		p.write(t, name, text)
	}
	return p.dir
}

// treeJob compiles one source of tree to an object and links it with the other, each named by its absolute path.
func treeJob(cc, cache, tree string) job {
	at := func(name string) string { return filepath.Join(tree, name) }
	flags := slices.Concat([]string{cc}, cxx.Flags, []string{"-I", at("inc")})
	return job{Cache: cache, Dir: filepath.Join(tree, "pkg"), Commands: [][]string{
		slices.Concat(flags, []string{"-c", "-o", at(object), at(unitFile)}),
		slices.Concat(flags, []string{"-o", at(program), at(object), at("pkg/other.cpp")}),
	}}
}

// Two copies of one tree at two paths share their results, a compile's and a link's; a header changed in one does not.
func TestHitAcrossTrees(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
		for i, want := range []struct {
			texts      map[string]string
			runs, exit int
		}{
			{nil, 2, wantExit},
			{nil, 0, wantExit},
			{map[string]string{headerFile: changed}, 2, wantExit + 1},
		} {
			tree := newTree(t, want.texts)
			n := child(t, tree, log, treeJob(cc, cache, tree))
			if got := (&project{dir: tree}).exit(t); n != want.runs || got != want.exit {
				t.Errorf("tree %d: %d compiles, exit %d, want %d and %d", i, n, got, want.runs, want.exit)
			}
		}
	})
}

// A test may write in the module or in its temporary directory between two compiles of one process: the header added in
// front of the one the first compile read misses.
func TestMissWithinProcess(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		tree := newTree(t, map[string]string{"front/unrelated.h": ""})
		j := treeJob(cc, t.TempDir(), tree)
		j.Front = filepath.Join(tree, "front", "sub", "v.h")
		build := slices.Concat([]string{cc}, cxx.Flags, []string{"-I", filepath.Join(tree, "front"), "-I", filepath.Join(tree, "inc"),
			"-o", filepath.Join(tree, program), "main.cpp", "other.cpp"})
		j.Commands = [][]string{build, build, build}
		if n := child(t, tree, filepath.Join(t.TempDir(), "log"), j); n != 2 {
			t.Errorf("in the module: %d compiles, want 2", n)
		}
		cache, p := t.TempDir(), newProject(t, cc, files())
		for i, want := range []int{1, 0, 1} {
			if i == 2 {
				p.write(t, "front/sub/v.h", changed)
			}
			again := &exec.Cmd{Path: p.cmd.Path, Args: p.cmd.Args, Dir: p.dir}
			if n := ran(t, cache, again); n != want {
				t.Errorf("in the temporary directory: compile %d ran %d times, want %d", i, n, want)
			}
		}
	})
}

// A source that names the module's root, or a result that does, is compiled every time and leaves nothing.
func TestModuleRootSpelled(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text func(tree string) string
	}{
		{"a source's absolute include", func(tree string) string { return "#include \"" + tree + "/inc/v.h\"\nint f() { return 0; }\n" }},
		{"a source's include through the root's name", func(string) string { return "#include \"../../tree/inc/v.h\"\nint f() { return 0; }\n" }},
		{"a result's __FILE__", func(string) string { return "extern const char* const at;\nconst char* const at = __FILE__;\n" }},
	}
	each(t, func(t *testing.T, cc string) {
		for _, tt := range tests {
			cache, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
			tree := newTree(t, nil)
			(&project{dir: tree}).write(t, unitFile, tt.text(tree))
			j := treeJob(cc, cache, tree)
			j.Commands = j.Commands[:1]
			for range 2 {
				if n := child(t, tree, log, j); n != 1 {
					t.Errorf("%s: %d compiles, want 1", tt.name, n)
				}
			}
			if kept := kept(t, cache); len(kept) != 0 {
				t.Errorf("%s: kept %v", tt.name, kept)
			}
		}
	})
}

// outsideJob builds tree's program repeats times against headers outside the module, front searched before lib.
func outsideJob(cc, cache, tree, outside string) job {
	args := slices.Concat([]string{cc}, cxx.Flags, []string{"-I", filepath.Join(outside, "front"), "-I", filepath.Join(outside, "lib"),
		"-o", filepath.Join(tree, program), "main.cpp", "other.cpp"})
	return job{Cache: cache, Dir: filepath.Join(tree, "pkg"), Commands: slices.Repeat([][]string{args}, repeats)}
}

// What lies outside the module and the temporary directory is read once per process, yet a change there between two
// processes misses: a header's byte, and a header added in front.
func TestOutsideReadOnce(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache, tree, log := t.TempDir(), newTree(t, nil), filepath.Join(t.TempDir(), "log")
		outside := &project{dir: t.TempDir()}
		outside.write(t, "lib/v.h", "")
		outside.write(t, "front/unrelated.h", "")
		for i, step := range []struct {
			file, text string
			runs, exit int
		}{
			{"lib/sub/v.h", headerText, 1, wantExit},
			{"lib/unrelated.h", "", 0, wantExit},
			{"lib/sub/v.h", changed, 1, wantExit + 1},
			{"front/sub/v.h", headerText, 1, wantExit},
		} {
			outside.write(t, step.file, step.text)
			n := child(t, tree, log, outsideJob(cc, cache, tree, outside.dir))
			if got := (&project{dir: tree}).exit(t); n != step.runs || got != step.exit {
				t.Errorf("step %d: %d compiles, exit %d, want %d and %d", i, n, got, step.runs, step.exit)
			}
			for line, times := range asked(t, log, outside.dir, "/usr/include") {
				if times != 1 {
					t.Errorf("step %d: %q %d times in one process", i, line, times)
				}
			}
		}
	})
}

// asked counts the lines of a test log that name a file under one of dirs; it fails when there is none.
func asked(t *testing.T, log string, dirs ...string) map[string]int {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for line := range strings.Lines(string(data)) {
		_, path, _ := strings.Cut(line, " ")
		if slices.ContainsFunc(dirs, func(dir string) bool { return strings.HasPrefix(path, dir) }) {
			counts[line]++
		}
	}
	if len(counts) == 0 {
		t.Error("the log names no file outside")
	}
	return counts
}
