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
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	dumpExt     = ".dump"
	fmtBinLine  = "%s: %w"
	fmtBinNamed = "%s: %s: %w"
	fmtBinDiff  = "%s: %w\n--- want\n%s\n--- got\n%s"
	fmtJSONFile = "%s/%s" + ir.JSONExt
	dirSep      = "/"
	selectAll   = "..."
)

var (
	errDumpMissing   = errors.New("a .cbin golden has no .dump companion")
	errDumpStale     = errors.New("the .dump differs from binwire's listing of the .cbin golden")
	errDumpListed    = errors.New("MANIFEST lists the .dump of a listed .cbin golden, which is never listed")
	errDumpOrphan    = errors.New("a .dump has no .cbin golden listed beside it")
	errBinUndecoded  = errors.New("the .cbin golden does not decode")
	errBinNoMate     = errors.New("the .cbin golden's value has no emit json golden listed")
	errBinNotRoundTr = errors.New("the decoded .cbin golden differs from the emit json golden of the same value")
	errBinPackage    = errors.New("the .cbin golden's value belongs to a package the example does not select")
	errBinNoLayout   = errors.New("project.canon declares no layout")
	errBinNoValue    = errors.New("the decoded value is in no emit json of its package")
)

// binGoldens is the .cbin goldens of entries.
func binGoldens(entries []manifestEntry) []string {
	var bins []string
	for _, e := range entries {
		if strings.HasSuffix(e.golden, types.BinaryDataExt) {
			bins = append(bins, e.golden)
		}
	}
	return bins
}

// dumpProblems is what is wrong with the .dump files beside expected's goldens: a .cbin golden with none, a listed `<x>.cbin.dump` of a listed x.cbin, a .dump whose .cbin golden is not listed (ADR-0028 §4 TESTKIT-DUMP). Any other listed file ending in .dump is an ordinary golden.
func dumpProblems(expected string) []error {
	entries, err := parseManifest(expected)
	if err != nil {
		return []error{err}
	}
	listed := map[string]bool{}
	for _, e := range entries {
		listed[e.golden] = true
	}
	var problems []error
	bins := binGoldens(entries)
	for _, g := range bins {
		if listed[g+dumpExt] {
			problems = append(problems, fmt.Errorf(fmtBinLine, g+dumpExt, errDumpListed))
		}
		if _, err := os.Stat(filepath.Join(expected, filepath.FromSlash(g+dumpExt))); err != nil {
			problems = append(problems, fmt.Errorf(fmtBinLine, g, errDumpMissing))
		}
	}
	return append(problems, orphanDumps(expected, listed, bins)...)
}

// orphanDumps is the .dump files under expected that are no listed golden and whose stripped name is not a listed .cbin golden; a walk that fails is a problem too.
func orphanDumps(expected string, listed map[string]bool, bins []string) []error {
	var problems []error
	err := filepath.WalkDir(expected, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, dumpExt) {
			return err
		}
		rel, err := filepath.Rel(expected, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if !listed[name] && !slices.Contains(bins, strings.TrimSuffix(name, dumpExt)) {
			problems = append(problems, fmt.Errorf(fmtBinLine, name, errDumpOrphan))
		}
		return nil
	})
	if err != nil {
		problems = append(problems, err)
	}
	return problems
}

// findingsText is the messages of findings, one per line.
func findingsText(res *build.DecodeResult) string {
	lines := make([]string, 0, len(res.Check.List))
	for _, f := range res.Check.List {
		lines = append(lines, f.Message)
	}
	return strings.Join(lines, "\n")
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
		return nil, nil, fmt.Errorf(fmtBinNamed, golden, findingsText(res), errBinUndecoded)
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
		return fmt.Errorf(fmtBinLine, golden, err)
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
		return fmt.Errorf(fmtBinDiff, golden+dumpExt, errDumpStale, want, dump)
	}
	return nil
}

// roundTripper is the context of TestBinaryRoundTrip for one example: the decoding project, the layout that places its emits, its expected/ directory, its MANIFEST and its selection.
type roundTripper struct {
	p         *build.Project
	layout    *project.Layout
	expected  string
	entries   []manifestEntry
	selectors []string
}

// jsonGoldens is the goldens MANIFEST pairs with the emit json files of value v of pkg: the out entry in file mode, `<out>/<v>.json` in directory mode, for each emit json that writes v (a copy is an emit of its own).
func (r roundTripper) jsonGoldens(pkg *ir.Package, v string) ([]string, error) {
	var goldens []string
	for _, e := range pkg.Emits {
		if e.Target != ir.TargetJSON {
			continue
		}
		values, err := ir.EmitValues(pkg, e)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(values, func(w *ir.Value) bool { return w.Name == v }) {
			continue
		}
		at, ok := r.layout.Resolve(e.Out, e.From, source.Span{}, diag.NewBag(nil, ""))
		if !ok {
			return nil, fmt.Errorf(fmtBinLine, e.Out, errBinNoValue)
		}
		display := at.Display
		if !check.JSONFile(e.Out) {
			display = fmt.Sprintf(fmtJSONFile, strings.TrimSuffix(display, dirSep), v)
		}
		goldens = append(goldens, manifestGolden(display))
	}
	return goldens, nil
}

// selects reports whether the selectors name pkg: exactly, or as a `x...` prefix; no selector names every package.
func selects(selectors []string, pkg string) bool {
	return len(selectors) == 0 || slices.ContainsFunc(selectors, func(s string) bool {
		prefix, tree := strings.CutSuffix(s, selectAll)
		return s == pkg || tree && strings.HasPrefix(pkg, prefix)
	})
}

// check is TestBinaryRoundTrip's check for one .cbin golden: Project.Decode gives the bytes of the emit json golden of the same value of the same package, which MANIFEST lists.
func (r roundTripper) check(golden string) error {
	res, _, err := binDecode(r.p, r.expected, golden, r.selectors)
	if err != nil {
		return err
	}
	if !selects(r.selectors, res.Package) {
		return fmt.Errorf(fmtBinNamed, golden, res.Package, errBinPackage)
	}
	mates, err := r.jsonGoldens(res.IRPkg, res.Value)
	if err != nil {
		return err
	}
	if len(mates) == 0 {
		return fmt.Errorf(fmtBinNamed, golden, res.Value, errBinNoValue)
	}
	for _, mate := range mates {
		if !slices.ContainsFunc(r.entries, func(e manifestEntry) bool { return e.golden == mate }) {
			continue
		}
		want, err := os.ReadFile(filepath.Join(r.expected, filepath.FromSlash(mate)))
		if err != nil {
			return err
		}
		if !bytes.Equal(res.Document, want) {
			return fmt.Errorf(fmtBinDiff, golden, errBinNotRoundTr, want, res.Document)
		}
		return nil
	}
	return fmt.Errorf(fmtBinNamed, golden, strings.Join(mates, " "), errBinNoMate)
}

// layoutOf is the layout project.canon of the project at dir declares, no root overridden.
func layoutOf(dir string) (*project.Layout, error) {
	name := filepath.Join(dir, project.FileName)
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	set := &source.FileSet{}
	src, err := set.Add(project.FileName, filepath.ToSlash(name), data)
	if err != nil {
		return nil, err
	}
	bag := diag.NewBag(set, "")
	proj, err := project.Load(src, bag)
	if err != nil {
		return nil, err
	}
	layout, ok := project.NewLayout(proj, filepath.ToSlash(dir), nil, bag)
	if !ok {
		return nil, errBinNoLayout
	}
	return layout, nil
}

// compareDumps is compareDump of every .cbin golden expected/MANIFEST lists, over the example copy at proj: under -update it writes the .dump files, else it compares them.
func compareDumps(t *testing.T, expected, proj string, selectors []string) {
	t.Helper()
	entries, err := parseManifest(expected)
	if err != nil {
		t.Fatal(err)
	}
	bins := binGoldens(entries)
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
func openBin(t *testing.T, root string) (*build.Project, string) {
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
	return p, proj
}

// exampleBin is an example's expected directory that has a .cbin golden, with its package name and goldens, in MANIFEST order.
type exampleBin struct {
	name, expected string
	entries        []manifestEntry
	bins           []string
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
		entries, err := parseManifest(expected)
		if err != nil {
			t.Fatal(err)
		}
		if bins := binGoldens(entries); len(bins) > 0 {
			all = append(all, exampleBin{manifestName(root, expected), expected, entries, bins})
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
	p, proj := openBin(t, root)
	layout, err := layoutOf(proj)
	if err != nil {
		t.Fatal(err)
	}
	for _, ex := range all {
		r := roundTripper{p, layout, ex.expected, ex.entries, append([]string{ex.name}, exampleExtra[ex.name]...)}
		for _, golden := range ex.bins {
			if err := r.check(golden); err != nil {
				t.Errorf("%s: %v", ex.name, err)
			}
		}
	}
}
