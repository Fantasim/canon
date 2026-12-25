package golden

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/memo"
	"github.com/fantasim/canonlang/internal/types"
	"golang.org/x/tools/txtar"
)

// The two projects whose binary files every reader reads (ADR-0028 §9.6, §9.8): the acceptance package of §10.2 and BINARY.md §11's vectors.
const (
	vectorsDir     = "../../binwire/testdata/vectors"
	vectorsGoMod   = "example.com/data"
	vectorsProject = "project vectors {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n  go_module {\n    out: \"" + vectorsGoMod + "\"\n  }\n}\n"
	rootMark       = "@"
	jsonExt        = ".json"
	hostileDir     = "hostile"
	flowPkg        = "flow"
	vectorsName    = "vectors"
	verdictsPath   = "expected/verdicts.txt"
	acceptancePkgs = "features.binary"
)

// The values of the vectors' packages a data emit can select: `rewards` of coded is a list (E8015), and `scalars` of vec holds a UInt64 past 2^53, which a TypeScript module refuses to hold (E8101); the files of the others are read by binwire alone (ADR-0028 §9.8).
const (
	codedValues = "values: [badges, streams, awards]"
	vecTSValues = "values: [opts, drop, statuses, cells, squares, marks, misc, probe]"
)

// vectorEmits are the data emits of each target the vectors' packages with a selectable value get (ADR-0028 §9.8).
var vectorEmits = []string{
	"emit c { out: \"@out/c/%[1]s\", mode: data%[2]s }\n",
	"emit go { out: \"@out/go/%[1]s\", package: \"%[1]s\", mode: data%[2]s }\n",
	"emit cpp { out: \"@out/cpp/%[1]s\", namespace: \"bv::%[1]s\", mode: data%[2]s }\n",
	"emit ts { out: \"@out/ts/%[1]s.ts\", mode: data%[3]s }\n",
}

// binValue is a value written by an emit bin: its package and value, its file's bytes and its path under the project's directory.
type binValue struct {
	p    *ir.Package
	v    *ir.Value
	file []byte
	path string
}

// binBuilt is a project built for the binary readers: its packages, every output by its path under the project (the roots resolved), the values its binary files are of, the project's Go module, and its directory.
type binBuilt struct {
	name   string
	pkgs   []*ir.Package
	proj   *project.Project
	out    map[string][]byte
	values []binValue
	dir    string
	// goos is the host the drivers are built for, which decides whether the C ones are (targets).
	goos string
	// hostile: TestBinaryVerdicts reads the directed hostile files of each value of a project that has no verdicts.txt (the value-label project).
	hostile bool
}

// pkg is the package named name.
func (b *binBuilt) pkg(name string) *ir.Package {
	i := slices.IndexFunc(b.pkgs, func(p *ir.Package) bool { return p.Name == name })
	if i < 0 {
		return nil
	}
	return b.pkgs[i]
}

// valueOf is the binary file of value name of package pkg.
func (b *binBuilt) valueOf(pkg, name string) (binValue, bool) {
	i := slices.IndexFunc(b.values, func(bv binValue) bool { return bv.p.Name == pkg && bv.v.Name == name })
	if i < 0 {
		return binValue{}, false
	}
	return b.values[i], true
}

// binSubjects are the projects built, once each per test binary: a build outlives the test that asked first.
var (
	acceptanceBuilt, vectorsBuilt memo.Memo[*binBuilt]
)

// binWork is the directory every reader of every subject is built in, removed when the tests end.
var (
	binWork     string
	binWorkOnce sync.Once
)

// workDir is a new directory under binWork.
func workDir(t *testing.T, name string) string {
	t.Helper()
	binWorkOnce.Do(func() {
		dir, err := os.MkdirTemp("", "golden-bin-")
		if err != nil {
			t.Fatal(err)
		}
		binWork = dir
	})
	dir, err := os.MkdirTemp(binWork, name+"-")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// examplesProject is a copy of examples/ opened for building, once: a build outlives the test that made it.
var (
	examplesOpen memo.Memo[openedExamples]
	othersBuilt  memo.Memo[[]*binBuilt]
)

// openedExamples is the copy of examples/ and the project opened on it.
type openedExamples struct {
	p    *build.Project
	copy string
}

// exampleProject is examples/ copied and opened (the read roots redirected), once per test binary.
func exampleProject(t *testing.T) (*build.Project, string) {
	t.Helper()
	o := examplesOpen.Get(t, "examples/", func() openedExamples { return openExamplesCopy(t) })
	return o.p, o.copy
}

// openExamplesCopy copies examples/, edits the copy and opens it.
func openExamplesCopy(t *testing.T, edits ...func(*testing.T, string)) openedExamples {
	t.Helper()
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	proj := exampleCopy(workDir(t, "examples"))
	if err := copyProject(proj, root); err != nil {
		t.Fatal(err)
	}
	for _, edit := range edits {
		edit(t, proj)
	}
	_, read := exampleRoots(t, proj)
	p, err := build.Open(project.OS(), filepath.ToSlash(proj), build.Options{Roots: read})
	if err != nil {
		t.Fatal(err)
	}
	return openedExamples{p, proj}
}

// otherExamples are the examples with a binary golden but the acceptance package, each built for the readers' targets: their good files are read by every driver their package has, with the mutants of each.
func otherExamples(t *testing.T) []*binBuilt {
	t.Helper()
	return othersBuilt.Get(t, "the other examples", func() []*binBuilt {
		root, err := filepath.Abs(examplesDir)
		if err != nil {
			t.Fatal(err)
		}
		all, _ := exampleBins(t, root)
		p, proj := exampleProject(t)
		var built []*binBuilt
		for _, ex := range all {
			if ex.name == acceptancePkgs {
				continue
			}
			b := buildBinary(t, p, proj, append([]string{ex.name}, exampleExtra[ex.name]...))
			b.name = ex.name
			built = append(built, b)
		}
		return built
	})
}

// acceptance is the acceptance package built (ADR-0028 §10.2): its goldens' binary files are its values.
func acceptance(t *testing.T) *binBuilt {
	t.Helper()
	return acceptanceBuilt.Get(t, "the acceptance package", func() *binBuilt {
		o := openExamplesCopy(t, appendEmits)
		p, proj := o.p, o.copy
		selectors := append([]string{acceptancePkgs}, exampleExtra[acceptancePkgs]...)
		b := buildBinary(t, p, proj, selectors)
		b.name = acceptancePkgs
		b.dir = filepath.Join(examplesDir, filepath.FromSlash(strings.ReplaceAll(acceptancePkgs, ".", "/")))
		return b
	})
}

// vectors are BINARY.md §11's vectors built with a data emit per target (ADR-0028 §9.8), their files the committed ones.
func vectors(t *testing.T) *binBuilt {
	t.Helper()
	return vectorsBuilt.Get(t, "the vectors", func() *binBuilt {
		proj := workDir(t, "vectors")
		editVectors(t, proj)
		p, err := build.Open(project.OS(), filepath.ToSlash(proj), build.Options{})
		if err != nil {
			t.Fatal(err)
		}
		b := buildBinary(t, p, proj, nil)
		b.name = vectorsName
		b.dir = vectorsDir
		b.values = vectorFiles(t, b)
		return b
	})
}

// vectorFiles are the committed files of every value of the vectors (BINARY.md §11): `<package>.<value>.cbin`.
func vectorFiles(t *testing.T, b *binBuilt) []binValue {
	t.Helper()
	var out []binValue
	for _, p := range b.pkgs {
		for _, v := range p.Values {
			name := p.Name + "." + v.Name + types.BinaryDataExt
			file, err := os.ReadFile(filepath.Join(vectorsDir, name))
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, binValue{p, v, file, name})
		}
	}
	return out
}

// editVectors copies the vectors' sources into dir with a data emit per target added to each package that has a value one can select, and the project file of vectorsProject.
func editVectors(t *testing.T, dir string) {
	t.Helper()
	err := fs.WalkDir(os.DirFS(vectorsDir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != canonExt && path.Ext(p) != jsonExt {
			return err
		}
		body, err := os.ReadFile(filepath.Join(vectorsDir, filepath.FromSlash(p)))
		if err != nil {
			return err
		}
		if path.Ext(p) == canonExt && p != project.FileName {
			body = []byte(string(body) + vectorEmitsOf(path.Dir(p)))
		}
		to := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), dirPerm); err != nil {
			return err
		}
		return os.WriteFile(to, body, filePerm)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, project.FileName), []byte(vectorsProject), filePerm); err != nil {
		t.Fatal(err)
	}
}

// vectorEmitsOf is the data emits package pkg gets: none for flow, whose stored function a data emit refuses (E8013), and a list of values for coded.
func vectorEmitsOf(pkg string) string {
	if pkg == flowPkg {
		return ""
	}
	values, tsValues := "", ""
	switch pkg {
	case "coded":
		values, tsValues = ", "+codedValues, ", "+codedValues
	case "vec":
		tsValues = ", " + vecTSValues
	}
	var b strings.Builder
	for _, f := range vectorEmits {
		fmt.Fprintf(&b, f, pkg, values, tsValues)
	}
	return b.String()
}

// scratchFiles are files with vectorsProject's project file, in a copy: the caller's map is not written.
func scratchFiles(files map[string][]byte) map[string][]byte {
	out := maps.Clone(files)
	out[project.FileName] = []byte(vectorsProject)
	return out
}

// scratchBuilt is the project of files (paths under the project) with vectorsProject's project file, built in a new directory under binWork for the readers' targets.
func scratchBuilt(t *testing.T, name string, files map[string][]byte) *binBuilt {
	t.Helper()
	dir := workDir(t, name)
	writeFiles(t, dir, scratchFiles(files))
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return buildBinary(t, p, dir, nil)
}

// labelBuilt is the value-label project, built once per test binary.
var labelBuilt memo.Memo[*binBuilt]

// valueLabel is the scratch project of testdata/binverdict/valuelabel.txtar built for the readers' targets: two data values of one own record class and the value of a class no other value has (log-2026-12-15 "CPP-VALUELABEL"), its directed hostile files read beside its good files and their mutants.
func valueLabel(t *testing.T) *binBuilt {
	t.Helper()
	return labelBuilt.Get(t, "the value-label project", func() *binBuilt {
		ar, err := txtar.ParseFile("testdata/binverdict/valuelabel.txtar")
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		for _, f := range ar.Files {
			files[f.Name] = f.Data
		}
		b := scratchBuilt(t, "valuelabel", files)
		b.name, b.hostile = "valuelabel", true
		return b
	})
}

// buildBinary builds the project p at dir for the readers' targets and the binary files, selectors as given (none: every package); the outputs by the path their root resolves them to.
func buildBinary(t *testing.T, p *build.Project, dir string, selectors []string) *binBuilt {
	t.Helper()
	ctx := context.Background()
	res, err := p.Build(ctx, build.BuildOptions{Packages: selectors, Check: true,
		Targets: []ir.Target{ir.TargetGo, ir.TargetCpp, ir.TargetTS, ir.TargetC, ir.TargetBin}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Errors > 0 {
		for _, f := range res.Findings.List {
			if f.Severity == diag.Error {
				t.Errorf("%s %s", f.Code, f.Message)
			}
		}
		t.Fatalf("the project does not build: %d errors", res.Summary.Errors)
	}
	a, err := p.Analyze(ctx, selectors)
	if err != nil {
		t.Fatal(err)
	}
	proj, _, err := readProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	b := &binBuilt{pkgs: a.IR(), proj: proj, out: map[string][]byte{}, goos: runtime.GOOS}
	for _, o := range res.Outputs {
		b.out[resolved(proj, o.Path)] = o.Content
		if o.Target == ir.TargetBin {
			b.values = append(b.values, binOf(t, b, o))
		}
	}
	return b
}

// binOf is the value an emit bin output is the file of: its package's value named by the file.
func binOf(t *testing.T, b *binBuilt, o build.Output) binValue {
	t.Helper()
	name := strings.TrimSuffix(path.Base(o.Path), types.BinaryDataExt)
	p := b.pkg(o.Package)
	if p != nil {
		for _, v := range p.Values {
			if v.Name == name {
				return binValue{p, v, o.Content, manifestGolden(o.Path)}
			}
		}
	}
	t.Fatalf("%s: no value %s in package %s", o.Path, name, o.Package)
	return binValue{}
}

// resolved is display path d with its root, `@name/`, replaced by the root's directory under the project (WIRE.md §2.3).
func resolved(proj *project.Project, d string) string {
	rest, ok := strings.CutPrefix(d, rootMark)
	if !ok {
		return d
	}
	name, tail, _ := strings.Cut(rest, "/")
	if r, found := proj.Root(name); found {
		return path.Join(r.Path, tail)
	}
	return d
}
