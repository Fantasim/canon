//go:build linux

package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	gogen "github.com/fantasim/canonlang/internal/gen/go"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// subject is one value of a built project: the package that holds it, the package whose `@text` file is its JSON text and the record that file holds (ADR-0028 §10.4 Decision 7).
type subject struct {
	dir    string
	all    []*ir.Package
	data   *ir.Package
	text   *ir.Package
	value  *ir.Value
	record string
	shape  valueShape
	scan   []string // the fields C-scan reads: the bench table's scanFields, a real value's realScanFields where C reads it
}

// readers are the programs of one subject: each target's driver, and its harness over the `types` decoder and the data reader.
type readers struct {
	goDriver, goHarness string
	c                   []cRow
	cxx                 []cxxRow
	js                  string
	driverJS            string
}

// cxxRow is one C++ compiler's programs.
type cxxRow struct {
	name, driver, data, types string
}

// driverSrc are the sources of the three drivers of a data package.
type driverSrc struct {
	goSrc, cxxSrc, tsSrc []byte
	cSrc                 *cSource
}

// write writes content at rel under dir.
func write(t *testing.T, dir, rel string, content []byte) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, content, filePerm); err != nil {
		t.Fatal(err)
	}
}

// text is the embedded text file name, as a string.
func text(t *testing.T, name string) string {
	t.Helper()
	b, err := texts.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// emitOf is the first emit of package p of target and mode, nil for none.
func emitOf(p *ir.Package, target ir.Target, mode ir.Mode) *ir.Emit {
	for _, e := range p.Emits {
		if e.Target == target && e.Mode == mode {
			return e
		}
	}
	return nil
}

// need is e, or the end of the test when the package has none.
func need(t *testing.T, e *ir.Emit, p *ir.Package, what string) *ir.Emit {
	t.Helper()
	if e == nil {
		t.Fatalf("package %s has no %s", p.Name, what)
	}
	return e
}

// runIn runs name with args in dir, its environment extended by env; its failure ends the test.
func runIn(t *testing.T, dir string, env []string, name string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

// goModules writes a go.mod at the parent of each Go emit's directory of the project (its module path the parent of the emit's import path) and the go.work that uses them with the harness's modules; the workspace file's path.
func (s *subject) goModules(t *testing.T, work string, withData bool) string {
	t.Helper()
	uses := map[string]bool{filepath.Join(work, goHarnessDir): true}
	if withData {
		uses[filepath.Join(work, goDriverDir)] = true
	}
	for _, p := range s.all {
		for _, e := range p.Emits {
			if e.Target != ir.TargetGo || e.GoImport == "" {
				continue
			}
			root := filepath.Dir(filepath.Join(s.dir, filepath.FromSlash(e.Dir)))
			if !uses[root] {
				uses[root] = true
				write(t, root, goModName, []byte(fmt.Sprintf(goModFmt, path.Dir(e.GoImport))))
			}
		}
	}
	content := goWorkHead
	for _, u := range slices.Sorted(maps.Keys(uses)) {
		content += fmt.Sprintf(goUseFmt, u)
	}
	write(t, work, goWorkFile, []byte(content))
	return filepath.Join(work, goWorkFile)
}

// replaced is the harness text with its @NAME@ tokens replaced.
func replaced(text string, pairs ...string) string {
	return strings.NewReplacer(pairs...).Replace(text)
}

// buildGo builds the Go harness, and the driver when drv is set, in work.
func (s *subject) buildGo(t *testing.T, work string, drv []byte) (driver, harness string) {
	t.Helper()
	typesE := need(t, emitOf(s.text, ir.TargetGo, ir.ModeTypes), s.text, "go types emit")
	write(t, work, goHarnessDir+"/"+goModName, []byte(fmt.Sprintf(goModFmt, goHarnessModule)))
	write(t, work, goHarnessDir+"/main.go", []byte(replaced(text(t, textGoHarness), tokTypesImport, typesE.GoImport, tokRecord, ir.UpperCamel(s.record))))
	if drv != nil {
		dataE := need(t, emitOf(s.data, ir.TargetGo, ir.ModeData), s.data, "go data emit")
		write(t, work, goDriverDir+"/"+goModName, []byte(fmt.Sprintf(goModFmt, goDriverModule)))
		write(t, work, goDriverDir+"/main.go", drv)
		open := ir.PlanGoNames(s.data, dataE).OpenName(s.value)
		pairs := append([]string{tokDataImport, dataE.GoImport, tokOpen, open}, s.shape.goTokens()...)
		write(t, work, goHarnessDir+"/data.go", []byte(replaced(text(t, textGoHarnessData), pairs...)))
	}
	env := append(slices.Clone(goEnv), goWorkEnv+s.goModules(t, work, drv != nil))
	harness = filepath.Join(work, goHarnessExe)
	runIn(t, filepath.Join(work, goHarnessDir), env, goTool, goBuild, goOutFlag, harness, ".")
	if drv != nil {
		driver = filepath.Join(work, goDriverExe)
		runIn(t, filepath.Join(work, goDriverDir), env, goTool, goBuild, goOutFlag, driver, ".")
	}
	return driver, harness
}

// cxxJob is one C++ program: the compiler, the directory the objects are written to, the program's path and the directories its headers are in.
type cxxJob struct {
	cxx, work, exe string
	includes       []string
}

// object is the object file of source compiled by cxx at -O2 into work, made once: a source already compiled is reused.
func object(t *testing.T, j cxxJob, source string) string {
	t.Helper()
	obj := filepath.Join(j.work, fmt.Sprintf(objectFmt, strings.NewReplacer("/", "_").Replace(source), j.cxx))
	if _, err := os.Stat(obj); err == nil {
		return obj
	}
	args := []string{cxxO2, cxxStd}
	for _, inc := range j.includes {
		args = append(args, cxxInclude, inc)
	}
	runIn(t, j.work, nil, j.cxx, append(args, "-c", source, "-o", obj)...)
	return obj
}

// linkCxx links the program of the sources compiled by cxx into exe, each source looking for headers in includes.
func linkCxx(t *testing.T, j cxxJob, sources ...string) {
	t.Helper()
	_ = config.Compilers()
	var objs []string
	for _, src := range sources {
		objs = append(objs, object(t, j, src))
	}
	runIn(t, j.work, nil, j.cxx, append(objs, "-o", j.exe)...)
}

// headerOf is the name of the generated header of cpp emit e of package p: its package's last segment and ".gen.h".
func headerOf(p *ir.Package) string {
	segs := strings.Split(p.Name, ".")
	return segs[len(segs)-1] + cxxHeaderExt
}

// emitPkg is an emit and the package that owns it.
type emitPkg struct {
	p *ir.Package
	e *ir.Emit
}

// closure is emit e of p and the same-mode emits of target of every package p imports, directly or not, each once.
func (s *subject) closure(p *ir.Package, e *ir.Emit) []emitPkg {
	out := []emitPkg{{p, e}}
	for _, ref := range p.Imports {
		i := slices.IndexFunc(s.all, func(q *ir.Package) bool { return q.Name == ref.Name })
		ie := copyUnder(ref.Emits, e)
		if i < 0 || ie == nil {
			continue
		}
		for _, x := range s.closure(s.all[i], ie) {
			if !slices.ContainsFunc(out, func(o emitPkg) bool { return o.e == x.e }) {
				out = append(out, x)
			}
		}
	}
	return out
}

// copyUnder is the emit of e's target among copies that sits the deepest under the same root as e: the copy an emit of e's directory imports.
func copyUnder(copies []*ir.Emit, e *ir.Emit) *ir.Emit {
	var best *ir.Emit
	depth := -1
	for _, c := range copies {
		if c.Target != e.Target {
			continue
		}
		n := 0
		for n < len(c.Dir) && n < len(e.Dir) && c.Dir[n] == e.Dir[n] {
			n++
		}
		if n > depth {
			best, depth = c, n
		}
	}
	return best
}

// cxxSources are the generated sources of emit e of p and of the same-mode emits of the packages it imports, and the directories their headers are in.
func (s *subject) cxxSources(p *ir.Package, e *ir.Emit) (sources, includes []string) {
	for _, x := range s.closure(p, e) {
		dir := filepath.Join(s.dir, filepath.FromSlash(x.e.Dir))
		sources = append(sources, filepath.Join(dir, strings.TrimSuffix(headerOf(x.p), ".h")+".cpp"))
		includes = append(includes, dir, filepath.Dir(dir))
	}
	return sources, includes
}

// buildCxx builds, for each compiler of cxxCompilers on PATH, the driver, the data harness and the types harness; drv is the driver's source, nil without a data emit.
func (s *subject) buildCxx(t *testing.T, work string, drv []byte) []cxxRow {
	t.Helper()
	typesE := need(t, emitOf(s.text, ir.TargetCpp, ir.ModeTypes), s.text, "cpp types emit")
	typesSrc, typesInc := s.cxxSources(s.text, typesE)
	typesMain := filepath.Join(work, cxxTypesMain)
	write(t, work, cxxTypesMain, []byte(replaced(text(t, textCxxTypes), tokTypesHeader, headerOf(s.text), tokTypesClass, typesE.Namespace+"::"+ir.UpperCamel(s.record),
		tokSlack, cxxSlackOf(s.text, typesE, s.record), tokSlackFns, text(t, textCxxSlack))))
	var dataSrc, dataInc []string
	dataMain, driverMain := filepath.Join(work, cxxDataMain), filepath.Join(work, cxxDriverFile)
	if drv != nil {
		dataE := need(t, emitOf(s.data, ir.TargetCpp, ir.ModeData), s.data, "cpp data emit")
		dataSrc, dataInc = s.cxxSources(s.data, dataE)
		pairs := append([]string{tokDataHeader, headerOf(s.data), tokScan, s.cxxScanOf(dataE)}, s.shape.cxxTokens(cxxOpenOf(s.data, dataE, s.value))...)
		write(t, work, cxxDataMain, []byte(replaced(text(t, textCxxData), pairs...)))
		write(t, work, cxxDriverFile, drv)
	}
	var rows []cxxRow
	for _, cxx := range cxxCompilers {
		if _, err := exec.LookPath(cxx); err != nil {
			t.Fatalf("%s is required by the bench: %v", cxx, err)
		}
		row := cxxRow{name: cxx, types: filepath.Join(work, cxx+"-types")}
		linkCxx(t, cxxJob{cxx, work, row.types, append(slices.Clone(typesInc), work)}, append(slices.Clone(typesSrc), typesMain)...)
		if drv != nil {
			row.driver, row.data = filepath.Join(work, cxx+"-driver"), filepath.Join(work, cxx+"-data")
			linkCxx(t, cxxJob{cxx, work, row.driver, append(slices.Clone(dataInc), work)}, append(slices.Clone(dataSrc), driverMain)...)
			linkCxx(t, cxxJob{cxx, work, row.data, append(slices.Clone(dataInc), work)}, append(slices.Clone(dataSrc), dataMain)...)
		}
		rows = append(rows, row)
	}
	return rows
}

// tsCopy copies the TypeScript of emit e of p, and of the packages it imports, into work at the paths they have in the project, so that their relative imports hold; the path of e's file.
func (s *subject) tsCopy(t *testing.T, work string, p *ir.Package, e *ir.Emit) string {
	t.Helper()
	for _, x := range s.closure(p, e) {
		rel := path.Join(x.e.Dir, x.e.FileName)
		body, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		write(t, work, tsCopyDir+"/"+rel, body)
	}
	return path.Join(e.Dir, e.FileName)
}

// buildTS compiles the generated TypeScript and its driver and writes the harness beside the compiled files; the compiled directory.
func (s *subject) buildTS(t *testing.T, work string, drv []byte) (js, driverJS string) {
	t.Helper()
	tc := tsc.Find(t)
	typesE := need(t, emitOf(s.text, ir.TargetTS, ir.ModeTypes), s.text, "ts types emit")
	typesRel := s.tsCopy(t, work, s.text, typesE)
	files := []string{filepath.Join(work, tsCopyDir, filepath.FromSlash(typesRel))}
	dataRel, open := "", ""
	if drv != nil {
		dataE := need(t, emitOf(s.data, ir.TargetTS, ir.ModeData), s.data, "ts data emit")
		dataRel = s.tsCopy(t, work, s.data, dataE)
		stem := strings.TrimSuffix(dataRel, path.Ext(dataRel))
		write(t, work, tsCopyDir+"/"+stem+driverSuffix+".ts", drv)
		files = append(files, filepath.Join(work, tsCopyDir, filepath.FromSlash(dataRel)), filepath.Join(work, tsCopyDir, filepath.FromSlash(stem+driverSuffix+".ts")))
		open = "open" + ir.UpperCamel(ir.TSEffective(s.value.TS, s.value.Name))
		driverJS = filepath.Join(work, tsOutDir, filepath.FromSlash(stem+driverSuffix+".js"))
	}
	js = filepath.Join(work, tsOutDir)
	args := append([]string{tc.Compilers[0].Script, tscOutDir, js, tscRootDir, filepath.Join(work, tsCopyDir)}, tsc.Args(tc.Typings, files...)...)
	if res, err := exec.Command(tc.Node, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", tc.Compilers[0].Name, err, res)
	}
	write(t, js, tsPackageFile, []byte(tsPackageText))
	pairs := append([]string{tokOpen, open, tokDataJS, strings.TrimSuffix(dataRel, path.Ext(dataRel)) + ".js",
		tokTypesJS, strings.TrimSuffix(typesRel, path.Ext(typesRel)) + ".js", tokRecord, ir.UpperCamel(s.record)}, s.shape.tsTokens()...)
	harness := replaced(text(t, textTSHarness), pairs...)
	write(t, js, tsHarnessFile, []byte(harness))
	return js, driverJS
}

// driversOf are the sources of the drivers of p's data emits.
func driversOf(t *testing.T, p *ir.Package) driverSrc {
	t.Helper()
	files := func(f []ir.File, err error) []byte {
		if err != nil || len(f) != 1 {
			t.Fatalf("a driver: %d files, %v", len(f), err)
		}
		return f[0].Content
	}
	return driverSrc{
		goSrc:  files(gogen.DriverSource(p, need(t, emitOf(p, ir.TargetGo, ir.ModeData), p, "go data emit"))),
		cxxSrc: files(cppgen.DriverSource(p, need(t, emitOf(p, ir.TargetCpp, ir.ModeData), p, "cpp data emit"))),
		tsSrc:  files(tsgen.DriverSource(p, need(t, emitOf(p, ir.TargetTS, ir.ModeData), p, "ts data emit"))),
		cSrc:   cDriverOf(t, p),
	}
}

// buildReaders builds every program of the subject in work; src are its drivers (the zero value: a project with no data emit, which has no driver).
func (s *subject) buildReaders(t *testing.T, work string, src driverSrc) readers {
	t.Helper()
	var r readers
	r.goDriver, r.goHarness = s.buildGo(t, work, src.goSrc)
	r.cxx = s.buildCxx(t, work, src.cxxSrc)
	r.js, r.driverJS = s.buildTS(t, work, src.tsSrc)
	r.c = s.buildC(t, work, src.cSrc)
	return r
}

// light is p without its values' contents and its `@text` values, which keep the evaluated project in memory: its names and emits are all a subject reads.
func light(p *ir.Package) *ir.Package {
	q := *p
	q.Values = make([]*ir.Value, len(p.Values))
	for i, v := range p.Values {
		c := *v
		c.V = nil
		q.Values[i] = &c
	}
	q.TextFns = nil
	return &q
}

// subjectOf is value name of package pkg of the project built in dir, whose JSON text the types decoders of record of
// package text read (the value's own package for a record value of its own type); its shape is taken before the
// packages are made light.
func subjectOf(t *testing.T, dir string, all []*ir.Package, v realValue) *subject {
	t.Helper()
	s := &subject{dir: dir, record: v.record}
	for _, p := range all {
		q := light(p)
		s.all = append(s.all, q)
		if p.Name == v.textPkg {
			s.text = q
		}
		if p.Name != v.pkg {
			continue
		}
		s.data = q
		i := slices.IndexFunc(p.Values, func(x *ir.Value) bool { return x.Name == v.name })
		if i < 0 {
			t.Fatalf("package %s has no value %s", v.pkg, v.name)
		}
		s.value = q.Values[i]
		s.shape = shapeOf(p.Values[i])
	}
	if s.data == nil || s.text == nil {
		t.Fatalf("the project lacks package %s or %s", v.pkg, v.textPkg)
	}
	return s
}
