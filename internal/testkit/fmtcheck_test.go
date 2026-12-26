package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/config"
)

const (
	formatted   = "package p\n"
	unformatted = "package   p\n"
	broken      = "package\n"
	// longNames files of longName bytes each are more than one argument of a command may hold.
	longNames = 800
	longName  = 200
	// argLimit is what Linux takes as one argument, a recipe to its shell under make 4.3 included.
	argLimit = 131072
)

// fmt-check names an unformatted file and fails on one gofmt cannot read and on no file at all, however long the list.
func TestMakeFmtCheck(t *testing.T) {
	_ = config.Shells()
	if runtime.GOOS == "windows" {
		t.Skip("the Makefile asks a POSIX shell")
	}
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	// What a make above hands down, its flags and jobserver, is not the planted project's.
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == "MAKEFLAGS" || name == "MFLAGS" || name == "MAKELEVEL"
	})
	mk, err := filepath.Abs(makefile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mk); err != nil {
		t.Fatal(err)
	}
	long := map[string]string{}
	for i := range longNames {
		long[strings.Repeat("n", longName)+strconv.Itoa(i)+".go"] = formatted
	}
	long["z/bad.go"] = unformatted
	for _, tt := range []struct {
		name, want string
		files      map[string]string
		fails      bool
		// locked is a directory of the project no one may read.
		locked string
	}{
		{"formatted", "== fmt-check", map[string]string{"a.go": formatted, "a b.go": formatted}, false, ""},
		{"unformatted", "./a b.go", map[string]string{"a b.go": unformatted}, true, ""},
		{"gofmt cannot read it", "expected", map[string]string{"a.go": broken}, true, ""},
		{"no file", "no Go file found", map[string]string{"testdata/a.go": unformatted}, true, ""},
		{"a long list", "./z/bad.go", long, true, ""},
		{"a directory it cannot read", "locked", map[string]string{"a.go": formatted, "locked/b.go": formatted}, true, "locked"},
		{"other checkouts not entered", "== fmt-check", map[string]string{"a.go": formatted, ".claude/w/b.go": unformatted, ".git/b.go": formatted}, false, ".claude/w"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, text := range tt.files {
				p := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tt.locked != "" {
				lock(t, filepath.Join(dir, filepath.FromSlash(tt.locked)))
			}
			printed := exec.Command("make", "-n", "-f", mk, "fmt-check")
			printed.Dir, printed.Env = dir, env
			if recipe, err := printed.Output(); err != nil || len(recipe) >= argLimit {
				t.Errorf("the recipe is %d bytes, %v: not one argument", len(recipe), err)
			}
			cmd := exec.Command("make", "-f", mk, "fmt-check")
			cmd.Dir, cmd.Env = dir, env
			// The source on standard input is formatted: gofmt given no name would pass on it.
			cmd.Stdin = strings.NewReader(formatted)
			out, err := cmd.CombinedOutput()
			if (err != nil) != tt.fails || !strings.Contains(string(out), tt.want) {
				t.Errorf("fails %v, want %v, with %q:\n%s", err != nil, tt.fails, tt.want, out)
			}
		})
	}
}

// lock makes dir unreadable for the test; tb is skipped for who reads it all the same.
func lock(tb *testing.T, dir string) {
	tb.Helper()
	if os.Getuid() == 0 {
		tb.Skip("root reads every directory")
	}
	if err := os.Chmod(dir, 0); err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}
