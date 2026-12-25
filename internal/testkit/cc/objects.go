package cc

import (
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// run runs the tool exe with args and returns its standard output, failing t when it fails.
func run(t *testing.T, exe string, args ...string) string {
	t.Helper()
	// Not exec.Command: gosec G204 reads its variable path as a tainted launch (as cxx's probe does).
	out, err := cxx.Output(&exec.Cmd{Path: exe, Args: slices.Concat([]string{exe}, args)})
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		t.Fatalf(failedFmt, exe, args, err, exit.Stderr)
	}
	if err != nil {
		t.Fatalf(failedFmt, exe, args, err, "")
	}
	return string(out)
}

// Size is the byte size of every section of the object, from size -A: a section named, its bytes.
func Size(t *testing.T, obj string) map[string]uint64 {
	t.Helper()
	sizes := map[string]uint64{}
	for line := range strings.SplitSeq(run(t, find(t).Size, sizeAll, obj), lineSep) {
		f := strings.Fields(line)
		if len(f) <= sectionField || f[0] == totalName {
			continue
		}
		if n, err := strconv.ParseUint(f[sizeField], decBase, sizeBits); err == nil {
			sizes[f[0]] = n
		}
	}
	return sizes
}

// DataSections are the sections of sizes holding bytes that are mutable or initialised (.data, .bss, thread-local, .init_array): none in an object of CT-09.
func DataSections(sizes map[string]uint64) []string {
	var names []string
	for name, n := range sizes { //canon:unordered sorted below
		if n > 0 && named(name, dataNames) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// named reports whether name is one of prefixes or a -fdata-sections form of one.
func named(name string, prefixes []string) bool {
	for _, p := range prefixes {
		if name == p || strings.HasPrefix(name, p+nameSep) {
			return true
		}
	}
	return false
}

// Relocs are the relocation sections of the object that patch data: a .rela or .rel section, with bytes, whose target is mutable or relocated data (not .rodata: DECISIONS 740).
// Build the object -fPIC: a pointer in const data shows (DECISIONS 728); calls in code do not count.
func Relocs(t *testing.T, obj string) []string {
	t.Helper()
	var found []string
	for _, m := range reSection.FindAllStringSubmatch(run(t, find(t).Readelf, readelfWide, obj), -1) {
		target, ok := relocTarget(m[1])
		if n, err := strconv.ParseUint(m[sizeGroup], hexBase, sizeBits); ok && err == nil && n > 0 && named(target, dataNames) {
			found = append(found, m[1])
		}
	}
	slices.Sort(found)
	return found
}

// relocTarget is the section a relocation section named name patches.
func relocTarget(name string) (string, bool) {
	for _, p := range []string{relaPrefix, relPrefix} {
		if rest, ok := strings.CutPrefix(name, p+nameSep); ok {
			return nameSep + rest, true
		}
	}
	return "", false
}

// UndefinedSymbols are the names the object leaves undefined, from nm -u, sorted.
func UndefinedSymbols(t *testing.T, obj string) []string {
	t.Helper()
	return symbols(t, obj, 1, nmUndefined)
}

// symbols are the last field of each line of at least least fields nm prints of obj with option, sorted.
func symbols(t *testing.T, obj string, least int, option string) []string {
	t.Helper()
	var names []string
	for line := range strings.SplitSeq(run(t, find(t).NM, option, obj), lineSep) {
		if f := strings.Fields(line); len(f) >= least {
			names = append(names, f[len(f)-1])
		}
	}
	slices.Sort(names)
	return names
}

// DefinedSymbols are the external names the object defines, from the lines of nm -g that have an address, sorted.
func DefinedSymbols(t *testing.T, obj string) []string {
	t.Helper()
	return symbols(t, obj, nmDefinedFields, nmExternal)
}

// Allowed is the undefined-symbol set CS-34 permits an object of the row: {abort} when hosted, empty when freestanding.
func (r Row) Allowed() []string {
	if r.Hosted {
		return []string{TrapSymbol}
	}
	return nil
}

// Unexpected are the symbols of syms the row does not allow.
func (r Row) Unexpected(syms []string) []string {
	allowed := r.Allowed()
	var bad []string
	for _, s := range syms {
		if !slices.Contains(allowed, s) {
			bad = append(bad, s)
		}
	}
	return bad
}
