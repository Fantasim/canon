package golden

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	dumpExt      = ".dump"
	fmtBinLine   = "%s: %w"
	fmtBinNamed  = "%s: %s: %w"
	fmtBinDecode = "%s: %v"
)

var (
	errBinMalformed  = errors.New("malformed MANIFEST line")
	errDumpMissing   = errors.New("a .cbin golden has no .dump companion")
	errDumpStale     = errors.New("the .dump differs from binwire's listing of the .cbin golden")
	errDumpListed    = errors.New("MANIFEST lists a .dump, which is never listed")
	errDumpOrphan    = errors.New("a .dump has no .cbin golden listed beside it")
	errBinUndecoded  = errors.New("the .cbin golden does not decode")
	errBinNoMate     = errors.New("the .cbin golden's value has no emit json golden listed")
	errBinNotRoundTr = errors.New("the decoded .cbin golden differs from the emit json golden of the same value")
)

// manifestGoldens is the golden names expected/MANIFEST lists, in order.
func manifestGoldens(expected string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(expected, manifestFile))
	if err != nil {
		return nil, err
	}
	var goldens []string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "" {
			continue
		}
		_, golden, ok := strings.Cut(line, " ")
		if !ok {
			return nil, fmt.Errorf(fmtBinLine, line, errBinMalformed)
		}
		goldens = append(goldens, golden)
	}
	return goldens, nil
}

// binGoldens is the .cbin goldens of goldens.
func binGoldens(goldens []string) []string {
	var bins []string
	for _, g := range goldens {
		if strings.HasSuffix(g, types.BinaryDataExt) {
			bins = append(bins, g)
		}
	}
	return bins
}

// dumpProblems is what is wrong with the .dump files beside expected's goldens: a .cbin golden with none, a .dump MANIFEST lists, a .dump with no .cbin golden listed (ADR-0028 §4 TESTKIT-DUMP).
func dumpProblems(expected string) []error {
	goldens, err := manifestGoldens(expected)
	if err != nil {
		return []error{err}
	}
	var problems []error
	listed := map[string]bool{}
	for _, g := range goldens {
		listed[g] = true
		if strings.HasSuffix(g, dumpExt) {
			problems = append(problems, fmt.Errorf(fmtBinLine, g, errDumpListed))
		}
	}
	for _, g := range binGoldens(goldens) {
		if _, err := os.Stat(filepath.Join(expected, filepath.FromSlash(g+dumpExt))); err != nil {
			problems = append(problems, fmt.Errorf(fmtBinLine, g, errDumpMissing))
		}
	}
	return append(problems, orphanDumps(expected, listed)...)
}

// orphanDumps is the .dump files under expected whose .cbin golden MANIFEST does not list.
func orphanDumps(expected string, listed map[string]bool) []error {
	var problems []error
	_ = filepath.WalkDir(expected, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, dumpExt) {
			return err
		}
		rel, err := filepath.Rel(expected, strings.TrimSuffix(path, dumpExt))
		if err == nil && !listed[filepath.ToSlash(rel)] {
			problems = append(problems, fmt.Errorf(fmtBinLine, filepath.ToSlash(rel)+dumpExt, errDumpOrphan))
		}
		return nil
	})
	return problems
}

// binDecode is Decode of the .cbin golden over p, every selector's package selected, and the golden's bytes; a refusal is an error.
func binDecode(p *build.Project, expected, golden string, selectors []string) (*build.DecodeResult, []byte, error) {
	name := filepath.Join(expected, filepath.FromSlash(golden))
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, nil, err
	}
	res, err := p.Decode(context.Background(), filepath.ToSlash(name), selectors)
	if err != nil {
		return nil, nil, err
	}
	if res.Check.Summary.Errors > 0 || res.Document == nil {
		return nil, nil, fmt.Errorf(fmtBinNamed, golden, fmt.Sprint(res.Check.List), errBinUndecoded)
	}
	return res, data, nil
}

// compareDump writes golden's .dump under update, else compares it: binwire.Listing of the .cbin golden over the value Project.Decode matches (ADR-0028 §4 TESTKIT-DUMP).
func compareDump(p *build.Project, expected, golden string, selectors []string, update bool) error {
	res, data, err := binDecode(p, expected, golden, selectors)
	if err != nil {
		return err
	}
	dump, err := binwire.Listing(data, res.IRPkg, res.IRValue)
	if err != nil {
		return fmt.Errorf(fmtBinDecode, golden, err)
	}
	path := filepath.Join(expected, filepath.FromSlash(golden+dumpExt))
	if update {
		return os.WriteFile(path, dump, filePerm)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf(fmtBinLine, golden, errors.Join(errDumpMissing, err))
	}
	if !bytes.Equal(dump, want) {
		return fmt.Errorf("%s: %w\n--- want\n%s\n--- got\n%s", golden+dumpExt, errDumpStale, want, dump)
	}
	return nil
}

// roundTrip is the check of TestBinaryRoundTrip for one .cbin golden: Project.Decode gives the bytes of the emit json golden of the same value (the golden of the same name, .json, which MANIFEST lists).
func roundTrip(p *build.Project, expected, golden string, listed []string, selectors []string) error {
	res, _, err := binDecode(p, expected, golden, selectors)
	if err != nil {
		return err
	}
	mate := strings.TrimSuffix(golden, types.BinaryDataExt) + ir.JSONExt
	if !slices.Contains(listed, mate) {
		return fmt.Errorf(fmtBinLine, golden, errBinNoMate)
	}
	want, err := os.ReadFile(filepath.Join(expected, filepath.FromSlash(mate)))
	if err != nil {
		return err
	}
	if !bytes.Equal(res.Document, want) {
		return fmt.Errorf("%s: %w\n--- want\n%s\n--- got\n%s", golden, errBinNotRoundTr, want, res.Document)
	}
	return nil
}

// compareDumps is compareDump of every .cbin golden expected/MANIFEST lists, over the example copy at proj: under -update it writes the .dump files, else it compares them.
func compareDumps(t *testing.T, expected, proj string, selectors []string) {
	t.Helper()
	goldens, err := manifestGoldens(expected)
	if err != nil {
		t.Fatal(err)
	}
	bins := binGoldens(goldens)
	if len(bins) == 0 {
		return
	}
	_, read := exampleRoots(t, proj)
	p, err := build.Open(project.OS(), filepath.ToSlash(proj), build.Options{Roots: read})
	if err != nil {
		t.Fatal(err)
	}
	for _, golden := range bins {
		if err := compareDump(p, expected, golden, selectors, *update); err != nil {
			t.Error(err)
		}
	}
}

// openBin copies examples/ into a temporary project and opens it for Decode, the read roots redirected as TestExamples does.
func openBin(t *testing.T, root string) *build.Project {
	t.Helper()
	proj := exampleCopy(t.TempDir())
	if err := copyProject(proj, root); err != nil {
		t.Fatal(err)
	}
	_, read := exampleRoots(t, proj)
	p, err := build.Open(project.OS(), filepath.ToSlash(proj), build.Options{Roots: read})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// exampleBin is an example's expected directory that has a .cbin golden, with its package name and goldens, in MANIFEST order.
type exampleBin struct {
	name, expected string
	goldens, bins  []string
}

// exampleBins is every example under root that has a .cbin golden, and how many MANIFEST files root has.
func exampleBins(t *testing.T, root string) (all []exampleBin, manifests int) {
	t.Helper()
	found, err := discoverManifests(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range found {
		expected := filepath.Dir(m)
		goldens, err := manifestGoldens(expected)
		if err != nil {
			t.Fatal(err)
		}
		if bins := binGoldens(goldens); len(bins) > 0 {
			all = append(all, exampleBin{manifestName(root, expected), expected, goldens, bins})
		}
	}
	return all, len(found)
}

// Every .cbin golden has its .dump (ADR-0028 §4 TESTKIT-DUMP), and no MANIFEST lists a .dump.
func TestBinGoldensHaveDump(t *testing.T) {
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	found, err := discoverManifests(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range found {
		for _, problem := range dumpProblems(filepath.Dir(m)) {
			t.Errorf("%s: %v", manifestName(root, filepath.Dir(m)), problem)
		}
	}
	t.Logf("%d MANIFEST files checked", len(found))
}

// ADR-0028 §10 D-BINACCEPT, §4 TESTKIT-DUMP: every .cbin golden decodes, through Project.Decode, to the emit json golden of the same value, byte for byte.
func TestBinaryRoundTrip(t *testing.T) {
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	all, _ := exampleBins(t, root)
	if len(all) == 0 {
		t.Log("no MANIFEST lists a .cbin golden: nothing to round-trip yet")
		return
	}
	p := openBin(t, root)
	for _, ex := range all {
		for _, golden := range ex.bins {
			selectors := append([]string{ex.name}, exampleExtra[ex.name]...)
			if err := roundTrip(p, ex.expected, golden, ex.goldens, selectors); err != nil {
				t.Errorf("%s: %v", ex.name, err)
			}
		}
	}
}
