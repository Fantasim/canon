package shell

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell/config"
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

// ran runs do, absorbing the stop of Skip or Fatal and re-panicking anything else.
func (f *fakeT) ran(do func()) *fakeT {
	defer func() {
		if r := recover(); r != nil && r != (stopped{}) {
			panic(r)
		}
	}()
	do()
	return f
}

var errNotFound = errors.New("not found")

// fakeLook finds every tool at /fake/<name>, except the named ones.
func fakeLook(missing ...string) lookupFunc {
	return func(name string) (string, error) {
		for _, m := range missing {
			if m == name {
				return "", errNotFound
			}
		}
		return "/fake/" + name, nil
	}
}

// fakeVersion is a probe that finds every tool usable.
func fakeVersion(lookupFunc, string) (string, error) { return "9.9", nil }

// fakeProbes is every tool usable, except node when nodeErr is not nil.
func fakeProbes(nodeErr error) probes {
	node := fakeVersion
	if nodeErr != nil {
		node = func(lookupFunc, string) (string, error) { return "", nodeErr }
	}
	return probes{bash: fakeVersion, dash: fakeVersion, busybox: fakeVersion, node: node}
}

// SHELL.md SH-21, SH-26: a missing bash, dash or node, or a node without util.parseEnv, skips the
// test, and fails it under CANON_REQUIRE_SHELL.
func TestFindGate(t *testing.T) {
	tests := []struct {
		name    string
		missing string
		nodeErr error
	}{
		{"bash", nameBash, nil}, {"dash", nameDash, nil}, {"node", nameNode, nil},
		{"node without util.parseEnv", "", errNoParseEnv},
	}
	for _, tt := range tests {
		for _, require := range []bool{false, true} {
			g := &fakeT{}
			g.ran(func() { find(g, fakeLook(tt.missing), fakeProbes(tt.nodeErr), require, goosLinux) })
			if g.skipped == require || g.failed != require {
				t.Errorf("%s, require=%v: skipped=%v failed=%v", tt.name, require, g.skipped, g.failed)
			}
		}
	}
}

// SHELL.md SH-21: busybox is an optional row; absent, it alone skips, under the switch too.
func TestBusyboxOptional(t *testing.T) {
	for _, require := range []bool{false, true} {
		g := &fakeT{}
		var tl Tools
		g.ran(func() { tl = find(g, fakeLook(nameBusybox), fakeProbes(nil), require, goosLinux) })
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

// script writes an executable shell script that stands in for node, in the test's directory.
func script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), nameNode)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// SHELL.md SH-23: a node that prints no version (no util.parseEnv) is refused; one that does is read.
func TestNodeVersion(t *testing.T) {
	if runtime.GOOS == goosWindows {
		t.Skip("the fake node is a #!/bin/sh script without .exe")
	}
	if _, err := nodeVersion(nil, script(t, ":")); !errors.Is(err, errNoParseEnv) {
		t.Errorf("a node without util.parseEnv: error %v", err)
	}
	if v, err := nodeVersion(nil, script(t, "printf v99")); v != "v99" || err != nil {
		t.Errorf("a node with it: %q, %v", v, err)
	}
}

// SHELL.md SH-26: bash is found at 4.2 or later; every tool's version is logged.
func TestFindReal(t *testing.T) {
	g := &fakeT{}
	var tl Tools
	g.ran(func() { tl = find(g, exec.LookPath, realProbes, config.RequireShell(), runtime.GOOS) })
	switch {
	case g.skipped:
		t.Skip("a required tool is missing")
	case g.failed:
		t.Fatal("a required tool is missing under CANON_REQUIRE_SHELL")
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
