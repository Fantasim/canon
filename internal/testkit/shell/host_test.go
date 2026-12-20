package shell

import (
	"errors"
	"testing"
)

const (
	goosLinux  = "linux"
	goosDarwin = "darwin"
)

// SHELL.md SH-26, IMPLEMENTATION-PLAN §7.8: on windows find reports bash, dash and busybox not found.
func TestFindWindowsHosts(t *testing.T) {
	g := &fakeT{}
	var tl Tools
	g.ran(func() { tl = find(g, fakeLook(), fakeProbes(nil), false, goosWindows) })
	if !g.skipped || g.failed {
		t.Fatalf("windows, no switch: skipped=%v failed=%v", g.skipped, g.failed)
	}
	if tl.Bash.Found() || tl.Dash.Found() || tl.Busybox.Found() {
		t.Errorf("a windows host was handed out: %+v", tl)
	}
}

// SHELL.md SH-26: under CANON_REQUIRE_SHELL a windows host that is refused fails the test.
func TestFindWindowsRequire(t *testing.T) {
	g := &fakeT{}
	g.ran(func() { find(g, fakeLook(), fakeProbes(nil), true, goosWindows) })
	if g.skipped || !g.failed {
		t.Errorf("windows, switch: skipped=%v failed=%v", g.skipped, g.failed)
	}
}

// SHELL.md SH-26: the refusal names its reason; node is still looked up.
func TestHostedWindows(t *testing.T) {
	look := hosted(fakeLook(), goosWindows)
	for _, name := range []string{nameBash, nameDash, nameBusybox} {
		if _, err := look(name); !errors.Is(err, errNotPOSIXHost) {
			t.Errorf("%s: error %v", name, err)
		}
	}
	if p, err := look(nameNode); err != nil || p == "" {
		t.Errorf("node: %q, %v", p, err)
	}
	if _, err := locate(look, nameBash, fakeVersion); !errors.Is(err, errNotPOSIXHost) {
		t.Errorf("locate: %v", err)
	}
}

// SHELL.md SH-26: linux and macOS hand out every tool as before.
func TestFindPOSIXHosts(t *testing.T) {
	for _, goos := range []string{goosLinux, goosDarwin} {
		g := &fakeT{}
		var tl Tools
		g.ran(func() { tl = find(g, fakeLook(), fakeProbes(nil), true, goos) })
		if g.skipped || g.failed || !tl.Bash.Found() || !tl.Dash.Found() || !tl.Busybox.Found() {
			t.Errorf("%s: skipped=%v failed=%v %+v", goos, g.skipped, g.failed, tl)
		}
	}
}
