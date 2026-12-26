package fixture

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	moduleRoot = "../../.."
	modulePath = "github.com/fantasim/canonlang/"
	layoutPkg  = modulePath + "internal/gen/c/layout"
	mustDir    = "internal/testkit/must"
	layoutTest = "internal/gen/c/layout/example_test.go"
	absent     = "no-such-thing"
	// depDirs is go list's template of the directory of each package of this module.
	depDirs = "{{with .Module}}{{if .Main}}{{$.Dir}}{{end}}{{end}}"
)

// The inputs are every file the child compiles or embeds and the directory of each, go list -deps's own answer among them, so that an edit, an addition or a removal in one runs its caller again; they are neither the module root nor a test the child does not compile.
func TestInputPaths(t *testing.T) {
	cases := []struct {
		name, pkg string
		tests     bool
		want, not []string
	}{
		{"a command, its dependencies and what they embed", modulePath + "internal/testkit/cmd/benchgen", false,
			[]string{"go.mod", "go.sum", "internal/testkit/cmd/benchgen", "internal/ir/text", "internal/ir/doc.go"},
			[]string{mustDir, "internal/cli", "internal/edit", "internal/ir/example_test.go"}},
		{"a file for another system", modulePath + "internal/build", false, []string{"internal/build/syncdir_windows.go"}, []string{"internal/edit"}},
		{"a package without its tests", layoutPkg, false, []string{"internal/gen/c/layout", "internal/ir/text"}, []string{mustDir, layoutTest}},
		{"a package with its tests", layoutPkg, true, []string{"internal/gen/c/layout", "internal/gen/ts/text", mustDir, layoutTest}, []string{"internal/ir/example_test.go"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := moduleInputs(t, c.pkg, c.tests)
			args := []string{listCommand, "-deps", "-f", depDirs, c.pkg}
			if c.tests {
				args = slices.Insert(args, 1, "-test")
			}
			deps, err := exec.Command("go", args...).Output()
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range append(relative(t, strings.Fields(string(deps))), c.want...) {
				if !slices.Contains(got, w) {
					t.Errorf("%s is missing", w)
				}
			}
			for _, n := range append(c.not, ".") {
				if slices.Contains(got, n) {
					t.Errorf("%s is no input", n)
				}
			}
		})
	}
}

// moduleInputs is inputs, by path in the module, each opened: this test's own go list reads them in a child process too.
func moduleInputs(t *testing.T, pkg string, tests bool) []string {
	t.Helper()
	paths, err := inputs(t.Context(), pkg, tests)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if err := see(p); err != nil {
			t.Fatal(err)
		}
	}
	return relative(t, paths)
}

// relative is paths by their slash path in the module, each of which must lie there.
func relative(t *testing.T, paths []string) []string {
	t.Helper()
	root, err := filepath.Abs(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		rel, err := filepath.Rel(root, p)
		if err != nil || strings.HasPrefix(rel, "..") {
			t.Fatalf("%s is not in the module: %v", p, err)
		}
		out[i] = filepath.ToSlash(rel)
	}
	return out
}

// Each list of built and tested is asked of go list and is an input, also a kind that no package of the module has today:
// a header, a file no build reads for its constraints, one go could not parse, one its tests embed.
func TestListedFiles(t *testing.T) {
	var b built
	var s tested
	for _, set := range []struct {
		lists  reflect.Value
		all    func() []string
		fields string
	}{
		{reflect.ValueOf(&b).Elem(), func() []string { return b.all() }, builtFields},
		{reflect.ValueOf(&s).Elem(), func() []string { return s.all() }, testedFields},
	} {
		var names []string
		for i := range set.lists.NumField() {
			name := set.lists.Type().Field(i).Name
			set.lists.Field(i).Set(reflect.ValueOf([]string{name}))
			names = append(names, name)
		}
		slices.Sort(names)
		if got := slices.Sorted(slices.Values(set.all())); !slices.Equal(got, names) {
			t.Errorf("the inputs are of %v, want %v", got, names)
		}
		if got := slices.Sorted(strings.SplitSeq(set.fields, ",")); !slices.Equal(got, names) {
			t.Errorf("go list is asked for %v, want %v", got, names)
		}
	}
}

// A directory's entries are no input, or a change of one that no build reads would run the test again: it is never opened.
func TestSeeNamesNoEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, dirMode) })
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("the mode stops no listing here: root, or a file system without modes")
	}
	if err := see(dir); err != nil {
		t.Error(err)
	}
}

// Each failure names what was asked for: go's and the file system's own messages may not.
func TestInputErrors(t *testing.T) {
	_, list := inputs(t.Context(), modulePath+absent, false)
	for _, c := range []struct{ got, want error }{
		{list, errList}, {see(absent), errSee}, {copyDir(filepath.Join(t.TempDir(), absent), absent), errCopy},
	} {
		if !errors.Is(c.got, c.want) || !strings.Contains(c.got.Error(), absent) {
			t.Errorf("%v, want %v naming %s", c.got, c.want, absent)
		}
	}
	if err := see(absent); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v does not wrap %v", err, fs.ErrNotExist)
	}
}

// The path is for a child in any directory: it is absolute.
func TestFileInput(t *testing.T) {
	const name = "constants.go"
	if got := FileInput(t, name); !filepath.IsAbs(got) || filepath.Base(got) != name {
		t.Errorf("FileInput(%s) = %s", name, got)
	}
}
