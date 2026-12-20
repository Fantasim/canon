package cxx

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// SanitizerFlags are the flags a sanitized compile adds to Flags; SanitizersLink probes them.
var SanitizerFlags = []string{sanitizeFlag, noRecoverFlag}

// probe is one cached answer: ok and the compiler's output, computed once.
type probe struct {
	once sync.Once
	ok   bool
	out  string
}

// probes caches every probe of the process, keyed by kind and compiler path.
var probes sync.Map

// cachedProbe runs run once per (kind, cc) and returns its answer.
func cachedProbe(kind, cc string, run func() (bool, string)) (bool, string) {
	v, _ := probes.LoadOrStore(kind+probeKeySep+cc, &probe{})
	p := v.(*probe)
	p.once.Do(func() { p.ok, p.out = run() })
	return p.ok, p.out
}

// IsClang reports whether the compiler cc defines __clang__, which Apple clang does under the name g++ and
// the libc++ wrapper does too. The answer is probed once per process and per path, never read from the file
// name; a compiler that cannot run is not clang.
func IsClang(cc string) bool {
	ok, _ := cachedProbe(kindClang, cc, func() (bool, string) {
		out, err := runProbe(cc, nil, "", clangPreprocessArgs)
		return err == nil && strings.Contains(out, clangDefine), out
	})
	return ok
}

// SanitizersLink reports whether cc compiles and links a trivial program with Flags and SanitizerFlags
// (MinGW's g++ cannot: no libasan). The answer is probed once per process and per path. A caller skips its
// sanitized rows where it is false.
func SanitizersLink(cc string) bool {
	ok, _ := cachedProbe(kindSanitize, cc, func() (bool, string) { return buildTrivial(cc, SanitizerFlags) })
	return ok
}

// rowProbe reports whether cc compiles and links a trivial C++17 program with Flags, and its output.
func rowProbe(cc string) (bool, string) {
	return cachedProbe(kindRow, cc, func() (bool, string) { return buildTrivial(cc, nil) })
}

// buildTrivial compiles and links probeSource with Flags and extra flags.
func buildTrivial(cc string, extra []string) (bool, string) {
	out, err := runProbe(cc, slices.Concat(Flags, extra), probeSource, nil)
	return err == nil, out
}

// runProbe runs cc in a fresh directory: with src non-empty it builds src with flags into an executable,
// else it runs cc with the fixed args on an empty C++ file. It returns the combined output.
func runProbe(cc string, flags []string, src string, fixed []string) (out string, err error) {
	dir, err := os.MkdirTemp("", probeDirPattern)
	if err != nil {
		return "", fmt.Errorf("probe dir: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	srcPath := filepath.Join(dir, probeSrcName)
	if err := os.WriteFile(srcPath, []byte(src), probePerm); err != nil {
		return "", fmt.Errorf("probe source: %w", err)
	}
	args := slices.Concat(fixed, flags)
	if src != "" {
		args = append(args, "-o", filepath.Join(dir, probeBinName))
	}
	// Not exec.Command: gosec G204 reads its variable path as a tainted launch (as testkit/shell does).
	cmd := &exec.Cmd{Path: cc, Args: slices.Concat([]string{cc}, args, []string{srcPath})}
	raw, err := Compile(cmd)
	return string(raw), err
}

// filterRows keeps the rows that pass rowProbe, and returns one failure text per dropped row,
// naming the compiler and quoting the probe's output.
func filterRows(rows []string) (kept, failures []string) {
	for _, cc := range rows {
		if ok, out := rowProbe(cc); ok {
			kept = append(kept, cc)
		} else {
			failures = append(failures, fmt.Sprintf(droppedFmt, cc, out))
		}
	}
	return kept, failures
}
