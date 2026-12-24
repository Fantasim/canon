package shell

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	sums "github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/shell/config"
)

// Tool is one program the harness runs: its name, its path and its version text.
type Tool struct {
	Name, Path, Version string
}

// Found reports whether the tool was found on PATH.
func (tl Tool) Found() bool { return tl.Path != "" }

// OrSkip skips the test when the tool is absent, whatever CANON_REQUIRE_SHELL says, else returns it.
func (tl Tool) OrSkip(t *testing.T) Tool { return tl.orSkip(t) }

func (tl Tool) orSkip(r reporter) Tool {
	r.Helper()
	if !tl.Found() {
		r.Skip(fmt.Sprintf(noToolFmt, tl.Name))
	}
	return tl
}

// Tools is every program the harness finds: bash (4.2 or later), dash, busybox (zero when absent)
// and node (for util.parseEnv).
type Tools struct {
	Bash, Dash, Busybox, Node Tool
}

// Find locates the tools on PATH and logs each version. A missing bash, dash or node skips the
// test, or fails it when CANON_REQUIRE_SHELL is set; a missing busybox does neither. On windows
// bash, dash and busybox are refused as not found (DECISIONS 718).
func Find(t *testing.T) Tools {
	t.Helper()
	_ = sums.Shells()
	return find(t, exec.LookPath, realProbes, config.RequireShell(), runtime.GOOS)
}

// reporter is the part of testing.T that find uses, so a test can stand in for it.
type reporter interface {
	Helper()
	Logf(format string, args ...any)
	Skip(args ...any)
	Fatal(args ...any)
}

// lookupFunc finds a program on PATH, as exec.LookPath does.
type lookupFunc func(name string) (string, error)

// probeFunc runs a program found at path and returns its version, or an error when it is not usable.
type probeFunc func(look lookupFunc, path string) (string, error)

// probes are the version probes of the four tools.
type probes struct{ bash, dash, busybox, node probeFunc }

// realProbes run the tools.
var realProbes = probes{bash: bashVersion, dash: dashVersion, busybox: busyboxVersion, node: nodeVersion}

// hosted is look with the shells that are no POSIX host refused: on windows Git for Windows' MSYS
// bash, dash and busybox strip CR, eat backslash paths and cannot source a native path (DECISIONS 718).
func hosted(look lookupFunc, goos string) lookupFunc {
	if goos != goosWindows {
		return look
	}
	return func(name string) (string, error) {
		switch name {
		case nameBash, nameDash, nameBusybox:
			return "", errNotPOSIXHost
		}
		return look(name)
	}
}

// find is Find with the lookup, the probes, the switch and the host's GOOS injected.
func find(r reporter, look lookupFunc, pr probes, require bool, goos string) Tools {
	r.Helper()
	look = hosted(look, goos)
	tl := Tools{
		Bash:    need(r, require, look, nameBash, pr.bash),
		Dash:    need(r, require, look, nameDash, pr.dash),
		Node:    need(r, require, look, nameNode, pr.node),
		Busybox: Tool{Name: nameBusybox},
	}
	if b, err := locate(look, nameBusybox, pr.busybox); err == nil {
		tl.Busybox = b
	}
	for _, tool := range []Tool{tl.Bash, tl.Dash, tl.Busybox, tl.Node} {
		if tool.Found() {
			r.Logf(foundFmt, tool.Name, tool.Version, tool.Path)
		}
	}
	return tl
}

// need is a required tool: locate's error skips the test, or fails it under the switch.
func need(r reporter, require bool, look lookupFunc, name string, probe probeFunc) Tool {
	r.Helper()
	tool, err := locate(look, name, probe)
	switch {
	case err == nil:
	case require:
		r.Fatal(err.Error())
	default:
		r.Skip(err.Error())
	}
	return tool
}

// locate finds name on PATH and probes it.
func locate(look lookupFunc, name string, probe probeFunc) (Tool, error) {
	path, err := look(name)
	if errors.Is(err, errNotPOSIXHost) {
		return Tool{}, fmt.Errorf(badToolFmt, name, err)
	}
	if err != nil {
		return Tool{}, fmt.Errorf(badToolFmt, name, errNotOnPath)
	}
	version, err := probe(look, path)
	if err != nil {
		return Tool{}, err
	}
	return Tool{Name: name, Path: path, Version: version}, nil
}

// bashVersion is BASH_VERSION, refused below SH-26's floor of 4.2.
func bashVersion(_ lookupFunc, path string) (string, error) {
	out, err := execute(nil, path, flagC, bashVersionScript)
	if err != nil {
		return "", err
	}
	fields := strings.SplitN(string(out), space, bashVersionFields)
	if len(fields) != bashVersionFields || !bashAtLeast(string(out)) {
		return "", fmt.Errorf(badToolFmt, nameBash, errOldBash)
	}
	return fields[bashVersionFields-1], nil
}

// bashAtLeast reports whether s, "<major> <minor> ...", is bash 4.2 or later.
func bashAtLeast(s string) bool {
	var major, minor int
	n, _ := fmt.Sscanf(s, bashVersionFmt, &major, &minor)
	return n == bashVersionFields-1 && (major > bashFloorMajor || major == bashFloorMajor && minor >= bashFloorMinor)
}

// dashVersion is the installed package's version where dpkg can say (dash has no version flag).
func dashVersion(look lookupFunc, path string) (string, error) {
	if _, err := execute(nil, path, flagC, noopScript); err != nil {
		return "", err
	}
	return dpkgVersion(look), nil
}

// dpkgVersion is the version of the dash package, or versionUnknown.
func dpkgVersion(look lookupFunc) string {
	dpkg, err := look(nameDpkg)
	if err != nil {
		return versionUnknown
	}
	out, err := execute(nil, dpkg, flagDpkgShow, flagDpkgFormat, dpkgVersionArg, nameDash)
	if v := strings.TrimSpace(string(out)); err == nil && v != "" {
		return v
	}
	return versionUnknown
}

// busyboxVersion is the first line of busybox's usage text; the sh applet must run.
func busyboxVersion(_ lookupFunc, path string) (string, error) {
	if _, err := execute(nil, path, nameSh, flagC, noopScript); err != nil {
		return "", err
	}
	out, _ := execute(nil, path)
	first, _, _ := strings.Cut(string(out), newline)
	if !strings.HasPrefix(first, busyboxIdent) {
		return "", fmt.Errorf(badToolFmt, nameBusybox, errNotBusybox)
	}
	return strings.TrimSpace(first), nil
}

// nodeVersion is node's version, refused when util.parseEnv is missing.
func nodeVersion(_ lookupFunc, path string) (string, error) {
	out, err := execute(nil, path, flagEval, nodeVersionScript)
	if err != nil {
		return "", err
	}
	if v := strings.TrimSpace(string(out)); v != "" {
		return v, nil
	}
	return "", fmt.Errorf(badToolFmt, nameNode, errNoParseEnv)
}
