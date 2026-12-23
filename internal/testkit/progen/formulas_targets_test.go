package progen_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

var (
	reConformLine = regexp.MustCompile(`(?m)\[(\w*)\], canon says .*\[(\w*)\]$`)
	reNamespace   = regexp.MustCompile(`(?m)^namespace ([\w:]+::conformance) \{$`)
	reRunFn       = regexp.MustCompile(`(?m)^int (Run\w+Conformance)\(\) \{$`)
	reCppError    = regexp.MustCompile(`(?m)error: (.*)$`)
	reTSError     = regexp.MustCompile(`error (TS\d+)`)
	reQuoted      = regexp.MustCompile(`'[^']*'|"[^"]*"|‘[^’]*’`)
)

// cppEntries are the main's declaration and call of each entry point of a C++ conformance file.
func cppEntries(rel string, content []byte) []string {
	if !strings.HasSuffix(rel, cppConformSuffix) {
		return nil
	}
	ns := reNamespace.FindSubmatch(content)
	if ns == nil {
		return nil
	}
	var out []string
	for _, m := range reRunFn.FindAllSubmatch(content, -1) {
		out = append(out, string(ns[1])+"::"+string(m[1]))
	}
	return out
}

// cppMainText is a main calling every entry point: its exit status is the failures' count.
func cppMainText(entries []string) string {
	var decl, call strings.Builder
	for _, e := range entries {
		ns, fn, _ := strings.Cut(e, "::conformance::")
		fmt.Fprintf(&decl, "namespace %s::conformance { int %s(); }\n", ns, fn)
		fmt.Fprintf(&call, "    failures += %s();\n", e)
	}
	return mainHead + decl.String() + "int main() {\n    int failures = 0;\n" + call.String() + "    return failures == 0 ? 0 : 1;\n}\n"
}

// command runs name with args in dir under limit, holding a cxx slot, and returns its output.
func command(dir string, env []string, limit time.Duration, name string, args ...string) ([]byte, error) {
	defer cxx.Hold()()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = dir, env, waitDelay
	out, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%s: no end after %v: %w", name, limit, ctx.Err())
	}
	if err != nil {
		return out, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// runGoTarget runs `go test` on the module of every package (CONFORMANCE.md §7.1).
func runGoTarget(dir string, tg ftarget) fverdict {
	env := append(os.Environ(), "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod -trimpath", "GOPROXY=off", "GOWORK=off", "GOAMD64="+tg.goamd)
	out, err := command(dir, env, goTestTimeout, goTool, "test", "-count=1", "./...")
	if err == nil {
		return fverdict{}
	}
	if !bytes.Contains(out, []byte(goBuildFailed)) && !bytes.Contains(out, []byte(goSetupFailed)) {
		return conformVerdict(tg, out, err)
	}
	v := compileVerdict(tg, messages(reGoError, out, true), err, out)
	if bytes.Contains(out, []byte(canonSays)) {
		v.keys = append(v.keys, conformVerdict(tg, out, err).keys...)
	}
	return v
}

// runCppTarget links every C++ file of the build with the generated main, at cxx.Flags and the
// target's set, and runs it: the float environment's canary first, then every vector.
func runCppTarget(dir string, i int, tg ftarget) fverdict {
	sources, err := filepath.Glob(filepath.Join(dir, cppDir, "*", cppGlob))
	if err != nil || len(sources) == 0 {
		return harnessOn(tg.name, fmt.Errorf("no C++ source: %w", err))
	}
	bin := filepath.Join(dir, cppDir, cppBinPrefix+strconv.Itoa(i))
	args := append(append(slices.Clone(cxx.Flags), tg.set...), outputFlag, bin)
	args = append(append(args, sources...), filepath.Join(dir, cppMain))
	if out, err := cxx.Compile(exec.Command(tg.cc, args...)); err != nil {
		return compileVerdict(tg, messages(reCppError, out, true), err, out)
	}
	out, err := command(dir, nil, runTimeout, bin)
	if err != nil {
		return conformVerdict(tg, out, err)
	}
	return fverdict{}
}

// runTSTarget compiles the TypeScript with tsc 5.0 and runs every conformance test with node
// --test. tsc writes its JavaScript despite a type error, so a package that compiles is still
// run beside one that does not.
func runTSTarget(dir string, tg ftarget) fverdict {
	files, err := filepath.Glob(filepath.Join(dir, tsDir, "*"+tsExt))
	if err != nil || len(files) == 0 {
		return harnessOn(tg.name, fmt.Errorf("no TypeScript: %w", err))
	}
	js := filepath.Join(dir, jsDir)
	args := append([]string{tg.ts.Compilers[0].Script, "--outDir", js, "--rootDir", filepath.Join(dir, tsDir)}, tsc.Args(tg.ts.Typings, files...)...)
	var v fverdict
	if out, err := command(dir, nil, cxx.Timeout, tg.ts.Node, args...); err != nil {
		v = compileVerdict(tg, messages(reTSError, out, false), err, out)
	}
	if err := writeTypedFile(filepath.Join(js, packageJSON), []byte(moduleJSON)); err != nil {
		return harnessOn(tg.name, err)
	}
	tests, err := filepath.Glob(filepath.Join(js, "*"+testJSSuffix))
	if err != nil || len(tests) == 0 {
		return harnessOn(tg.name, fmt.Errorf("no compiled test: %w", err))
	}
	out, err := command(js, nil, runTimeout, tg.ts.Node, append([]string{"--test"}, tests...)...)
	if err == nil {
		return v
	}
	run := conformVerdict(tg, out, err)
	if v.Kind == "" {
		return run
	}
	v.keys = append(v.keys, run.keys...)
	v.Text, v.Detail = v.Text+"; "+run.Text, v.Detail+run.Detail
	return v
}

// harnessOn is a failure of the harness itself on target, named by its operation, not its paths.
func harnessOn(target string, err error) fverdict {
	v := harnessVerdict(err)
	v.Text, v.Detail = v.Sig+" "+target, err.Error()
	return fverdict{verdict: v, target: target, keys: []string{v.Text}}
}

// compileVerdict is a target that does not build what the compiler generated, a key per error.
func compileVerdict(tg ftarget, errs []string, err error, out []byte) fverdict {
	return failedOn(kindFormulaCompile, tg.name, errs, tg.name+": "+exitText(err), string(out))
}

// conformVerdict is a conformance run that failed: a key per shape of what differs.
func conformVerdict(tg ftarget, out []byte, err error) fverdict {
	return failedOn(kindFormulaConform, tg.name, mismatchShapes(tg.family, string(out)), tg.name+": "+exitText(err), string(out))
}

// exitText is how a toolchain ended, without the paths an error names: an archive's failure
// line holds no host path.
func exitText(err error) string {
	var exit *exec.ExitError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return exitTimeout
	case errors.As(err, &exit):
		return exit.ProcessState.String()
	}
	return exitNotRun
}

// mismatchShapes are what differs from the evaluator: "value" (same code, other bits), "code"
// (another error code, or one against a value), "fault" (C++'s float environment), "fail"
// (anything else: a crash, a panic, a timeout, a module that does not load).
func mismatchShapes(family, out string) []string {
	var got []string
	for _, m := range reConformLine.FindAllStringSubmatch(out, -1) {
		got = append(got, map[bool]string{true: shapeValue, false: shapeCode}[m[1] == m[2]])
	}
	if family == familyTS && strings.Contains(out, canonSays) {
		got = append(got, shapeValue)
	}
	if family == familyTS && strings.Count(out, assertionError) > strings.Count(out, canonSays) {
		got = append(got, shapeCode)
	}
	if strings.Contains(out, floatEnvironment) {
		got = append(got, shapeFault)
	}
	if len(got) == 0 {
		got = append(got, shapeFail)
	}
	return got
}

// messages are a failed compile's error messages: quoted names cut, and with cut the digits and
// whatever follows a message's first colon (the names in `undefined: x`, a vet finding's code).
func messages(re *regexp.Regexp, out []byte, cut bool) []string {
	var parts []string
	for _, m := range re.FindAllSubmatch(out, -1) {
		msg := reQuoted.ReplaceAllString(string(m[1]), "_")
		if cut {
			msg, _, _ = strings.Cut(generic(msg), ":")
		}
		parts = append(parts, msg)
	}
	if len(parts) == 0 {
		return []string{shapeFail}
	}
	return parts
}
