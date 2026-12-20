package shell

import (
	"errors"
	"fmt"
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
	msg             string
	logs            []string
}

func (f *fakeT) Helper()                 {}
func (f *fakeT) Logf(s string, a ...any) { f.logs = append(f.logs, s) }
func (f *fakeT) Skip(a ...any)           { f.skipped, f.msg = true, fmt.Sprint(a...); panic(stopped{}) }
func (f *fakeT) Fatal(a ...any)          { f.failed, f.msg = true, fmt.Sprint(a...); panic(stopped{}) }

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

// logLocated logs each tool's locate result, the version and path or the reason it is lost, so one -v run shows all four.
func logLocated(t *testing.T) {
	t.Helper()
	look := hosted(exec.LookPath, runtime.GOOS)
	for _, row := range []struct {
		name  string
		probe probeFunc
	}{{nameBash, realProbes.bash}, {nameDash, realProbes.dash}, {nameBusybox, realProbes.busybox}, {nameNode, realProbes.node}} {
		tool, err := locate(look, row.name, row.probe)
		if err != nil {
			t.Logf("lost %s", err)
			continue
		}
		t.Logf(foundFmt, tool.Name, tool.Version, tool.Path)
	}
}

// SHELL.md SH-26: bash is found at 4.2 or later; every tool's version is logged.
func TestFindReal(t *testing.T) {
	logLocated(t)
	g := &fakeT{}
	var tl Tools
	g.ran(func() { tl = find(g, exec.LookPath, realProbes, config.RequireShell(), runtime.GOOS) })
	switch {
	case g.skipped:
		t.Skip(g.msg)
	case g.failed:
		t.Fatal(g.msg)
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
