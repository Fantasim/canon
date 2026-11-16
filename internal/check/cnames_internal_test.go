package check

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	cNamesAnchor = "The C library global names, sorted by byte:"
	cNamesSpec   = "../../spec/CODEGEN.md"
	macroFile    = "../ir/text/cpp_macros.txt"
	stdSection   = "\n[std]\n"
	warnSection  = "\n[warn]\n"
	atomicPrefix = "ATOMIC_"
	blockBreak   = "\n\n"
)

// DECISIONS 519, 576, CODEGEN.md §2.1: the names after "sorted by byte:" (a blank line ends them, `strings.Fields` reads them as CODEGEN.md §3.4's list is) are the table of tables.go, name for name.
func TestCNamesListIsTheDocuments(t *testing.T) {
	data, err := os.ReadFile(filepath.FromSlash(cNamesSpec))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(data), cNamesAnchor)
	if !found {
		t.Fatalf("CODEGEN.md §2.1 has no sentence %q", cNamesAnchor)
	}
	list, _, _ := strings.Cut(rest, blockBreak)
	doc := strings.Fields(list)
	var table []string
	for name := range cLibraryNames { //canon:unordered sorted below
		table = append(table, name)
	}
	slices.Sort(doc)
	slices.Sort(table)
	if !slices.Equal(doc, table) {
		t.Errorf("CODEGEN.md §2.1 lists %d names, tables.go %d: they differ (document only: %v; table only: %v)",
			len(doc), len(table), difference(doc, table), difference(table, doc))
	}
}

// DECISIONS 576, CODEGEN.md §3.4: every [std] macro of cpp_macros.txt (the ten headers of DECISIONS 388, <atomic>'s ATOMIC_* apart) is a name of the table: the names a hand-written list missed (FP_FAST_FMAF, FP_FAST_FMAL).
func TestCNamesHoldTheStdMacros(t *testing.T) {
	data, err := os.ReadFile(filepath.FromSlash(macroFile))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(data), stdSection)
	std, _, _ := strings.Cut(rest, warnSection)
	seen := 0
	for _, name := range strings.Fields(std) {
		if strings.HasPrefix(name, atomicPrefix) || strings.HasPrefix(name, "#") {
			continue
		}
		seen++
		if !cLibraryNames[name] {
			t.Errorf("%s is a [std] macro of %s and not in the table", name, macroFile)
		}
	}
	if seen == 0 {
		t.Fatalf("%s: no [std] names read", macroFile)
	}
}

// difference is the names of a that b lacks (the same as internal/ir's onlyIn, which this package cannot import from a test).
func difference(a, b []string) []string {
	var out []string
	for _, n := range a {
		if !slices.Contains(b, n) {
			out = append(out, n)
		}
	}
	return out
}
