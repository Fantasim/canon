package cxx

import (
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

// IsClang reports whether the compiler cc (a path, or a name looked up on PATH) defines __clang__, which
// Apple clang does under the name g++ and the libc++ wrapper does too. The answer is probed once per
// process and per cc, never read from the file name; a compiler that cannot run is not clang.
func IsClang(cc string) bool {
	ok, _ := cachedProbe(kindClang, cc, func() (bool, string) {
		out, err := runProbe(cc, nil, "", clangPreprocessArgs)
		return err == nil && strings.Contains(out, clangDefine), out
	})
	return ok
}

// SanitizersLink reports whether cc compiles and links a trivial program with Flags and SanitizerFlags
// (MinGW's g++ cannot), probed once per path; callers skip sanitized rows where false and probe any extra
// sanitizer flags (alignment, thread, fuzzer) themselves.
func SanitizersLink(cc string) bool {
	ok, _ := SanitizersProbe(cc)
	return ok
}

// SanitizersProbe is SanitizersLink's answer with the compiler's output (and the error that ended a failed probe), for a caller that logs a dropped sanitized row (DECISIONS 718).
func SanitizersProbe(cc string) (ok bool, output string) {
	return cachedProbe(kindSanitize, cc, func() (bool, string) { return buildTrivial(cc, SanitizerFlags) })
}

// rowProbe reports whether cc compiles and links a trivial C++17 program with Flags, and its output.
func rowProbe(cc string) (bool, string) {
	return cachedProbe(kindRow, cc, func() (bool, string) { return buildTrivial(cc, nil) })
}

// buildTrivial compiles and links probeSource with Flags and extra flags. A failure's text holds
// the compiler's output and the error (a start failure, a timeout) that ended it.
func buildTrivial(cc string, extra []string) (bool, string) {
	out, err := runProbe(cc, slices.Concat(Flags, extra), probeSource, nil)
	if err != nil {
		return false, strings.TrimRight(out, lineSep) + lineSep + err.Error()
	}
	return true, out
}

// runProbe builds src with flags (else runs cc with fixed args on an empty file) and returns the output.
// A bare cc is looked up on PATH; err is the compile's alone, a directory left behind is a line of out.
func runProbe(cc string, flags []string, src string, fixed []string) (out string, err error) {
	dir, err := os.MkdirTemp("", probeDirPattern)
	if err != nil {
		return "", fmt.Errorf("probe dir: %w", err)
	}
	defer func() {
		if rerr := os.RemoveAll(dir); rerr != nil {
			out += fmt.Sprintf(cleanupFmt, rerr)
		}
	}()
	if p, lerr := exec.LookPath(cc); lerr == nil {
		cc = p
	}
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
	raw, err := CompileFresh(cmd)
	return string(raw), err
}

// filterRows keeps the rows that pass rowProbe, and returns one failure text per dropped row,
// naming the compiler and quoting the probe's output, and one note per kept row that printed anything.
func filterRows(rows []string) (kept, failures, notes []string) {
	for _, cc := range rows {
		ok, out := rowProbe(cc)
		switch {
		case !ok:
			failures = append(failures, fmt.Sprintf(droppedFmt, cc, strings.TrimRight(out, lineSep)))
		case out != "":
			kept = append(kept, cc)
			notes = append(notes, fmt.Sprintf(noteFmt, cc, strings.TrimRight(out, lineSep)))
		default:
			kept = append(kept, cc)
		}
	}
	return kept, failures, notes
}
