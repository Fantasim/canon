package cxxcache

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

const (
	cacheText  = "glibc-ld.so.cache1.1\x01\x00\x00libc.so.6\x00/usr/lib/a/libc.so.6\x00@/opt/b/libz.so.1\x00/usr/lib/a/libm.so.6\x00"
	configText = "# a comment\ninclude more/*.conf\n/opt/a # and another\n/opt/b=libc6\n\n"
	configName = "ld.so.conf"
)

// linuxOnly skips a test of what a Linux loader or linker reads: the cache serves no other host.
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

// Every form of __has_include is either a header the key looks for or a text no key covers.
func TestAskedHeaders(t *testing.T) {
	for text, want := range map[string]struct {
		asks     []string
		unstable bool
	}{
		"#if __has_include(<a.h>) || __has_include_next ( \"b/c.h\" )\n": {asks: []string{"a.h", "b/c.h"}},
		"#ifdef __has_include\n#endif // __has_include\n":                {},
		"#if defined(__has_include) && 1\n#endif\n":                      {},
		"#define HAS_A __has_include(<a.h>)\n":                           {asks: []string{"a.h"}},
		"#if __has_include(NAME)\n":                                      {unstable: true},
		"#define HAS(x) __has_include(x)\n":                              {unstable: true},
		"#define HAS __has_include\n#if HAS(<a.h>)\n":                    {unstable: true},
		"#define HAS \\\n __has_include_next\n":                          {unstable: true},
		"#if __has_include \\\n (<a.h>)\n":                               {unstable: true},
		"#if __has_include /* a */ (<a.h>)\n":                            {unstable: true},
	} {
		path := filepath.Join(t.TempDir(), beside)
		if err := os.WriteFile(path, []byte(text), readOnly); err != nil {
			t.Fatal(err)
		}
		if c, _, err := readContent(path); err != nil || !slices.Equal(c.asks, want.asks) || c.unstable != want.unstable {
			t.Errorf("%q: asks %q, unstable %t, %v, want %q and %t", text, c.asks, c.unstable, err, want.asks, want.unstable)
		}
	}
}
