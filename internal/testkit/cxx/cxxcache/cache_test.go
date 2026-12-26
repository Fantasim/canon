package cxxcache_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/cxxcache"
)

const (
	mainFile   = "main.cpp"
	mainText   = "#include \"sub/v.h\"\n#include <string>\nint other();\nint main() { return V + int(std::string(\"ab\").size()) + other() - 2; }\n"
	otherFile  = "other.cpp"
	otherText  = "#include <v.h>\nint other() { return 0; }\n"
	headerFile = "inc/sub/v.h"
	deepFile   = "inc/v.h"
	headerText = "#define V 3\n"
	changed    = "#define V 4\n"
	guarded    = "#define V 3\n#if __has_include(<late.h>)\n#undef V\n#define V 4\n#endif\n"
	program    = "prog"
	object     = "main.o"
	dirMode    = 0o755
	fileMode   = 0o644
	wantExit   = 3
	builders   = 8
)

// project is one compile's directory and command, as a test under t.TempDir makes it.
type project struct {
	dir string
	cmd *exec.Cmd
}

// files are the sources of a project by path.
func files() map[string]string {
	return map[string]string{mainFile: mainText, otherFile: otherText, headerFile: headerText, deepFile: ""}
}

// newProject writes texts in a new directory and makes the command that builds a program of them, relative to it.
func newProject(t *testing.T, cc string, texts map[string]string, extra ...string) *project {
	t.Helper()
	p := &project{dir: t.TempDir()}
	for name, text := range texts {
		p.write(t, name, text)
	}
	args := slices.Concat(cxx.Flags, extra, []string{"-I", "front", "-I", "inc", "-o", filepath.Join(p.dir, program), mainFile, otherFile})
	p.cmd = exec.Command(cc, args...)
	p.cmd.Dir = p.dir
	return p
}

// write writes one file of the project.
func (p *project) write(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join(p.dir, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), dirMode), create(path, []byte(text), fileMode)); err != nil {
		t.Fatal(err)
	}
}

// exit runs the project's program and returns its exit code.
func (p *project) exit(t *testing.T) int {
	t.Helper()
	err := exec.Command(filepath.Join(p.dir, program)).Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if exit == nil {
		return 0
	}
	return exit.ExitCode()
}

// create makes a new file at path, in the place of what is there: a link is taken away, never followed. No process may be
// forked while a program is open for writing: the child of a parallel test would hold it, and running it would fail with
// "text file busy".
func create(path string, data []byte, mode os.FileMode) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// writeDriver writes a compiler script that the test then runs.
func writeDriver(t *testing.T, path, text string) {
	t.Helper()
	if err := create(path, []byte(text), dirMode); err != nil {
		t.Fatal(err)
	}
}

// counter is a Runner that counts the compiles that really ran.
type counter struct {
	mu   sync.Mutex
	runs int
}

func (c *counter) run(cmd *exec.Cmd) ([]byte, error) {
	c.mu.Lock()
	c.runs++
	c.mu.Unlock()
	return cxx.CompileFresh(cmd)
}

// ran compiles cmd through the cache at dir and returns how many compiles that took.
func ran(t *testing.T, dir string, cmd *exec.Cmd) int {
	t.Helper()
	var c counter
	if out, err := cxxcache.Run(dir, cmd, c.run); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return c.runs
}

// compilers are the C++ compiler rows of a Linux host; the test skips on any other, which the cache does not serve.
func compilers(t *testing.T) []string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the cache serves Linux hosts only")
	}
	return cxx.Compilers(t)
}

// each runs f for every C++ compiler row, in parallel.
func each(t *testing.T, f func(t *testing.T, cc string)) {
	t.Helper()
	for _, cc := range compilers(t) {
		t.Run(filepath.Base(cc), func(t *testing.T) {
			t.Parallel()
			f(t, cc)
		})
	}
}

// A compile whose inputs did not change is not run again, from another directory too, and its program runs.
func TestHit(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache := t.TempDir()
		first, second := newProject(t, cc, files()), newProject(t, cc, files())
		if n := ran(t, cache, first.cmd); n != 1 {
			t.Fatalf("first compile ran %d times", n)
		}
		if n := ran(t, cache, second.cmd); n != 0 {
			t.Errorf("the same compile ran %d times", n)
		}
		if a, b := first.exit(t), second.exit(t); a != wantExit || b != wantExit {
			t.Errorf("programs exit %d and %d, want %d", a, b, wantExit)
		}
	})
}

// PATH alone changes nothing: two sessions whose PATH differs but finds the same tools share a result.
func TestHitAcrossPaths(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache := t.TempDir()
		ran(t, cache, newProject(t, cc, files()).cmd)
		p := newProject(t, cc, files())
		p.cmd.Env = append(os.Environ(), "PATH="+t.TempDir()+string(os.PathListSeparator)+os.Getenv("PATH"))
		if n := ran(t, cache, p.cmd); n != 0 || p.exit(t) != wantExit {
			t.Errorf("ran %d compiles, want none", n)
		}
	})
}

// A tool the driver finds on PATH is part of the compiler: another "as" in front misses.
func TestMissToolOnPath(t *testing.T) {
	t.Parallel()
	cache, bin := t.TempDir(), t.TempDir()
	driver := filepath.Join(bin, "g++")
	script := "#!/bin/sh\ncase \"$1\" in -print-prog-name=as) echo as; exit;; esac\nexec '" + compilers(t)[0] + "' \"$@\"\n"
	writeDriver(t, driver, script)
	for i, want := range []int{1, 0, 1} {
		p := newProject(t, driver, files())
		if i == 2 {
			front := t.TempDir()
			if err := os.WriteFile(filepath.Join(front, "as"), nil, dirMode); err != nil {
				t.Fatal(err)
			}
			p.cmd.Env = append(os.Environ(), "PATH="+front+string(os.PathListSeparator)+os.Getenv("PATH"))
		}
		if n := ran(t, cache, p.cmd); n != want {
			t.Errorf("compile %d ran %d times, want %d", i, n, want)
		}
	}
}

// Every input that can change the result misses: each case differs from a compile that would hit by one thing.
func TestMiss(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// first are the files of the kept compile, over files(); edit changes the second project.
		first map[string]string
		edit  func(t *testing.T, p *project)
		exit  int
	}{
		{"a header's byte", nil, func(t *testing.T, p *project) { p.write(t, headerFile, changed) }, wantExit + 1},
		{"a source's byte", nil, func(t *testing.T, p *project) { p.write(t, otherFile, otherText+"\n") }, wantExit},
		{"a flag's value", nil, func(_ *testing.T, p *project) { swap(p.cmd, "-O1", "-O2") }, wantExit},
		{"a flag added", nil, func(_ *testing.T, p *project) { p.cmd.Args = append(p.cmd.Args, "-DX") }, wantExit},
		{"a header in front", nil, func(t *testing.T, p *project) { p.write(t, "front/sub/v.h", changed) }, wantExit + 1},
		{"a header beside the source", nil, func(t *testing.T, p *project) { p.write(t, "sub/v.h", changed) }, wantExit + 1},
		{"a system header in front", nil, func(t *testing.T, p *project) {
			p.write(t, "front/string", "#pragma GCC system_header\n#include_next <string>\n")
		}, wantExit},
		{"a __has_include answered", map[string]string{headerFile: guarded}, func(t *testing.T, p *project) { p.write(t, "front/late.h", "") }, wantExit + 1},
		{"a variable -v does not show", nil, func(_ *testing.T, p *project) { p.cmd.Env = append(os.Environ(), "SOURCE_DATE_EPOCH=1") }, wantExit},
		{"an environment variable", nil, func(_ *testing.T, p *project) { p.cmd.Env = append(os.Environ(), "CPATH="+os.TempDir()) }, wantExit},
	}
	each(t, func(t *testing.T, cc string) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				cache, texts := t.TempDir(), files()
				for name, text := range tt.first {
					texts[name] = text
				}
				ran(t, cache, newProject(t, cc, texts).cmd)
				if n := ran(t, cache, newProject(t, cc, texts).cmd); n != 0 {
					t.Fatalf("the unchanged compile ran %d times", n)
				}
				p := newProject(t, cc, texts)
				tt.edit(t, p)
				if n := ran(t, cache, p.cmd); n != 1 {
					t.Errorf("ran %d compiles, want 1", n)
				}
				if got := p.exit(t); got != tt.exit {
					t.Errorf("program exits %d, want %d", got, tt.exit)
				}
			})
		}
	})
}

// -fshort-enums changes the bytes written and no other file: it is kept, and answers no compile without it.
func TestHitShortEnums(t *testing.T) {
	t.Parallel()
	texts := map[string]string{mainFile: "enum E { A };\nint main() { return int(sizeof(E)); }\n", otherFile: "int other();\nint other() { return 0; }\n"}
	each(t, func(t *testing.T, cc string) {
		cache := t.TempDir()
		for i, tt := range []struct {
			flags      []string
			runs, exit int
		}{{nil, 1, 4}, {[]string{"-fshort-enums"}, 1, 1}, {[]string{"-fshort-enums"}, 0, 1}, {nil, 0, 4}} {
			p := newProject(t, cc, texts, tt.flags...)
			if n := ran(t, cache, p.cmd); n != tt.runs || p.exit(t) != tt.exit {
				t.Errorf("compile %d ran %d times, want %d, and its program must exit %d", i, n, tt.runs, tt.exit)
			}
		}
	})
}

// swap replaces the argument from of cmd.
func swap(cmd *exec.Cmd, from, to string) { cmd.Args[slices.Index(cmd.Args, from)] = to }

// One changed byte of the compiler's own file misses, whatever it prints of itself.
func TestMissCompilerIdentity(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache, driver := t.TempDir(), filepath.Join(t.TempDir(), "g++")
		script := "#!/bin/sh\nexec '" + cc + "' \"$@\"\n"
		for i, text := range []string{script, script, script + "#\n"} {
			writeDriver(t, driver, text)
			want := 1 - i%2
			if n := ran(t, cache, newProject(t, driver, files()).cmd); n != want {
				t.Errorf("compile %d ran %d times, want %d", i, n, want)
			}
		}
	})
}

// An object linked is an input by its bytes, not its name.
func TestLinkedObject(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache := t.TempDir()
		build := func(header, name string) (compiled, linked int, p *project) {
			texts := files()
			texts[headerFile] = header
			p = newProject(t, cc, texts)
			link := *p.cmd
			p.cmd.Args = slices.Concat([]string{cc}, cxx.Flags, []string{"-I", "inc", "-c", "-o", name, mainFile})
			compiled = ran(t, cache, p.cmd)
			link.Args = slices.Concat([]string{cc}, cxx.Flags, []string{"-I", "inc", "-o", program, name, otherFile})
			return compiled, ran(t, cache, &link), p
		}
		if c, l, p := build(headerText, object); c != 1 || l != 1 || p.exit(t) != wantExit {
			t.Errorf("first build: %d compiles, %d links", c, l)
		}
		if c, l, p := build(headerText, "renamed.o"); c != 0 || l != 0 || p.exit(t) != wantExit {
			t.Errorf("same bytes: %d compiles, %d links, want none", c, l)
		}
		if c, l, p := build(changed, object); c != 1 || l != 1 || p.exit(t) != wantExit+1 {
			t.Errorf("changed object: %d compiles, %d links, want one each", c, l)
		}
	})
}

// A failure is returned as the compiler gave it and never kept, a link's or one that writes no file: it runs every time, and
// the repaired source compiles.
func TestFailureNeverKept(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, header, says string }{
		{"compile", "#define V undeclared_name\n", "undeclared_name"},
		{"link", "extern int missing_symbol;\n#define V missing_symbol\n", "missing_symbol"},
	}
	each(t, func(t *testing.T, cc string) {
		for _, tt := range tests {
			cache, texts := t.TempDir(), files()
			texts[headerFile] = tt.header
			fails(t, cache, tt.says, func() *exec.Cmd { return newProject(t, cc, texts).cmd })
			if n := ran(t, cache, newProject(t, cc, files()).cmd); n != 1 {
				t.Errorf("%s: the repaired source ran %d compiles, want 1", tt.name, n)
			}
		}
		texts := files()
		texts[headerFile] = tests[0].header
		fails(t, t.TempDir(), tests[0].says, func() *exec.Cmd {
			cmd := newProject(t, cc, texts).cmd
			cmd.Args = slices.Concat([]string{cc}, []string{"-fsyntax-only", "-I", "inc", mainFile})
			return cmd
		})
	})
}

// fails runs what command makes twice through the cache at dir: each run must reach the compiler, fail saying says, and leave nothing.
func fails(t *testing.T, dir, says string, command func() *exec.Cmd) {
	t.Helper()
	for range 2 {
		var c counter
		out, err := cxxcache.Run(dir, command(), c.run)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || c.runs == 0 || !strings.Contains(string(out), says) {
			t.Errorf("%d runs, error %v, output:\n%s", c.runs, err, out)
		}
	}
	if kept := kept(t, dir); len(kept) != 0 {
		t.Errorf("kept %v", kept)
	}
}

// kept are the files under a cache directory.
func kept(t *testing.T, cache string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(cache, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			found = append(found, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// What the key cannot cover runs every time and leaves nothing: the clock, a result naming its directory, an unknown or host-dependent flag, a stream.
func TestNeverKept(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func(t *testing.T, p *project)
	}{
		{"the clock", func(t *testing.T, p *project) {
			p.write(t, otherFile, otherText+"extern const char* const at;\nconst char* const at = __TIME__;\n")
		}},
		{"its directory", func(t *testing.T, p *project) {
			p.write(t, otherFile, otherText+"extern const char* const at;\nconst char* const at = __FILE__;\n")
			swap(p.cmd, otherFile, filepath.Join(p.dir, otherFile))
		}},
		{"a run directory spelled", func(t *testing.T, p *project) {
			p.write(t, otherFile, "#include \"../"+filepath.Base(p.dir)+"/inc/v.h\"\nint other() { return 0; }\n")
		}},
		{"another name for __has_include in the arguments", func(_ *testing.T, p *project) { p.cmd.Args = append(p.cmd.Args, "-DHAS=__has_include") }},
		{"another name for __has_include in a header", func(t *testing.T, p *project) {
			p.write(t, headerFile, headerText+"#define HAS(x) __has_\\\ninclude(<x>)\n#if HAS(late.h)\n#endif\n")
		}},
		{"a file the assembler includes", func(t *testing.T, p *project) {
			p.write(t, "front/a.inc", "")
			p.write(t, otherFile, otherText+"asm(\".include \\\"front/a.inc\\\"\");\n")
		}},
		{"a relative directory in the environment", func(_ *testing.T, p *project) { p.cmd.Env = append(os.Environ(), "CPATH=/nonexistent:front") }},
		{"an unknown flag", func(_ *testing.T, p *project) { p.cmd.Args = append(p.cmd.Args, "-fno-ident") }},
		{"the host's CPU", func(_ *testing.T, p *project) { p.cmd.Args = append(p.cmd.Args, "-march=native") }},
		{"standard input", func(_ *testing.T, p *project) { p.cmd.Stdin = strings.NewReader("") }},
	}
	each(t, func(t *testing.T, cc string) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				cache := t.TempDir()
				for range 2 {
					p := newProject(t, cc, files())
					tt.edit(t, p)
					if n := ran(t, cache, p.cmd); n != 1 {
						t.Errorf("ran %d compiles, want 1", n)
					}
				}
				if kept := kept(t, cache); len(kept) != 0 {
					t.Errorf("kept %v", kept)
				}
			})
		}
	})
}

// A kept program whose bytes were damaged is compiled again, not handed out.
func TestDamagedResult(t *testing.T) {
	t.Parallel()
	cc, cache := compilers(t)[0], t.TempDir()
	ran(t, cache, newProject(t, cc, files()).cmd)
	for _, path := range kept(t, cache) {
		if filepath.Base(path) == "out" {
			if err := os.Truncate(path, 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	p := newProject(t, cc, files())
	if n := ran(t, cache, p.cmd); n != 1 || p.exit(t) != wantExit {
		t.Errorf("damaged result: %d compiles, want 1", n)
	}
}

// What a compile prints is given back with its result, and -fsyntax-only and -o /dev/null are kept though they write nothing.
func TestPrintedAndNoOutput(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache := t.TempDir()
		for _, output := range [][]string{{"-fsyntax-only"}, {"-c", "-o", os.DevNull}} {
			var printed [2]string
			var c counter
			for i := range printed {
				texts := files()
				texts[otherFile] = "int f() { int unused = 0; return 1; }\n"
				cmd := exec.Command(cc, slices.Concat([]string{"-Wall"}, output, []string{otherFile})...)
				cmd.Dir = newProject(t, cc, texts).dir
				out, err := cxxcache.Run(cache, cmd, c.run)
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				printed[i] = string(out)
			}
			if c.runs != 1 || printed[0] != printed[1] || !strings.Contains(printed[1], "unused") {
				t.Errorf("%v: %d compiles, printed %q then %q", output, c.runs, printed[0], printed[1])
			}
		}
	})
}

// Identical compiles asked for at once compile once.
func TestConcurrentSame(t *testing.T) {
	t.Parallel()
	cc, cache := compilers(t)[0], t.TempDir()
	var c counter
	var wg sync.WaitGroup
	projects := make([]*project, builders)
	errs := make([]error, builders)
	for i := range projects {
		projects[i] = newProject(t, cc, files())
		wg.Go(func() { _, errs[i] = cxxcache.Run(cache, projects[i].cmd, c.run) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil || c.runs != 1 {
		t.Errorf("%d compiles, want 1: %v", c.runs, err)
	}
	for _, p := range projects {
		if got := p.exit(t); got != wantExit {
			t.Errorf("program exits %d, want %d", got, wantExit)
		}
	}
}
