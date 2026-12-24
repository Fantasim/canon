package cxxcache_test

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	gplusplus  = "g++"
	lldName    = "ld.lld"
	bfdTool    = "ld.bfd"
	depLib     = "late/libdep.so"
	needLib    = "root/opt/second/libneed.so"
	firstNeed  = "root/opt/first/libneed.so"
	loaderConf = "root/etc/ld.so.conf"
	runNeed    = "run/second/libneed.so"
	firstRun   = "run/first/libneed.so"
	preload    = "pre/libpre.so"
	ltoPlugin  = "tools/liblto_plugin.so"
	needText   = "int need() { return 0; }\n"
	depText    = "int need();\nint dep() { return need(); }\n"
	pluginText = "int onload() { return 0; }\n"
	mystery    = "#!/bin/sh\ncase \"$*\" in *--verbose*) echo mystery; exit;; esac\nexec ld \"$@\"\n"
)

// counts checks how many of a compile and a link run after each of updates, whose exits it does not read.
func counts(t *testing.T, s *system, updates []update) {
	t.Helper()
	cache, tree := t.TempDir(), newTree(t, map[string]string{unitFile: useText})
	for _, u := range updates {
		u.edit(t, s)
		if n := s.compiles(t, cache, tree); n != u.runs {
			t.Errorf("%s: %d compiles, want %d", u.name, n, u.runs)
		}
	}
}

// idle is an update that changes nothing.
func idle(*testing.T, *system) {}

// clang picks the newest gcc installation: one that appears misses, though every file read stays the same. gcc has its own.
func TestMissNewInstallation(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		runs := 2
		if filepath.Base(cc) == gplusplus {
			runs = 0
		}
		counts(t, newSystem(t, cc), []update{{"first", idle, 2, 0}, {"nothing", idle, 0, 0}, {"a newer one", func(t *testing.T, s *system) {
			own := located(t, "crtbegin.o")
			s.link(t, own, filepath.Join("root", filepath.Dir(own), "99"))
		}, runs, 0}})
	})
}

// GNU ld looks for a library another one needs in the directories of the loader's configuration: one that appears in front
// there misses, and an unrelated one does not.
func TestMissNeededLibrary(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		s := newSystem(t, cc)
		s.write(t, loaderConf, "include ld.so.conf.d/*.conf # the rest\n")
		s.write(t, loaderConf+".d/a.conf", "/opt/first\n/opt/second\n")
		s.write(t, "root/opt/first/first", "")
		s.build(t, needLib, needText, "-shared", "-fPIC")
		s.build(t, depLib, depText, "-shared", "-fPIC", "-Lroot/opt/second", "-lneed")
		s.write(t, scriptLib, "INPUT ( libinner.a libdep.so )\n")
		s.archive(t, innerLib, "int dep();\nint inner() { return dep(); }\n")
		s.env = append(s.env, "LD_RUN_PATH="+filepath.Join(s.dir, "embedded"))
		counts(t, s, []update{
			{"first", idle, 2, 0},
			{"an unrelated one in front", copying(needLib, "root/opt/first/libstray.so"), 0, 0},
			{"in front", copying(needLib, firstNeed), 1, 0},
			{"replaced", replacing(firstNeed), 1, 0},
			{"the directories in another order", writing(loaderConf+".d/a.conf", "/opt/second\n/opt/first\n"), 1, 0},
			{"on LD_LIBRARY_PATH", copying(needLib, "path/libneed.so"), 1, 0},
			{"on LD_RUN_PATH", copying(needLib, "embedded/libneed.so"), 1, 0},
			{"in a run path of the library", func(t *testing.T, s *system) {
				s.copy(t, filepath.Join(s.dir, needLib), runNeed)
				s.build(t, depLib, depText, "-shared", "-fPIC", "-Lroot/opt/second", "-lneed", "-Wl,-rpath,"+s.dir+"/run/first:"+s.dir+"/run/second")
			}, 1, 0},
			{"in front in the run path", copying(needLib, firstRun), 1, 0},
			{"nothing", idle, 0, 0},
		})
	})
}

// scriptDirs are the directories under /usr/local the host's linker searches last by its own script.
func scriptDirs(t *testing.T) (before, last string) {
	t.Helper()
	out, err := exec.Command(tool(t, "ld"), "--verbose").Output()
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`SEARCH_DIR\("=?(/usr/local/[^"]+)"\)`).FindAllStringSubmatch(string(out), -1)
	if len(found) < 2 {
		t.Fatalf("the linker's script names %q", found)
	}
	return found[len(found)-2][1], found[len(found)-1][1]
}

// The linker's own script names directories no driver prints: a library that appears in front there misses.
func TestMissScriptDirectory(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		before, last := scriptDirs(t)
		s := newSystem(t, cc)
		s.open(t, last)
		s.open(t, before)
		s.remove(t, innerLib)
		s.archive(t, filepath.Join("root", last, "libinner.a"), innerText)
		counts(t, s, []update{
			{"first", idle, 2, 0},
			{"an unrelated one", func(t *testing.T, s *system) { s.write(t, filepath.Join("root", before, "libstray.a"), "") }, 0, 0},
			{"in front", func(t *testing.T, s *system) {
				s.archive(t, filepath.Join("root", before, "libinner.a"), "int inner() { return 2; }\n")
			}, 1, 0},
			{"nothing", idle, 0, 0},
		})
	})
}

// A library the environment has every program load is one of the compiler's: replaced, both halves miss.
func TestMissPreloaded(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		s := newSystem(t, cc)
		s.build(t, preload, pluginText, "-shared", "-fPIC")
		s.build(t, auditLib, auditText, "-shared", "-fPIC")
		s.env = append(s.env, "LD_PRELOAD="+filepath.Join(s.dir, preload), "LD_AUDIT="+filepath.Join(s.dir, auditLib))
		counts(t, s, []update{{"first", idle, 2, 0}, {"nothing", idle, 0, 0}, {"replaced", replacing(preload), 2, 0}, {"an audited one", replacing(auditLib), 2, 0}})
	})
}

// collect2 has names of its own for a linker, looked for beside gcc's programs: one that appears misses for g++ alone.
func TestMissCollectorsLinker(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		runs := 0
		if filepath.Base(cc) == gplusplus {
			runs = 1
		}
		counts(t, newSystem(t, cc), []update{{"first", idle, 2, 0}, {"its own", writingTool("tools/real-ld"), runs, 0}, {"nothing", idle, 0, 0}})
	})
}

// writingTool puts a program at name that runs the host's linker.
func writingTool(name string) func(*testing.T, *system) {
	return func(t *testing.T, s *system) {
		t.Helper()
		s.write(t, "tools/new", "#!/bin/sh\nexec "+tool(t, "ld")+" \"$@\"\n")
		s.copy(t, filepath.Join(s.dir, "tools/new"), name)
	}
}

// passing puts a driver in front of that of s which gives it flags too.
func (s *system) passing(t *testing.T, flags string) {
	t.Helper()
	own := filepath.Join("own", filepath.Base(s.driver))
	writeDriver(t, s.at(t, own), "#!/bin/sh\nexec '"+s.driver+"' "+flags+" -Wno-unused-command-line-argument \"$@\"\n")
	s.driver = filepath.Join(s.dir, own)
}

// The linker a flag names is found by collect2 alone: a link by g++ through another than GNU ld is never kept, nor one
// through GNU ld by its other name when the driver, not given the flag itself, does not say so. clang names the one it runs.
func TestCollectorsNamedLinker(t *testing.T) {
	t.Parallel()
	tests := []struct {
		flag, linker string
		again        int // the links by g++ that run when nothing changed
		both         bool
	}{
		{"-fuse-ld=lld", lldName, 1, true},
		{"-fuse-ld=bfd", bfdTool, 0, true},
		{"-Wl,-fuse-ld=bfd", bfdTool, 1, false},
		{"-Xlinker -fuse-ld=bfd", bfdTool, 1, false},
	}
	each(t, func(t *testing.T, cc string) {
		for _, tt := range tests {
			again := tt.again
			if filepath.Base(cc) != gplusplus {
				again = 0
			}
			if again != tt.again && !tt.both {
				continue
			}
			s, linker := newSystem(t, cc), filepath.Join("tools", tt.linker)
			writingTool(linker)(t, s)
			s.passing(t, tt.flag)
			counts(t, s, []update{{tt.flag, idle, 2, 0}, {tt.flag + " again", idle, again, 0}, {"another for " + tt.flag, replacing(linker), 1, 0}})
		}
	})
}

// gcc hands its linker a plugin of its own: replaced, a link by g++ misses. clang names none.
func TestMissLinkerPlugin(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		runs := 0
		if filepath.Base(cc) == gplusplus {
			runs = 1
		}
		s := newSystem(t, cc)
		s.copy(t, filepath.Join(located(t, "liblto_plugin.so"), "liblto_plugin.so"), ltoPlugin)
		counts(t, s, []update{{"first", idle, 2, 0}, {"replaced", replacing(ltoPlugin), runs, 0}, {"nothing", idle, 0, 0}})
	})
}

// The compiler a script runs is part of it: replaced, both halves miss, though the script stays the same.
func TestMissCompilerBehindScript(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		real, err := filepath.EvalSymlinks(cc)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(real)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(string(data), "#!") {
			return // the libc++ row is a script of its own, before the clang++ row's compiler
		}
		own := &system{project: project{dir: realDir(t)}}
		name := filepath.Join("bin", filepath.Base(cc))
		own.copy(t, real, name)
		for _, dir := range []string{"lib", "libexec"} { // where a compiler looks for its parts, from its own directory
			own.link(t, filepath.Join(filepath.Dir(filepath.Dir(real)), dir), dir)
		}
		counts(t, newSystem(t, filepath.Join(own.dir, name)), []update{
			{"first", idle, 2, 0},
			{"replaced", func(t *testing.T, _ *system) { own.replace(t, name) }, 2, 0},
			{"nothing", idle, 0, 0},
		})
	})
}

// The library a compiler's own program loads is part of it: replaced, the compile misses too, not only the link whose
// linker loads it.
func TestMissDriverLibrary(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		s := newSystem(t, cc)
		name := filepath.Join("own", filepath.Base(cc))
		s.build(t, name, toolText, "-DREAL=\""+s.driver+"\"", "-Lloaded", "-ldirect", "-Wl,-rpath,$ORIGIN/../loaded")
		s.driver = filepath.Join(s.dir, name)
		counts(t, s, []update{{"first", idle, 2, 0}, {"nothing", idle, 0, 0}, {"replaced", replacing(directLib), 2, 0}})
	})
}

// Another linker in front on PATH misses: collect2 takes it, whatever the linker its driver was built with.
func TestMissLinkerOnPath(t *testing.T) {
	t.Parallel()
	each(t, func(t *testing.T, cc string) {
		cache, front := t.TempDir(), t.TempDir()
		ran(t, cache, newProject(t, cc, files()).cmd)
		writeDriver(t, filepath.Join(front, "ld"), "#!/bin/sh\nexec "+tool(t, "ld")+" \"$@\"\n")
		for _, want := range []int{1, 0} {
			p := newProject(t, cc, files())
			p.cmd.Env = append(os.Environ(), "PATH="+front+string(os.PathListSeparator)+os.Getenv("PATH"))
			if n := ran(t, cache, p.cmd); n != want {
				t.Errorf("%d compiles, want %d", n, want)
			}
		}
	})
}

// lld has no directory of its own to search: a link it makes is kept, and what appears in front in one it is given misses.
func TestLLDKept(t *testing.T) {
	t.Parallel()
	lld, err := exec.LookPath(lldName)
	if err != nil {
		t.Skip("no " + lldName)
	}
	each(t, func(t *testing.T, cc string) {
		s := newSystem(t, cc)
		s.write(t, "tools/new", "#!/bin/sh\nexec "+lld+" \"$@\"\n")
		s.copy(t, filepath.Join(s.dir, "tools/new"), linkerTool)
		counts(t, s, []update{
			{"first", idle, 2, 0},
			{"nothing", idle, 0, 0},
			{"in front", func(t *testing.T, s *system) { s.write(t, "early/first", ""); s.archive(t, earlyLib, otherText1) }, 1, 0},
		})
	})
}

// What the package cannot follow is never kept: it runs each time, and the half of the build it does not touch once.
func TestUnfollowedNeverKept(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit func(t *testing.T, s *system)
	}{
		{"a library nobody has", func(t *testing.T, s *system) {
			s.build(t, "alt/libgone.so", pluginText, "-shared", "-fPIC")
			s.build(t, pluginLib, "int onload();\nint load() { return onload(); }\n", "-shared", "-fPIC", "-Lalt", "-lgone")
		}},
		{"a library only another machine has", func(t *testing.T, s *system) {
			s.build(t, "path/libgone.so", pluginText, "-shared", "-fPIC")
			s.build(t, pluginLib, "int onload();\nint load() { return onload(); }\n", "-shared", "-fPIC", "-Lpath", "-lgone")
			s.patch(t, "path/libgone.so", func(h *elf.Header64) { h.Machine = uint16(alien) })
		}},
		{"a program whose section table was cut", func(t *testing.T, s *system) {
			s.patch(t, linkerTool, func(h *elf.Header64) { h.Shoff, h.Shnum, h.Shstrndx = 0, 0, 0 })
		}},
		{"a thin archive", func(t *testing.T, s *system) {
			s.build(t, "late/member.o", pickText, "-c")
			_ = s.remove(t, lateLib)
			cmd := exec.Command(tool(t, "ar"), "rcsTD", filepath.Base(lateLib), "member.o")
			cmd.Dir = filepath.Dir(s.at(t, lateLib))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		}},
		{"a file of the linker's options", func(t *testing.T, s *system) {
			s.write(t, "tools/options", "-L"+s.dir+"/early\n")
			s.passing(t, "-Wl,@"+s.dir+"/tools/options")
		}},
		{"a run path only a loader reads", func(t *testing.T, s *system) {
			s.build(t, pluginLib, pluginText, "-shared", "-fPIC", "-Wl,-rpath,/usr/$LIB")
		}},
		{"a linker that names no directory", func(t *testing.T, s *system) {
			s.write(t, "tools/new", mystery)
			s.copy(t, filepath.Join(s.dir, "tools/new"), linkerTool)
		}},
		{"a precompiled header", writing(usedHeader+".gch", "")},
	}
	each(t, func(t *testing.T, cc string) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				counts(t, newSystem(t, cc), []update{{"first", tt.edit, 2, 0}, {"again", idle, 1, 0}, {"and again", idle, 1, 0}})
			})
		}
	})
}
