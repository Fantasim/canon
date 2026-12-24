package cxxcache_test

import (
	"errors"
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
	usedHeader  = "front/used.h"
	strayHeader = "front/stray.h"
	strayTool   = "tools/stray"
	linkerTool  = "tools/ld"
	asTool      = "tools/as"
	startObject = "tools/crti.o"
	endObject   = "tools/crtn.o"
	directLib   = "loaded/libdirect.so"
	secondLib   = "loaded/libsecond.so"
	nearLib     = "loaded/near/libsecond.so"
	earlyLib    = "early/libpick.a"
	lateLib     = "late/libpick.a"
	sharedLib   = "late/libpick.so"
	innerLib    = "last/libinner.a"
	earlyInner  = "early/libinner.a"
	otherLib    = "alt/libother.a"
	pathLib     = "path/libsecond.so"
	levelLib    = "loaded/glibc-hwcaps/x86-64-v2/libsecond.so"
	scriptLib   = "late/libwrap.so"
	pluginLib   = "lib/bfd-plugins/plugin.so"
	backHeader  = "#include <sub/inner.h>\n#if __has_include(<asked.h>)\n#undef V\n#define V 4\n#endif\n"
	pickText    = "int pick() { return 0; }\n"
	otherText1  = "int pick() { return 1; }\n"
	innerText   = "int inner() { return 0; }\n"
	useText     = "#include <used.h>\nint pick();\nint inner();\nint main() { return V + pick() + inner(); }\n"
	asScript    = "#!/bin/sh\nexec as \"$@\"\n"
	toolText    = "#include <unistd.h>\nint direct();\nint main(int, char** argv) { return direct() != 0 || execv(REAL, argv) != 0; }\n"
)

// system is a compiler's surroundings a test may change as a package update would: a system root whose directories link
// to the host's, and tools, headers and libraries of its own, all searched by its driver.
type system struct {
	project
	root, driver string
	env          []string
}

// realDir is a new temporary directory, by its path without links.
func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// newSystem makes the surroundings of the compiler cc.
func newSystem(t *testing.T, cc string) *system {
	t.Helper()
	s := &system{project: project{dir: realDir(t)}}
	s.root, s.driver = filepath.Join(s.dir, "root"), filepath.Join(s.dir, "bin", filepath.Base(cc))
	s.env = []string{"LD_LIBRARY_PATH=" + filepath.Join(s.dir, filepath.Dir(pathLib))}
	s.open(t, s.libraries(t))
	s.open(t, filepath.Dir(located(t, "crtbegin.o")))
	for name, text := range map[string]string{
		"back/used.h": backHeader, "back/sub/inner.h": "#include \"beside.h\"\n", "back/beside.h": headerText, "front/first.h": "",
		scriptLib: "INPUT ( libinner.a )\n", "middle/first.h": "",
	} {
		s.write(t, name, text)
	}
	s.assembler(t, asTool)
	s.build(t, secondLib, "int second() { return 0; }\n", "-shared", "-fPIC")
	s.build(t, directLib, "int second();\nint direct() { return second(); }\n", "-shared", "-fPIC", "-Lloaded", "-lsecond", "-Wl,-rpath,$ORIGIN/near:$ORIGIN")
	s.build(t, linkerTool, toolText, "-DREAL=\""+tool(t, "ld")+"\"", "-Lloaded", "-ldirect", "-Wl,-rpath,$ORIGIN/../loaded")
	s.archive(t, lateLib, pickText)
	s.archive(t, otherLib, otherText1)
	s.archive(t, innerLib, innerText)
	s.copy(t, filepath.Join(s.libraries(t), "crti.o"), startObject)
	script := "#!/bin/sh\nlibraries='-L" + s.dir + "/early -L" + s.dir + "/late -L" + s.dir + "/last -lpick -lwrap'\n" +
		"for word; do case $word in -c|-E) libraries= ;; esac; done\n" +
		"exec '" + cc + "' --sysroot='" + s.root + "' -B'" + s.dir + "/tools/' -isystem '" + s.dir + "/front' -isystem '" + s.dir +
		"/middle' -isystem '" + s.dir + "/back' \"$@\" $libraries\n"
	writeDriver(t, s.at(t, filepath.Join("bin", filepath.Base(cc))), script)
	return s
}

// assembler puts a script that runs the host's assembler at name.
func (s *system) assembler(t *testing.T, name string) {
	t.Helper()
	writeDriver(t, s.at(t, name), strings.Replace(asScript, "as", tool(t, "as"), 1))
}

// tool is the host's own program name.
func tool(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// located is the directory of the file the host's g++ finds for name.
func located(t *testing.T, name string) string {
	t.Helper()
	out, err := exec.Command(compilers(t)[0], "-print-file-name="+name).Output()
	if err != nil {
		t.Fatal(err)
	}
	path, err := filepath.EvalSymlinks(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(path)
}

// libraries is the host's library directory, which the root holds a copy of.
func (s *system) libraries(t *testing.T) string { return located(t, "crti.o") }

// inside is the path of name in the system. It fails when a link, or "..", leads its directory out of the system: whatever
// a test writes or removes goes through here, and none may touch the host's own files.
func (s *system) inside(name string) (string, error) {
	path := filepath.Join(s.dir, name)
	there := filepath.Dir(path)
	for {
		if _, err := os.Lstat(there); err == nil {
			break
		}
		there = filepath.Dir(there)
	}
	real, err := filepath.EvalSymlinks(there)
	if err != nil {
		return "", err
	}
	if real != s.dir && !strings.HasPrefix(real, s.dir+"/") {
		return "", fmt.Errorf("%s leads out of the system, to %s", name, real)
	}
	return path, nil
}

// writable is inside for a file about to be written: a link there is refused, wherever it leads.
func (s *system) writable(name string) (string, error) {
	path, err := s.inside(name)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s is a link", name)
	}
	return path, nil
}

// at is the path of name in the system, to write there, its directory made.
func (s *system) at(t *testing.T, name string) string {
	t.Helper()
	path, err := s.writable(name)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), dirMode)
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// remove takes away what is at name, a link itself and never what it leads to, and returns the path.
func (s *system) remove(t *testing.T, name string) string {
	t.Helper()
	path, err := s.inside(name)
	if err == nil {
		err = errors.Join(os.MkdirAll(filepath.Dir(path), dirMode), os.RemoveAll(path))
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// link puts a link to the path to at name.
func (s *system) link(t *testing.T, to, name string) {
	t.Helper()
	if err := os.Symlink(to, s.remove(t, name)); err != nil {
		t.Fatal(err)
	}
}

// write writes one file of the system.
func (s *system) write(t *testing.T, name, text string) {
	t.Helper()
	if err := create(s.at(t, name), []byte(text), fileMode); err != nil {
		t.Fatal(err)
	}
}

// open makes the host's directory dir, below /usr or /lib, one of the root's own, whose entries link to the host's: none
// when the host has no such directory.
func (s *system) open(t *testing.T, dir string) {
	t.Helper()
	top := dir == filepath.Dir(dir)
	if !top {
		s.open(t, filepath.Dir(dir))
	}
	if info, err := os.Lstat(filepath.Join(s.root, dir)); err == nil && info.IsDir() {
		return
	}
	at := s.remove(t, filepath.Join("root", dir))
	if err := os.Mkdir(at, dirMode); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if top && e.Name() != "usr" && !strings.HasPrefix(e.Name(), "lib") {
			continue
		}
		target, err := os.Readlink(filepath.Join(dir, e.Name()))
		if err != nil || filepath.IsAbs(target) {
			target = filepath.Join(dir, e.Name())
		}
		if err := os.Symlink(target, filepath.Join(at, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
}

// build compiles text with the host's g++ to the program or library name, from the system's directory.
func (s *system) build(t *testing.T, name, text string, args ...string) {
	t.Helper()
	src := name + ".cpp"
	s.write(t, src, text)
	cmd := exec.Command(compilers(t)[0], slices.Concat([]string{"-o", s.at(t, name), src}, args)...)
	cmd.Dir = s.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// archive makes the static library name of text.
func (s *system) archive(t *testing.T, name, text string) {
	t.Helper()
	s.build(t, name+".o", text, "-c")
	cmd := exec.Command(tool(t, "ar"), "rcsD", s.at(t, name), name+".o")
	cmd.Dir = s.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// copy puts the bytes of the file from, and a zero byte after them for each of more, at name, as an update does: in a
// new file that takes the old one's place.
func (s *system) copy(t *testing.T, from, name string, more ...byte) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	made, at := s.at(t, name+".new"), s.at(t, name)
	if err := errors.Join(create(made, append(data, more...), dirMode), os.Rename(made, at)); err != nil {
		t.Fatal(err)
	}
}

// replace puts a file that does the same in the place of name.
func (s *system) replace(t *testing.T, name string) {
	t.Helper()
	s.copy(t, filepath.Join(s.dir, name), name, '\n')
}

// compiles are how many of a compile and a link of tree the system's driver really ran, in a new process.
func (s *system) compiles(t *testing.T, cache, tree string) int {
	t.Helper()
	at := func(name string) string { return filepath.Join(tree, name) }
	flags := slices.Concat([]string{s.driver}, cxx.Flags)
	return child(t, tree, filepath.Join(t.TempDir(), "log"), job{
		Cache: cache, Dir: filepath.Join(tree, "pkg"), Env: s.env,
		Commands: [][]string{
			slices.Concat(flags, []string{"-c", "-o", at(object), at(unitFile)}),
			slices.Concat(flags, []string{"-o", at(program), at(object)}),
		},
	})
}

// update is one change of a system, how many of a compile and a link it makes run again, and what the program then exits
// with: the program a cache gives back is the one a compile would make.
type update struct {
	name       string
	edit       func(t *testing.T, s *system)
	runs, exit int
}

// apply makes updates in order to a system of cc, each followed by the same compile and link through one cache.
func apply(t *testing.T, cc string, updates []update) {
	t.Helper()
	follow(t, newSystem(t, cc), useText, slices.Concat([]update{{"nothing kept yet", idle, 2, wantExit}}, updates))
}

// follow is apply for a system and the source of its program.
func follow(t *testing.T, s *system, source string, updates []update) {
	t.Helper()
	cache, tree := t.TempDir(), newTree(t, map[string]string{unitFile: source})
	for _, u := range updates {
		u.edit(t, s)
		n := s.compiles(t, cache, tree)
		if got := (&project{dir: tree}).exit(t); n != u.runs || got != u.exit {
			t.Errorf("%s: %d compiles, exit %d, want %d and %d", u.name, n, got, u.runs, u.exit)
		}
	}
}

// writing is an update that writes text at name; removing takes name away, replacing puts the like in its place.
func writing(name, text string) func(*testing.T, *system) {
	return func(t *testing.T, s *system) { t.Helper(); s.write(t, name, text) }
}

func removing(name string) func(*testing.T, *system) {
	return func(t *testing.T, s *system) { t.Helper(); _ = s.remove(t, name) }
}

func replacing(name string) func(*testing.T, *system) {
	return func(t *testing.T, s *system) { t.Helper(); s.replace(t, name) }
}

func copying(from, name string) func(*testing.T, *system) {
	return func(t *testing.T, s *system) { t.Helper(); s.copy(t, filepath.Join(s.dir, from), name) }
}

// A package update that touches nothing a compile, a link or the compiler reads keeps every result, though it changes
// the time of a directory they search.
func TestHitUnrelatedUpdate(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		stray := func(s *system) string { return filepath.Join("root", s.libraries(t), "libstray.so.0") }
		apply(t, cc, []update{
			{"a library added", func(t *testing.T, s *system) { s.write(t, stray(s), "") }, 0, wantExit},
			{"a library replaced", func(t *testing.T, s *system) { s.replace(t, stray(s)) }, 0, wantExit},
			{"a library removed", func(t *testing.T, s *system) { s.remove(t, stray(s)) }, 0, wantExit},
			{"a header added", writing(strayHeader, ""), 0, wantExit},
			{"a header replaced", replacing(strayHeader), 0, wantExit},
			{"a header removed", removing(strayHeader), 0, wantExit},
			{"a program added", writing(strayTool, ""), 0, wantExit},
			{"a program replaced", replacing(strayTool), 0, wantExit},
			{"a program removed", removing(strayTool), 0, wantExit},
		})
	})
}

// What a program of the compiler is made of misses: itself, and every library it loads, at any depth.
func TestMissToolUpdate(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		apply(t, cc, []update{
			{"the linker replaced", replacing(linkerTool), 1, wantExit},
			{"the linker installed again", copying(linkerTool, linkerTool), 1, wantExit},
			{"the assembler replaced", replacing(asTool), 2, wantExit},
			{"the assembler gone", removing(asTool), 2, wantExit},
			{"an assembler appears", func(t *testing.T, s *system) { s.assembler(t, asTool) }, 2, wantExit},
			{"a library the linker loads replaced", replacing(directLib), 1, wantExit},
			{"a library that one loads replaced", replacing(secondLib), 1, wantExit},
			{"a library in front of that", copying(secondLib, nearLib), 1, wantExit},
			{"a library on LD_LIBRARY_PATH", copying(secondLib, pathLib), 1, wantExit},
			{"a library for the host's processor", copying(secondLib, levelLib), 1, wantExit},
			{"a plugin of the linker added", copying(secondLib, pluginLib), 1, wantExit},
			{"a plugin of the linker replaced", replacing(pluginLib), 1, wantExit},
			{"nothing", func(*testing.T, *system) {}, 0, wantExit},
		})
	})
}

// A header the compiler would now take in the place of one it read misses: in front of it, between it and the one that
// includes the next, beside a system header that quotes it, or asked for by __has_include.
func TestMissHeaderUpdate(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		apply(t, cc, []update{
			{"asked for", writing("front/asked.h", ""), 2, wantExit + 1},
			{"no longer there", removing("front/asked.h"), 0, wantExit},
			{"in front", writing(usedHeader, "#include_next <used.h>\n"), 1, wantExit}, // the object is the same: its link is kept
			{"the next one", writing("middle/used.h", "#define V 6\n"), 2, 6},
			{"gone", removing(usedHeader), 1, 6},
			{"all gone", removing("middle/used.h"), 0, wantExit},
			{"beside the header that quotes it", writing("back/sub/beside.h", "#define V 7\n"), 2, 7},
		})
	})
}

// What a linker would now take in the place of a file it read misses, and only the link: a library in front, in a
// directory that was not there too, a shared one beside the static one, a name a linker script gives, a startup object.
func TestMissLibraryUpdate(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		apply(t, cc, []update{
			{"in a new directory in front", func(t *testing.T, s *system) { s.write(t, "early/first", ""); s.archive(t, earlyLib, otherText1) }, 1, wantExit + 1},
			{"gone", removing("early"), 0, wantExit},
			{"shared beside the static one", func(t *testing.T, s *system) { s.write(t, sharedLib, "INPUT ( "+filepath.Join(s.dir, otherLib)+" )\n") }, 1, wantExit + 1},
			{"a static one in front of the shared", func(t *testing.T, s *system) {
				s.write(t, "early/first", "")
				s.archive(t, earlyLib, "int pick() { return 2; }\n")
			}, 1, wantExit + 2},
			{"that one gone", removing("early"), 0, wantExit + 1},
			{"no longer shared", removing(sharedLib), 0, wantExit},
			{"a script's name in front", func(t *testing.T, s *system) {
				s.write(t, "early/first", "")
				s.archive(t, earlyInner, "int inner() { return 2; }\n")
			}, 1, wantExit + 2},
			{"the script's name gone", removing("early"), 0, wantExit},
			{"a startup object replaced", replacing(startObject), 1, wantExit},
			{"a startup object in front", func(t *testing.T, s *system) { s.copy(t, filepath.Join(s.libraries(t), "crtn.o"), endObject) }, 1, wantExit},
			{"nothing", func(*testing.T, *system) {}, 0, wantExit},
		})
	})
}
