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
	fmtBinDir   = "%s/%s%s"
	dirSep      = "/"
)

var (
	errDumpMissing   = errors.New("a .cbin golden has no .dump companion")
	errDumpStale     = errors.New("the .dump differs from binwire's listing of the .cbin golden")
	errDumpListed    = errors.New("MANIFEST lists the .dump of a listed .cbin golden, which is never listed")
	errDumpOrphan    = errors.New("a .dump has no .cbin golden listed beside it")
	errBinUndecoded  = errors.New("the .cbin golden does not decode")
	errBinNoMate     = errors.New("the .cbin golden's value has no emit json golden listed")
	errBinNotRoundTr = errors.New("the decoded .cbin golden differs from the emit json golden of the same value")
	errBinNoEmit     = errors.New("no emit bin of a selected package writes the .cbin golden's MANIFEST file")
	errBinResolve    = errors.New("an emit's out does not resolve")
	errBinSchema     = errors.New("the .cbin golden's schema is not its value's")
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

// roundTripper is the context of the binary checks for one example: the decoding project, the layout that places its emits, its expected/ directory, its MANIFEST and its selection.
type roundTripper struct {
	p         *build.Project
	layout    *project.Layout
	expected  string
	entries   []manifestEntry
	selectors []string
}

// emitDisplay is the display path an emit writes its file of value v at: its out entry in file mode, `<out>/<v><ext>` otherwise.
func (r roundTripper) emitDisplay(e *ir.Emit, v, ext string) (string, error) {
	at, ok := r.layout.Resolve(e.Out, e.From, source.Span{}, diag.NewBag(nil, ""))
	if !ok {
		return "", fmt.Errorf(fmtBinLine, e.Out, errBinResolve)
	}
	if e.Target == ir.TargetJSON && check.JSONFile(e.Out) {
		return at.Display, nil
	}
	return fmt.Sprintf(fmtBinDir, strings.TrimSuffix(at.Display, dirSep), v, ext), nil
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
		display, err := r.emitDisplay(e, v, ir.JSONExt)
		if err != nil {
			return nil, err
		}
		goldens = append(goldens, manifestGolden(display))
	}
	return goldens, nil
}

// binValue is the (package, value) a .cbin golden's own MANIFEST entry names: the value an emit bin of a selected package writes at the entry's display path. Project.Decode matches by schema, so it names the first of two values of one type; the harness does not.
func (r roundTripper) binValue(golden string) (*ir.Package, *ir.Value, error) {
	i := slices.IndexFunc(r.entries, func(e manifestEntry) bool { return e.golden == golden })
	if i < 0 {
		return nil, nil, fmt.Errorf(fmtBinLine, golden, errBinNoEmit)
	}
	a, err := r.p.Analyze(context.Background(), r.selectors)
	if err != nil {
		return nil, nil, err
	}
	selected := a.Selected()
	for _, pkg := range a.IR() {
		if !slices.Contains(selected, pkg.Name) {
			continue
		}
		for _, e := range pkg.Emits {
			v, err := r.emitWriting(pkg, e, r.entries[i].display)
			if err != nil || v != nil {
				return pkg, v, err
			}
		}
	}
	return nil, nil, fmt.Errorf(fmtBinLine, golden, errBinNoEmit)
}

// emitWriting is the value of pkg the placed emit bin e writes at display; nil for none.
func (r roundTripper) emitWriting(pkg *ir.Package, e *ir.Emit, display string) (*ir.Value, error) {
	if e.Target != ir.TargetBin || e.Dir == "" {
		return nil, nil
	}
	values, err := ir.EmitValues(pkg, e)
	if err != nil {
		return nil, err
	}
	for _, v := range values {
		at, err := r.emitDisplay(e, v.Name, types.BinaryDataExt)
		if err != nil {
			return nil, err
		}
		if at == display {
			return v, nil
		}
	}
	return nil, nil
}

// decoded is Decode of the .cbin golden, its value found by binValue, and the golden's bytes; a refusal, or a schema that is not the value's, is an error.
func (r roundTripper) decoded(golden string) (res *build.DecodeResult, pkg *ir.Package, v *ir.Value, data []byte, err error) {
	if res, data, err = binDecode(r.p, r.expected, golden, r.selectors); err != nil {
		return nil, nil, nil, nil, err
	}
	if pkg, v, err = r.binValue(golden); err != nil {
		return nil, nil, nil, nil, err
	}
	if res.Schema != v.Schema {
		return nil, nil, nil, nil, fmt.Errorf(fmtBinNamed, golden, res.Schema, errBinSchema)
	}
	return res, pkg, v, data, nil
}

// compareDump writes golden's .dump under update, else compares it: binwire.Listing of the .cbin golden over the value its MANIFEST entry names (ADR-0028 §4 TESTKIT-DUMP).
func (r roundTripper) compareDump(golden string, update bool) error {
	_, pkg, v, data, err := r.decoded(golden)
	if err != nil {
		return err
	}
	dump, err := binwire.Listing(data, pkg, v)
	if err != nil {
		return fmt.Errorf(fmtBinLine, golden, err)
	}
	path := filepath.Join(r.expected, filepath.FromSlash(golden+dumpExt))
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

// check is TestBinaryRoundTrip's check for one .cbin golden: Project.Decode gives the bytes of the emit json golden of the value the golden's MANIFEST entry names, which MANIFEST lists.
func (r roundTripper) check(golden string) error {
	res, pkg, v, _, err := r.decoded(golden)
	if err != nil {
		return err
	}
	mates, err := r.jsonGoldens(pkg, v.Name)
	if err != nil {
		return err
	}
	if len(mates) == 0 {
		return fmt.Errorf(fmtBinNamed, golden, v.Name, errBinNoValue)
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
	proj, bag, err := readProject(dir)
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
	layout, err := layoutOf(proj)
	if err != nil {
		t.Fatal(err)
	}
	r := roundTripper{p, layout, expected, entries, selectors}
	for _, golden := range bins {
		if err := r.compareDump(golden, *update); err != nil {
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
	checked := 0
	for _, ex := range all {
		r := roundTripper{p, layout, ex.expected, ex.entries, append([]string{ex.name}, exampleExtra[ex.name]...)}
		for _, golden := range ex.bins {
			checked++
			if err := r.check(golden); err != nil {
				t.Errorf("%s: %v", ex.name, err)
			}
		}
	}
	t.Logf("%d .cbin goldens round-tripped", checked)
}
