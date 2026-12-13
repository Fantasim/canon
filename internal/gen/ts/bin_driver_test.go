package tsgen_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	driverMutants   = 64
	driverJSSuffix  = "_bindriver.js"
	driverWalk      = "walk"
	driverAlloc     = "alloc"
	driverReported  = 3
	driverCut       = 300
	driverModuleSfx = "_data"
	lineBreak       = "\n"
)

// driverSubject is a built driver: the data emit of a package it reads, the held set of its copy, and the good file of each value the emit selects (ADR-0028 §9.6).
type driverSubject struct {
	tc    tsc.Toolchain
	cwd   string
	js    string
	p     *ir.Package
	e     *ir.Emit
	held  binwire.Held
	files map[string][]byte
}

// driverFile is a file the driver reads and the value it is a file of.
type driverFile struct {
	name  string
	v     *ir.Value
	bytes []byte
}

// values are the values of s's package its emit selects and that have a good file, in package order.
func (s *driverSubject) values() []*ir.Value {
	var out []*ir.Value
	for _, v := range s.p.Values {
		if _, ok := s.files[v.Name]; ok && (len(s.e.Values) == 0 || slices.Contains(s.e.Values, v.Name)) {
			out = append(out, v)
		}
	}
	return out
}

// corpus is the files of every value of s: its good file, the directed hostile set, and driverMutants mutants (ADR-0028 §9.6 Decision 2).
func (s *driverSubject) corpus(t *testing.T) []driverFile {
	t.Helper()
	var out []driverFile
	for _, v := range s.values() {
		file := s.files[v.Name]
		out = append(out, driverFile{v.Name + ".good", v, file})
		cases, err := bindiff.Hostile(file, s.p, v, nil)
		if err != nil && !errors.Is(err, bindiff.ErrNotGood) {
			t.Fatalf("%s: %v", v.Name, err)
		}
		for _, c := range cases {
			out = append(out, driverFile{v.Name + "." + c.Name, v, c.File})
		}
		for i, m := range bindiff.Mutants(file, driverMutants) {
			out = append(out, driverFile{fmt.Sprintf("%s.mutant%d", v.Name, i), v, m.File})
		}
	}
	return out
}

// write writes each file under a temporary directory and returns the files the line protocol can carry, the driver's requests for them and the reference's verdicts in TypeScript mode, with the driver's held set (ADR-0028 §9.6 Decision 2); a refusal whose text holds a line break (a mutated key) is no `ERR` line (bindiff.Parse), so its file is left out.
func (s *driverSubject) write(t *testing.T, files []driverFile) (kept []driverFile, reqs []bindiff.Request, want []bindiff.Result) {
	t.Helper()
	dir := t.TempDir()
	skipped := 0
	defer func() {
		if skipped > 0 {
			t.Logf("%s: %d of %d files left out: their refusal holds a line break", s.p.Name, skipped, len(files))
		}
	}()
	for _, f := range files {
		r, err := bindiff.Reference(s.p, f.v, f.bytes, binwire.TypeScript, s.held)
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		if strings.Contains(r.Err, lineBreak) {
			skipped++
			continue
		}
		r.Path = filepath.Join(dir, strconv.Itoa(len(kept))+types.BinaryDataExt)
		if err := os.WriteFile(r.Path, f.bytes, 0o644); err != nil {
			t.Fatal(err)
		}
		kept, reqs, want = append(kept, f), append(reqs, bindiff.Request{Value: f.v.Name, Path: r.Path}), append(want, r)
	}
	return kept, reqs, want
}

// command is node running the driver in mode (the verdict dump when empty), with the node flags given.
func (s *driverSubject) command(mode string, flags ...string) *exec.Cmd {
	args := append(flags, s.js)
	if mode != "" {
		args = append(args, mode)
	}
	cmd := exec.Command(s.tc.Node, args...)
	cmd.Dir = s.cwd
	return cmd
}

// drive runs the driver on reqs, its blocks parsed.
func (s *driverSubject) drive(reqs []bindiff.Request) ([]bindiff.Result, error) {
	return bindiff.Run(s.command(""), reqs)
}

// disagreements are the files on which the driver's verdict differs from the reference's.
func disagreements(t *testing.T, got, want []bindiff.Result) []bindiff.Disagreement {
	t.Helper()
	bad, err := bindiff.Compare(got, want)
	if err != nil {
		t.Fatal(err)
	}
	return bad
}

// driverGap is a file on which the generated reader, not the driver, disagrees with binwire.Verdict: the driver prints what the reader gives, so it stays listed until its own unit fixes the reader, and the test fails once the reader agrees.
type driverGap struct{ pkg, file, why string }

// driverGaps are the files a reader refuses or accepts against binwire.Verdict, found by this test.
var driverGaps = []driverGap{
	{"fix", "peers.noEntry.set", "binRef returns a coded leaf's read before binSelfRef: a ref into the file's own value whose chain ends at a coded table is never checked for noEntry (BINARY.md §6.3)"},
}

// report fails t for the files of bad, the first few with both texts, but for those driverGaps lists, which it logs; a listed file the driver and binwire now agree on fails it too.
func (s *driverSubject) report(t *testing.T, files []driverFile, bad []bindiff.Disagreement) {
	t.Helper()
	seen := map[string]bool{}
	shown, unexpected := 0, 0
	for _, d := range bad {
		at, _ := strconv.Atoi(strings.TrimSuffix(filepath.Base(d.Path), types.BinaryDataExt))
		gap := slices.IndexFunc(driverGaps, func(g driverGap) bool { return g.pkg == s.p.Name && g.file == files[at].name })
		if gap >= 0 {
			seen[files[at].name] = true
			t.Logf("known reader gap, %s: %s\n driver: %.*s\n binwire: %.*s", s.p.Name, driverGaps[gap].why, driverCut, d.Got, driverCut, d.Want)
			continue
		}
		unexpected++
		if shown < driverReported {
			shown++
			t.Errorf("%s: %s\n driver: %.*s\n binwire: %.*s", s.p.Name, files[at].name, driverCut, d.Got, driverCut, d.Want)
		}
	}
	if unexpected > 0 {
		t.Errorf("%s: %d of %d files differ", s.p.Name, unexpected, len(files))
	}
	for _, g := range driverGaps {
		if g.pkg == s.p.Name && !seen[g.file] && slices.ContainsFunc(files, func(f driverFile) bool { return f.name == g.file }) {
			t.Errorf("%s: %s agrees with binwire now: remove it from driverGaps", g.pkg, g.file)
		}
	}
}

// check runs the driver over s's corpus and compares each verdict with binwire.Verdict's in TypeScript mode, byte for byte; it is the files and the files that differ.
func (s *driverSubject) check(t *testing.T) (files []driverFile, bad []bindiff.Disagreement) {
	t.Helper()
	files, reqs, want := s.write(t, s.corpus(t))
	got, err := s.drive(reqs)
	if err != nil {
		t.Fatalf("%s: %v", s.p.Name, err)
	}
	return files, disagreements(t, got, want)
}

// checkAll checks each subject, reports its disagreements and returns the files driven; a subject with no value to drive is a test that proves nothing.
func checkAll(t *testing.T, subs []*driverSubject) int {
	t.Helper()
	count := 0
	for _, s := range subs {
		files, bad := s.check(t)
		s.report(t, files, bad)
		if len(files) == 0 {
			t.Errorf("%s: %s holds no value a data emit selects and a file is written for", s.p.Name, s.e.FileName)
		}
		count += len(files)
	}
	t.Logf("%d files driven over %d drivers", count, len(subs))
	return count
}

// driverPlan is a data emit to build a driver for: the package as the emit's copy sees it, the package of the project, the packages it imports from, the emit, and the good file of each value.
type driverPlan struct {
	cp    *ir.Package
	p     *ir.Package
	pkgs  []*ir.Package
	e     *ir.Emit
	files map[string][]byte
	plant driverPlant
}

// driverPlant is a fault planted in the generated driver's text: old replaced by new, once; the zero value plants none.
type driverPlant struct{ old, new string }

// driverSource writes the driver of plan beside its module, rooted at dir, and returns its path and its compiled script's name.
func driverSource(t *testing.T, dir string, plan driverPlan) (ts, js string) {
	t.Helper()
	files, err := tsgen.DriverSource(plan.cp, plan.e)
	if err != nil {
		t.Fatalf("%s: %v", plan.p.Name, err)
	}
	ts = filepath.Join(dir, filepath.FromSlash(plan.e.Dir), files[0].Path)
	content := files[0].Content
	if plan.plant.old != "" {
		if n := bytes.Count(content, []byte(plan.plant.old)); n != 1 {
			t.Fatalf("the driver holds %q %d times, want once", plan.plant.old, n)
		}
		content = bytes.Replace(content, []byte(plan.plant.old), []byte(plan.plant.new), 1)
	}
	writeFile(t, ts, content)
	return ts, jsName(ts)
}

// subjectsOf builds the driver of each plan's emit, written beside the modules already under src, and compiles them all once; extra are the other files to compile.
func subjectsOf(t *testing.T, tc tsc.Toolchain, src string, plans []driverPlan, extra ...string) []*driverSubject {
	t.Helper()
	var subs []*driverSubject
	sources := slices.Clone(extra)
	for _, plan := range plans {
		ts, js := driverSource(t, src, plan)
		sources = append(sources, ts)
		subs = append(subs, &driverSubject{tc: tc, js: js, p: plan.p, e: plan.e, files: plan.files, held: bindiff.HeldOf(plan.pkgs, plan.p, plan.e)})
	}
	out := compile(t, tc, src, sources...)
	for i, s := range subs {
		rel, err := filepath.Rel(src, filepath.Join(src, filepath.FromSlash(plans[i].e.Dir), s.js))
		if err != nil {
			t.Fatal(err)
		}
		s.cwd, s.js = out, filepath.Join(out, rel)
	}
	return subs
}

// dirSubjects builds, from the project in dir, a driver for each package that has a value a data emit can select: its module and its driver, the good file of each value files(p) gives (BINARY.md §11).
func dirSubjects(t *testing.T, tc tsc.Toolchain, dir string, files func(p *ir.Package) map[string][]byte, plant ...driverPlant) []*driverSubject {
	t.Helper()
	src := t.TempDir()
	pkgs := binAnalyze(t, dir)
	var plans []driverPlan
	var modules []string
	for _, p := range pkgs {
		var names []string
		for _, v := range binSelectable(p) {
			names = append(names, v.Name)
		}
		if len(names) == 0 {
			continue
		}
		e := &ir.Emit{Target: ir.TargetTS, Mode: ir.ModeData, Dir: ".", FileName: strings.ReplaceAll(p.Name, ".", "_") + driverModuleSfx + binTSExt, Values: names}
		module, err := tsgen.Generate(p, e)
		if err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		writeFile(t, filepath.Join(src, e.FileName), module[0].Content)
		modules = append(modules, filepath.Join(src, e.FileName))
		plans = append(plans, driverPlan{cp: p, p: p, pkgs: pkgs, e: e, files: files(p), plant: plantOf(plant)})
	}
	return subjectsOf(t, tc, src, plans, modules...)
}

// plantOf is the one fault given, or none.
func plantOf(plant []driverPlant) driverPlant {
	if len(plant) == 0 {
		return driverPlant{}
	}
	return plant[0]
}

// genFiles are the binary data files gen/bin writes for the emit bin of p, by value.
func genFiles(t *testing.T, p *ir.Package) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, e := range p.Emits {
		if e.Target != ir.TargetBin {
			continue
		}
		written, err := bingen.Generate(p, e)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range written {
			out[strings.TrimSuffix(filepath.Base(f.Path), types.BinaryDataExt)] = f.Content
		}
	}
	return out
}

// TestBinDriverVectors is ADR-0028 §9.6 Decision 1 and 2 over BINARY.md §11's vectors: the driver of each package's module, built from DriverSource, prints for each vector file a data emit can select, for its directed hostile set and for 64 mutants of it, the text binwire.Verdict gives in TypeScript mode (adjudication R24), byte for byte.
func TestBinDriverVectors(t *testing.T) {
	tc := tsc.Find(t)
	read := vectorFiles(t)
	count := checkAll(t, dirSubjects(t, tc, binVectorsDir, read))
	if count < binVectorsSelected*driverMutants {
		t.Fatalf("%d files read, want at least %d", count, binVectorsSelected*driverMutants)
	}
}

// vectorFiles reads, in place, the vector file of each value of a package of the vectors a data emit can select.
func vectorFiles(t *testing.T) func(p *ir.Package) map[string][]byte {
	return func(p *ir.Package) map[string][]byte {
		out := map[string][]byte{}
		for _, v := range binSelectable(p) {
			file, err := os.ReadFile(filepath.Join(binVectorsDir, p.Name+"."+v.Name+types.BinaryDataExt))
			if err != nil {
				t.Fatal(err)
			}
			out[v.Name] = file
		}
		return out
	}
}
