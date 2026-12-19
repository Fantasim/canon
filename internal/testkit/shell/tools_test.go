package shell

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// stopped ends a fake test the way a real one ends at Skip and Fatal.
type stopped struct{}

// fakeT records how a gate ended.
type fakeT struct {
	skipped, failed bool
	logs            []string
}

func (f *fakeT) Helper()                 {}
func (f *fakeT) Logf(s string, a ...any) { f.logs = append(f.logs, s) }
func (f *fakeT) Skip(...any)             { f.skipped = true; panic(stopped{}) }
func (f *fakeT) Fatal(...any)            { f.failed = true; panic(stopped{}) }
func (f *fakeT) ran(do func()) *fakeT {
	defer func() { _ = recover() }()
	do()
	return f
}

var errNotFound = errors.New("not found")

// without is exec.LookPath, except that the named tools are not on PATH.
func without(names ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, n := range names {
			if n == name {
				return "", errNotFound
			}
		}
		return exec.LookPath(name)
	}
}

// SHELL.md SH-21, SH-26: a missing bash, dash or node skips the test, and fails it under
// CANON_REQUIRE_SHELL.
func TestFindGate(t *testing.T) {
	for _, tool := range []string{"bash", "dash", "node"} {
		for _, require := range []bool{false, true} {
			f := (&fakeT{}).ran(func() { find(&fakeT{}, without(tool), require) })
			g := &fakeT{}
			g.ran(func() { find(g, without(tool), require) })
			if g.skipped == require || g.failed != require {
				t.Errorf("%s missing, require=%v: skipped=%v failed=%v", tool, require, g.skipped, g.failed)
			}
			_ = f
		}
	}
}

// SHELL.md SH-21: busybox is an optional row; absent, it alone skips, under the switch too.
func TestBusyboxOptional(t *testing.T) {
	for _, require := range []bool{false, true} {
		g := &fakeT{}
		var tl Tools
		g.ran(func() { tl = find(g, without("busybox"), require) })
		if g.skipped || g.failed || tl.Busybox.Found() || !tl.Bash.Found() {
			t.Fatalf("require=%v: skipped=%v failed=%v busybox=%v", require, g.skipped, g.failed, tl.Busybox)
		}
		row := &fakeT{}
		row.ran(func() { tl.Busybox.orSkip(row) })
		if !row.skipped || row.failed {
			t.Errorf("require=%v: the busybox row skipped=%v failed=%v", require, row.skipped, row.failed)
		}
	}
}

// SHELL.md SH-26: bash is found at 4.2 or later, and every tool's version is logged.
func TestFindReal(t *testing.T) {
	g := &fakeT{}
	tl := find(g, exec.LookPath, true)
	if g.skipped || g.failed {
		t.Fatal("a tool is missing")
	}
	for _, tool := range []Tool{tl.Bash, tl.Dash, tl.Node} {
		if !tool.Found() || tool.Version == "" {
			t.Errorf("%s: path %q version %q", tool.Name, tool.Path, tool.Version)
		}
	}
	if len(g.logs) < 3 {
		t.Errorf("%d versions logged: %v", len(g.logs), strings.Join(g.logs, "|"))
	}
	if !bashAtLeast("5 3") || bashAtLeast("4 1") || !bashAtLeast("4 2") || bashAtLeast("x") {
		t.Error("bashAtLeast does not hold the 4.2 floor")
	}
}
