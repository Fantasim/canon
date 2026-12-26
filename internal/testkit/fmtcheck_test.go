package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	}{
		{"formatted", "== fmt-check", map[string]string{"a.go": formatted, "a b.go": formatted}, false},
		{"unformatted", "./a b.go", map[string]string{"a b.go": unformatted}, true},
		{"gofmt cannot read it", "expected", map[string]string{"a.go": broken}, true},
		{"no file", "no Go file found", map[string]string{"testdata/a.go": unformatted}, true},
		{"a long list", "./z/bad.go", long, true},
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
			printed := exec.Command("make", "-n", "-f", mk, "fmt-check")
			printed.Dir = dir
			if recipe, err := printed.Output(); err != nil || len(recipe) >= argLimit {
				t.Errorf("the recipe is %d bytes, %v: not one argument", len(recipe), err)
			}
			cmd := exec.Command("make", "-f", mk, "fmt-check")
			cmd.Dir = dir
			// The source on standard input is formatted: gofmt given no name would pass on it.
			cmd.Stdin = strings.NewReader(formatted)
			out, err := cmd.CombinedOutput()
			if (err != nil) != tt.fails || !strings.Contains(string(out), tt.want) {
				t.Errorf("fails %v, want %v, with %q:\n%s", err != nil, tt.fails, tt.want, out)
			}
		})
	}
}
