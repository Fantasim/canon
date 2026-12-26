package cxxcache

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
)

const (
	cacheText  = "glibc-ld.so.cache1.1\x01\x00\x00libc.so.6\x00/usr/lib/a/libc.so.6\x00@/opt/b/libz.so.1\x00/usr/lib/a/libm.so.6\x00"
	configText = "# a comment\ninclude more/*.conf\n/opt/a # and another\n/opt/b=libc6\n\n"
	configName = "ld.so.conf"
	ticks      = 1000
)

// linuxOnly skips a test of what a Linux loader or linker reads, or of paths as Linux spells them: cxx.Compile asks the cache
// on no other host.
func linuxOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the cache serves Linux hosts only")
	}
}

// A run path is read as a loader reads it, and what only a loader can say fails rather than being passed over.
func TestRunDirs(t *testing.T) {
	linuxOnly(t)
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"bin", "real/bin", "real/lib"} {
		if err := os.MkdirAll(filepath.Join(top, dir), madeByTest); err != nil {
			t.Fatal(err)
		}
	}
	real, link := filepath.Join(top, "real/bin/ld"), filepath.Join(top, "bin/ld")
	if err := errors.Join(os.WriteFile(real, nil, readOnly), os.Symlink(real, link)); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		list string
		want []string
		fail bool
	}{
		{list: ""},
		{list: "/opt/a:/opt/b", want: []string{"/opt/a", "/opt/b"}},
		{list: "$ORIGIN", want: []string{filepath.Join(top, "bin"), filepath.Join(top, "real/bin")}},
		{list: "${ORIGIN}/../lib:/opt/a", want: []string{filepath.Join(top, "real/lib"), "/opt/a"}},
		{list: "/opt/a:", fail: true},
		{list: "lib", fail: true},
		{list: "/usr/$LIB", fail: true},
		{list: "$ORIGIN/$LIB", fail: true},
		{list: "$ORIGINAL", fail: true},
		{list: "$ORIGIN/none"},
	} {
		got, err := runDirs(link, []string{tt.list})
		if got = slices.Compact(got); !slices.Equal(got, tt.want) || (err != nil) != tt.fail {
			t.Errorf("%q: %q, %v, want %q", tt.list, got, err, tt.want)
		}
	}
	if got, err := runDirs("", []string{"$ORIGIN/lib"}); err == nil {
		t.Errorf("the environment's $ORIGIN, of a program it does not name, is %q", got)
	}
}

// The loader cache gives each directory that holds a library once, whatever byte stands before a path.
func TestCachedDirectories(t *testing.T) {
	linuxOnly(t)
	if got, want := dirsNamed([]byte(cacheText)), []string{"/opt/b", "/usr/lib/a"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	if got := dirsNamed(nil); len(got) != 0 {
		t.Errorf("%q in no cache", got)
	}
	w := &walk{p: &plan{cmd: &exec.Cmd{}, temp: os.TempDir()}}
	cached, err := cacheDirs()
	if err := errors.Join(err, w.start()); err != nil {
		t.Fatal(err)
	}
	for _, dir := range cached {
		if !slices.Contains(w.dirs, dir) {
			t.Errorf("%s of the host's cache is not searched", dir)
		}
	}
}

// The loader's configuration is read with what it includes, a file that includes itself once.
func TestConfiguredDirectories(t *testing.T) {
	linuxOnly(t)
	root := t.TempDir()
	for name, text := range map[string]string{configName: configText, "more/a.conf": "/opt/c\ninclude ../" + configName + "\n", "more/b.txt": "/opt/never\n"} {
		at := filepath.Join(root, "etc", name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), madeByTest), os.WriteFile(at, []byte(text), readOnly)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := configDirs(root)
	if want := []string{"/opt/a", "/opt/b", "/opt/c"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("%q, %v, want %q", got, err, want)
	}
	if got, err := configDirs(filepath.Join(root, "none")); err != nil || len(got) != 0 {
		t.Errorf("%q, %v in no configuration", got, err)
	}
}

// A file is told from another of its size and time by where its links lead too: two names of one file, which only that
// tells apart, are two lines. One outside the temporary directory is what it was at its first use in the process.
func TestStatLine(t *testing.T) {
	linuxOnly(t)
	top := t.TempDir()
	at := func(name string) string { return filepath.Join(top, name) }
	if err := errors.Join(os.WriteFile(at("one"), nil, readOnly), os.Link(at("one"), at("two")), os.Symlink("one", at("tool"))); err != nil {
		t.Fatal(err)
	}
	p, once := &plan{temp: filepath.Dir(top)}, &plan{temp: at("elsewhere")}
	before, again, kept := p.statLine(at("tool")), p.statLine(at("tool")), once.statLine(at("tool"))
	if err := errors.Join(os.Remove(at("tool")), os.Symlink("two", at("tool"))); err != nil {
		t.Fatal(err)
	}
	if after := p.statLine(at("tool")); before != again || before == after {
		t.Errorf("%s, then %s, and %s when the link leads elsewhere", before, again, after)
	}
	if after := once.statLine(at("tool")); after != kept {
		t.Errorf("a file of the system is %s, then %s in one process", kept, after)
	}
}

// Two files made in one tick of the clock have one size and one time, and a renamed directory changes neither: the host's
// number tells them apart.
func TestStatLineOfOneTick(t *testing.T) {
	linuxOnly(t)
	for range ticks {
		top := t.TempDir()
		at := func(name string) string { return filepath.Join(top, name) }
		if err := errors.Join(os.Mkdir(at("a"), madeByTest), os.Mkdir(at("b"), madeByTest), os.WriteFile(at("a/tool"), nil, readOnly), os.WriteFile(at("b/tool"), nil, readOnly)); err != nil {
			t.Fatal(err)
		}
		one, err := os.Stat(at("a/tool"))
		two, other := os.Stat(at("b/tool"))
		if err := errors.Join(err, other); err != nil {
			t.Fatal(err)
		}
		_, first := hostOf(one)
		if _, second := hostOf(two); first != second || !one.ModTime().Equal(two.ModTime()) {
			continue
		}
		p := &plan{temp: filepath.Dir(top)}
		before := p.statLine(at("a/tool"))
		if err := errors.Join(os.Rename(at("a"), at("c")), os.Rename(at("b"), at("a"))); err != nil {
			t.Fatal(err)
		}
		if after := p.statLine(at("a/tool")); before == after {
			t.Errorf("%s for two files", after)
		}
		return
	}
	t.Fatalf("no two files of one tick in %d tries", ticks)
}

// An answer that failed is asked for again: what failed once may not the next time.
func TestOnceAsksAgainAfterAnError(t *testing.T) {
	var m sync.Map
	asked := 0
	ask := func() (int, error) {
		if asked++; asked == 1 {
			return 0, errUnkeyed
		}
		return asked, nil
	}
	for i, want := range []int{0, 2, 2} {
		if got, err := once(&m, "", ask); got != want || (err != nil) != (i == 0) {
			t.Errorf("call %d: %d, %v, want %d", i, got, err, want)
		}
	}
}
