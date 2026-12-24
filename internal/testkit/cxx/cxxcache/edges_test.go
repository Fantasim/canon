package cxxcache_test

import (
	"debug/elf"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/cxxcache"
)

const (
	usedDir    = "front/used.h/x"
	ownLoader  = "own/ld.so"
	ownLib     = "own/libsecond.so"
	auditLib   = "pre/libaudit.so"
	scriptPart = "script/part.ld"
	partLib    = "script/libinner.a"
	fixedTime  = 1700000000
	alien      = elf.EM_RISCV
	linkedText = "#include <pkg/used.h>\nint pick();\nint inner();\nint main() { return V + pick() + inner(); }\n"
	askingText = "#if __has_include(<asked.h>)\n#define V 4\n#else\n#define V 3\n#endif\nint pick();\nint inner();\nint main() { return V + pick() + inner(); }\n"
	otherV     = "#define V 9\n"
	auditText  = "extern \"C\" unsigned la_version(unsigned v) { return v; }\n"
)

// Whatever a test writes in a system stays in it: a name that is a link, or that lies behind one that leads out, is refused,
// and a new file takes a link's place without touching what it led to.
func TestSystemGuard(t *testing.T) {
	t.Parallel()
	_ = compilers(t)
	top := realDir(t)
	host := &project{dir: filepath.Join(top, "host")}
	host.write(t, "file", headerText)
	s := &system{project: project{dir: filepath.Join(top, "system")}}
	if err := os.Mkdir(s.dir, dirMode); err != nil {
		t.Fatal(err)
	}
	s.write(t, "own/file", "")
	s.link(t, filepath.Join(host.dir, "file"), "own/link")
	s.link(t, filepath.Join(host.dir, "new"), "own/gone")
	s.link(t, "file", "own/near")
	s.link(t, host.dir, "own/dir")
	for name, want := range map[string]bool{
		"own/file": true, "own/new": true, "new/new": true, "own/link": false, "own/gone": false, "own/near": false, "own/dir": false,
		"own/dir/file": false, "own/dir/new/new": false, "own/gone/new": false, "../host/file": false, "../new": false,
	} {
		if path, err := s.writable(name); (err == nil) != want {
			t.Errorf("%s: %q, %v, want it writable: %t", name, path, err, want)
		}
	}
	for _, name := range []string{"own/link", "own/gone"} {
		if err := create(filepath.Join(s.dir, name), []byte(changed), fileMode); err != nil {
			t.Error(err)
		}
	}
	_ = s.remove(t, "own/dir")
	entries, err := os.ReadDir(host.dir)
	if data, rerr := os.ReadFile(filepath.Join(host.dir, "file")); errors.Join(err, rerr) != nil || len(entries) != 1 || string(data) != headerText {
		t.Errorf("%d files outside, %q, %v, %v, want the one as it was", len(entries), data, err, rerr)
	}
}

// change is one change of a system set up for it: how many of a compile and a link it makes run again, and what the program
// of source then exits with.
type change struct {
	name, source string
	setup, edit  func(t *testing.T, s *system)
	runs, exit   int
}

// after follows each of changes in a system of its own.
func after(t *testing.T, changes []change) {
	t.Helper()
	each(t, func(t *testing.T, cc string) {
		for _, c := range changes {
			t.Run(c.name, func(t *testing.T) {
				follow(t, newSystem(t, cc), c.source, []update{{"first", c.setup, 2, wantExit}, {"nothing", idle, 0, wantExit}, {"changed", c.edit, c.runs, c.exit}})
			})
		}
	})
}

// A system header reached through a link is looked up by the name it was included by: gcc, left alone, names it by the
// link's target when that is shorter.
func TestMissLinkedHeader(t *testing.T) {
	t.Parallel()
	linked := func(t *testing.T, s *system) {
		s.write(t, "one.h", headerText)
		s.write(t, "two.h", otherV)
		s.link(t, "../one.h", "back/used.h")
	}
	linkedDir := func(t *testing.T, s *system) {
		s.write(t, "v1/used.h", headerText)
		s.write(t, "v2/used.h", otherV)
		s.link(t, "../v1", "back/pkg")
	}
	after(t, []change{
		{"a header's link turned", useText, linked, func(t *testing.T, s *system) { s.link(t, "../two.h", "back/used.h") }, 2, 9},
		{"in front of a linked header", useText, linked, writing(usedHeader, otherV), 2, 9},
		{"a directory's link turned", linkedText, linkedDir, func(t *testing.T, s *system) { s.link(t, "../v2", "back/pkg") }, 2, 9},
		{"in front of a linked directory", linkedText, linkedDir, writing("front/pkg/used.h", otherV), 2, 9},
	})
}

// A gcc that does not know the flag a traced compile adds is asked nothing more: its compiles run, and are never kept. A
// clang is not given the flag.
func TestUnknownTracingFlag(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache, driver := t.TempDir(), filepath.Join(t.TempDir(), filepath.Base(cc))
		writeDriver(t, driver, "#!/bin/sh\ncase \"$*\" in *canonical-system*) echo unknown flag >&2; exit 1;; esac\nexec '"+cc+"' \"$@\"\n")
		again := 0
		if filepath.Base(cc) == gplusplus {
			again = 1
		}
		for i, want := range []int{1, again} {
			p := newProject(t, driver, files())
			if n := ran(t, cache, p.cmd); n != want || p.exit(t) != wantExit {
				t.Errorf("compile %d ran %d times, want %d", i, n, want)
			}
		}
	})
}

// A compile that fails for the flag that traces it alone is run again as given, and never kept.
func TestRefusedTracingFlag(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache, driver := t.TempDir(), filepath.Join(t.TempDir(), filepath.Base(cc))
		writeDriver(t, driver, "#!/bin/sh\ncase \"$*\" in *'-###'*) ;; *canonical-system*) echo unknown flag >&2; exit 1;; esac\nexec '"+cc+"' \"$@\"\n")
		runs := []int{1, 0}
		if filepath.Base(cc) == gplusplus {
			runs = []int{2, 2}
		}
		for i, want := range runs {
			p := newProject(t, driver, files())
			p.cmd.Args = []string{driver, "-I", "inc", "-c", "-o", object, otherFile}
			n := ran(t, cache, p.cmd)
			if _, err := os.Stat(filepath.Join(p.dir, object)); n != want || err != nil {
				t.Errorf("compile %d ran %d times, want %d: %v", i, n, want, err)
			}
		}
	})
}

// A directory of a file's name is no file: the file that takes its place misses.
func TestMissKind(t *testing.T) {
	t.Parallel()
	after(t, []change{
		{"a header's", useText, writing(usedDir, ""), func(t *testing.T, s *system) { _ = s.remove(t, usedHeader); s.write(t, usedHeader, otherV) }, 2, 9},
		{"one asked for", askingText, writing("front/asked.h/x", ""), func(t *testing.T, s *system) {
			_ = s.remove(t, "front/asked.h")
			s.write(t, "front/asked.h", "")
		}, 2, wantExit + 1},
		{"a library's", useText, writing(earlyLib+"/x", ""), func(t *testing.T, s *system) { _ = s.remove(t, earlyLib); s.archive(t, earlyLib, otherText1) }, 1, wantExit + 1},
	})
}

// timed puts an assembler that exits with code at name, of one size and one time whatever the code.
func (s *system) timed(t *testing.T, name, code string) {
	t.Helper()
	path, at := s.at(t, name), time.Unix(fixedTime, 0)
	script := strings.Replace(asScript, "as", tool(t, "as"), 1) + "exit " + code + "\n"
	if err := errors.Join(create(path, []byte(script), dirMode), os.Chtimes(path, at, at)); err != nil {
		t.Fatal(err)
	}
}

// overwrite changes old to text in the file at name, in place, and sets its time back.
func (s *system) overwrite(t *testing.T, name, old, text string) {
	t.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	path, at := s.at(t, name), time.Unix(fixedTime, 0)
	data, err := os.ReadFile(path)
	if err := errors.Join(err, os.WriteFile(path, []byte(strings.Replace(string(data), old, text, 1)), dirMode), os.Chtimes(path, at, at)); err != nil {
		t.Fatal(err)
	}
}

// A tool is more than its size and time: another of the same, a link turned to it, or the same file written over, misses.
func TestMissToolOfOneSizeAndTime(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		s := newSystem(t, cc)
		s.timed(t, asTool, "0")
		counts(t, s, []update{
			{"first", idle, 2, 0},
			{"nothing", idle, 0, 0},
			{"another", func(t *testing.T, s *system) { s.timed(t, asTool, "1") }, 2, 0},
			{"written over", func(t *testing.T, s *system) { s.overwrite(t, asTool, "exit 1", "exit 0") }, 2, 0},
			{"a link", func(t *testing.T, s *system) {
				s.timed(t, "tools/as1", "0")
				s.timed(t, "tools/as2", "1")
				s.link(t, "as1", asTool)
			}, 2, 0},
			{"the link turned", func(t *testing.T, s *system) { s.link(t, "as2", asTool) }, 2, 0},
			{"nothing again", idle, 0, 0},
		})
	})
}

// A program needs its libraries wherever a loader may look: by an old run path, beside the loader it names, in a directory
// only another library names, and in either half of a list that ";" parts.
func TestMissLibraryPlace(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		s := newSystem(t, cc)
		s.link(t, loader(t), ownLoader)
		real := "-DREAL=\"" + tool(t, "ld") + "\""
		s.build(t, linkerTool, toolText, real, "-Lloaded", "-ldirect", "-Wl,--disable-new-dtags,-rpath,$ORIGIN/../loaded,--dynamic-linker="+filepath.Join(s.dir, ownLoader))
		counts(t, s, []update{
			{"first", idle, 2, 0},
			{"nothing", idle, 0, 0},
			{"by an old run path", replacing(directLib), 1, 0},
			{"beside the loader", copying(secondLib, ownLib), 1, 0},
		})
		s = newSystem(t, cc)
		s.build(t, "one/libdirect.so", "int direct() { return 0; }\n", "-shared", "-fPIC")
		s.build(t, "hub/libhub.so", "int direct();\nint hub() { return direct(); }\n", "-shared", "-fPIC", "-Lone", "-ldirect", "-Wl,-rpath,$ORIGIN/../two:$ORIGIN/../one")
		s.build(t, asTool, toolText, "-DREAL=\""+tool(t, "as")+"\"", "-Lone", "-ldirect", "-Wl,-rpath,$ORIGIN/../one")
		s.build(t, linkerTool, strings.ReplaceAll(toolText, "direct", "hub"), real, "-Lhub", "-Lone", "-lhub", "-Wl,-rpath,$ORIGIN/../hub,-rpath-link,one")
		s.env = []string{"LD_LIBRARY_PATH=/nonexistent;" + filepath.Join(s.dir, "semi")}
		counts(t, s, []update{
			{"first", idle, 2, 0},
			{"where only another library looks", copying("one/libdirect.so", "two/libdirect.so"), 1, 0},
			{"after a semicolon", copying("one/libdirect.so", "semi/libdirect.so"), 2, 0},
			{"nothing", idle, 0, 0},
		})
	})
}

// loader is the loader the host's linker names.
func loader(t *testing.T) string {
	t.Helper()
	file, err := elf.Open(tool(t, "ld"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	for _, prog := range file.Progs {
		if prog.Type == elf.PT_INTERP {
			name, err := io.ReadAll(prog.Open())
			if err != nil {
				t.Fatal(err)
			}
			return strings.TrimRight(string(name), "\x00")
		}
	}
	t.Fatal("the host's linker names no loader")
	return ""
}

// patch rewrites the ELF header of the 64-bit little-endian file at name.
func (s *system) patch(t *testing.T, name string, edit func(h *elf.Header64)) {
	t.Helper()
	path := s.at(t, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var h elf.Header64
	n, err := binary.Decode(data, binary.LittleEndian, &h)
	edit(&h)
	_, eerr := binary.Encode(data[:n], binary.LittleEndian, &h)
	if err := errors.Join(err, eerr, create(path, data, dirMode)); err != nil {
		t.Fatal(err)
	}
}

// The directories a linker asked as the driver runs it names, not those it names by itself, are searched.
func TestMissEmulationDirectory(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		s := newSystem(t, cc)
		emulated := filepath.Join(s.dir, "emulated")
		_ = s.remove(t, linkerTool)
		writeDriver(t, s.at(t, linkerTool), "#!/bin/sh\ncase \"$*\" in\n*-m*--verbose*) echo 'SEARCH_DIR(\""+emulated+"\");'; exit;;\n"+
			"*--verbose*) echo 'SEARCH_DIR(\"/nonexistent\");'; exit;;\nesac\nexec '"+tool(t, "ld")+"' -L'"+emulated+"' \"$@\"\n")
		follow(t, s, useText, []update{
			{"first", idle, 2, wantExit},
			{"in front", func(t *testing.T, s *system) { s.archive(t, "emulated/libpick.a", otherText1) }, 1, wantExit + 1},
			{"nothing", idle, 0, wantExit + 1},
		})
	})
}

// A name in a linker's script is looked for beside the script, which no search directory need hold.
func TestMissBesideScript(t *testing.T) {
	t.Parallel()
	after(t, []change{{"a name", useText, func(t *testing.T, s *system) {
		s.write(t, scriptLib, "INPUT ( "+filepath.Join(s.dir, scriptPart)+" )\n")
		s.write(t, scriptPart, "INPUT ( libinner.a )\n")
	}, func(t *testing.T, s *system) { s.archive(t, partLib, "int inner() { return 2; }\n") }, 1, wantExit + 2}})
}

// A file that changed while the compiler ran is not one the result can be kept under: the compiler may have read either.
func TestChangedDuringCompile(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache, p := t.TempDir(), newProject(t, cc, files())
		if _, err := cxxcache.Run(cache, p.cmd, func(cmd *exec.Cmd) ([]byte, error) {
			out, err := cxx.CompileFresh(cmd)
			p.write(t, headerFile, changed)
			return out, err
		}); err != nil {
			t.Fatal(err)
		}
		if kept := kept(t, cache); len(kept) != 0 {
			t.Errorf("kept %v", kept)
		}
		again := &exec.Cmd{Path: p.cmd.Path, Args: p.cmd.Args, Dir: p.dir}
		if n := ran(t, cache, again); n != 1 || p.exit(t) != wantExit+1 {
			t.Errorf("the changed file: %d compiles, want 1", n)
		}
	})
}
