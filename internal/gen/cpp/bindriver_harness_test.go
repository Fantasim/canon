package cppgen_test

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/types"
)

// bdMutants is how many seeded mutants of each good file a driver test reads (ADR-0028 §9.6).
const bdMutants = 64

// bdSanitize are the flags the sanitized build uses (ADR-0028 §9.6).
var bdSanitize = []string{"-fsanitize=address,undefined", "-fno-sanitize-recover=all", "-fno-omit-frame-pointer"}

// bdPlant changes a file of the built project before it is compiled: name is the file's path under the emit's directory (the driver's included), text its text.
type bdPlant func(name, text string) string

// bdBuilt is a project built once, whatever test asks first: the build is in memory, so the first test's end removes nothing it needs.
type bdBuilt struct {
	once sync.Once
	b    *brProject
}

// bdProjects keeps each project's build by name.
var bdProjectCache sync.Map

// bdProjectOf builds pr's sources in data mode, once per process.
func bdProjectOf(t *testing.T, pr bdProject) *brProject {
	t.Helper()
	v, _ := bdProjectCache.LoadOrStore(pr.name, &bdBuilt{})
	c := v.(*bdBuilt)
	c.once.Do(func() {
		if pr.sources != nil {
			c.b = brSources(t, pr.sources)
			return
		}
		edit := pr.edit
		if edit == nil {
			edit = func(_ string, s []byte) []byte { return s }
		}
		c.b = brBuildWarn(t, pr.src, brData, edit, pr.warn)
	})
	if c.b == nil {
		t.Fatalf("project %s did not build (the first test to need it says why)", pr.name)
	}
	return c.b
}

// bdBuildOpts are how a driver is built: the extra flags, a fault planted in its files, libc++ too, one compiler only.
type bdBuildOpts struct {
	mode   []string
	plant  bdPlant
	libcxx bool
	one    bool
}

// bdBinary is a driver built with each compiler, once per project and flags.
type bdBinary struct {
	once sync.Once
	bins map[string]string
	dir  string
	err  error
}

// bdBinaryCache keeps the unplanted builds by project and flags.
var bdBinaryCache sync.Map

// bdCompilers are the compilers a project's driver is built with: g++ and clang++ with libstdc++, and clang++ with libc++ for the projects that ask.
func bdCompilers(t *testing.T, libcxx bool) (compilers []string, include string) {
	t.Helper()
	all, include := cxx.Toolchain(t)
	for _, cc := range all {
		if libcxx || !strings.Contains(filepath.Base(cc), "libcxx") {
			compilers = append(compilers, cc)
		}
	}
	return compilers, include
}

// bdBinaries is the driver of pr built with the flags mode: shared by every test that builds it unplanted.
func bdBinaries(t *testing.T, pr bdProject, mode []string) (map[string]string, string) {
	t.Helper()
	b := bdProjectOf(t, pr)
	v, _ := bdBinaryCache.LoadOrStore(pr.name+"|"+strings.Join(mode, " "), &bdBinary{})
	c := v.(*bdBinary)
	c.once.Do(func() {
		c.bins, c.dir, c.err = bdCompile(t, b, pr, bdBuildOpts{mode: mode, libcxx: pr.libcxx && mode == nil, one: mode != nil || pr.one})
	})
	if c.err != nil {
		t.Fatal(c.err)
	}
	return c.bins, c.dir
}

// bdDriverOf is the driver DriverSource writes for p's cpp emit and its path under the emit's directory.
func bdDriverOf(p *ir.Package) (name, text string, err error) {
	files, err := cppgen.DriverSource(p, cppEmit(p))
	if err != nil || len(files) != 1 {
		return "", "", fmt.Errorf("DriverSource wrote %d files: %v", len(files), err)
	}
	return files[0].Path, string(files[0].Content), nil
}

// bdCompile writes b's C++ with pkg's driver under a directory that lives until the process ends, plant applied to each file, and builds one binary per compiler with the extra flags mode.
func bdCompile(t *testing.T, b *brProject, pr bdProject, o bdBuildOpts) (bins map[string]string, dir string, err error) {
	t.Helper()
	name, text, err := bdDriverOf(bdPackage(t, b, pr.pkg))
	if err != nil {
		return nil, "", err
	}
	files := maps.Clone(b.cpp)
	header := ""
	for _, k := range slices.Sorted(maps.Keys(files)) {
		if path.Base(k) == lastSegment(pr.pkg)+".gen.h" {
			header = path.Dir(k)
		}
	}
	files[path.Join(header, name)] = []byte(text)
	return bdBuildFiles(t, files, o)
}

// bdBuildFiles writes files (plant applied to each) in a directory that lives until the process ends and links every .cpp of it with each compiler.
func bdBuildFiles(t *testing.T, files map[string][]byte, o bdBuildOpts) (bins map[string]string, dir string, err error) {
	t.Helper()
	if dir, err = os.MkdirTemp(objectDir, "bd-"); err != nil {
		return nil, "", err
	}
	var sources []string
	for _, k := range slices.Sorted(maps.Keys(files)) {
		text := files[k]
		if o.plant != nil {
			text = []byte(o.plant(k, string(text)))
		}
		writeBytes(t, filepath.Join(dir, filepath.FromSlash(k)), text)
		if strings.HasSuffix(k, ".cpp") {
			sources = append(sources, k)
		}
	}
	compilers, include := bdCompilers(t, o.libcxx)
	if o.one {
		compilers = compilers[:1]
	}
	bins = map[string]string{}
	errs := make([]error, len(compilers))
	var wg sync.WaitGroup
	for i, cc := range compilers {
		bin := filepath.Join(dir, exe(filepath.Base(cc)))
		bins[filepath.Base(cc)] = bin
		wg.Go(func() {
			errs[i] = bdLink(build{cc: cc, include: include, bin: bin, dir: dir, mode: o.mode, sources: sources})
		})
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil {
			return nil, "", fmt.Errorf("%s: %w", filepath.Base(compilers[i]), e)
		}
	}
	return bins, dir, nil
}

// lastSegment is the last segment of a package name.
func lastSegment(name string) string { return name[strings.LastIndex(name, ".")+1:] }

// bdPackage is the package named name of b.
func bdPackage(t *testing.T, b *brProject, name string) *ir.Package {
	t.Helper()
	for _, p := range b.pkgs {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no package %s", name)
	return nil
}

// bdLink compiles and links build b without running it.
func bdLink(b build) error {
	objs := make([]string, len(b.sources))
	errs := make([]error, len(b.sources))
	var wg sync.WaitGroup
	for i, s := range b.sources {
		wg.Go(func() { objs[i], errs[i] = objectOf(b.cc, b.include, b.mode, b.dir, s) })
	}
	wg.Wait()
	if err := joinErrs(errs); err != nil {
		return err
	}
	link := append(append(append([]string(nil), cxx.Flags...), b.mode...), "-o", b.bin)
	if out, err := compile(b.cc, append(link, objs...), b.dir); err != nil {
		return fmt.Errorf("link: %w\n%s", err, out)
	}
	return nil
}

// bdFile is one file a driver reads: the value it is read as and its bytes, with the verdict binwire.Verdict gives it.
type bdFile struct {
	name  string
	value string
	data  []byte
	want  bindiff.Result
}

// bdInputs writes files in a new directory under dir and returns their `<value> <path>` requests.
func bdInputs(t *testing.T, dir string, files []bdFile) []bindiff.Request {
	t.Helper()
	in, err := os.MkdirTemp(dir, "in-")
	if err != nil {
		t.Fatal(err)
	}
	var reqs []bindiff.Request
	for i, f := range files {
		p := filepath.Join(in, fmt.Sprintf("%05d%s", i, binExt))
		writeBytes(t, p, f.data)
		reqs = append(reqs, bindiff.Request{Value: f.value, Path: p})
	}
	return reqs
}

// bdRun runs each compiler's binary on files and parses its blocks, through bindiff.Run; the results by compiler.
func bdRun(t *testing.T, bins map[string]string, dir string, files []bdFile) map[string][]bindiff.Result {
	t.Helper()
	reqs := bdInputs(t, dir, files)
	out := map[string][]bindiff.Result{}
	for _, cc := range slices.Sorted(maps.Keys(bins)) {
		res, err := bindiff.Run(exec.Command(bins[cc]), reqs)
		if err != nil {
			t.Fatalf("%s: %v", cc, err)
		}
		out[cc] = res
	}
	return out
}

// bdOutcome is what a driver run did: its stdout, its stderr and its exit status.
type bdOutcome struct {
	out, err string
	status   int
}

// bdExec runs each compiler's binary with the argument mode over files and returns what each did; the files' requests are written first.
func bdExec(t *testing.T, bins map[string]string, dir string, files []bdFile, mode ...string) map[string]bdOutcome {
	t.Helper()
	var in strings.Builder
	for _, r := range bdInputs(t, dir, files) {
		in.WriteString(r.Value + " " + r.Path + "\n")
	}
	return bdExecText(t, bins, in.String(), mode...)
}

// bdExecText is bdExec over the stdin text in.
func bdExecText(t *testing.T, bins map[string]string, in string, mode ...string) map[string]bdOutcome {
	t.Helper()
	out := map[string]bdOutcome{}
	for _, cc := range slices.Sorted(maps.Keys(bins)) {
		cmd := exec.Command(bins[cc], mode...)
		cmd.Stdin = strings.NewReader(in)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		o := bdOutcome{}
		if err := cmd.Run(); err != nil {
			ee, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("%s: %v", cc, err)
			}
			o.status = ee.ExitCode()
		}
		o.out, o.err = stdout.String(), stderr.String()
		out[cc] = o
	}
	return out
}

// bdLabelValue is the value whose name labels v's refusals: a record value of an own record is opened by the record's Open, the first value's, so its label is that value's (CODEGEN.md §5.9).
func bdLabelValue(p *ir.Package, v *ir.Value) *ir.Value {
	if v.Type.Kind != types.Record {
		return v
	}
	for _, w := range p.Values {
		if w.Type.Kind == types.Record && w.Type.Named == v.Type.Named && !w.Reload {
			return w
		}
	}
	return v
}

// bdWant is binwire.Verdict's verdict, dump included, on f as value v of p read with held.
func bdWant(t *testing.T, p *ir.Package, v *ir.Value, f []byte, held binwire.Held) bindiff.Result {
	t.Helper()
	r, err := bindiff.Reference(p, bdLabelValue(p, v), f, binwire.Strict, held)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// bdGood is the good file of each of values, with binwire's verdict.
func bdGood(t *testing.T, b *brProject, pkg string, values []string) []bdFile {
	t.Helper()
	p := bdPackage(t, b, pkg)
	var out []bdFile
	for _, name := range values {
		_, v := b.value(t, pkg, name)
		out = append(out, bdFile{name + ": good", name, b.bins[name], bdWant(t, p, v, b.bins[name], brHeld(b.pkgs, p, nil))})
	}
	return out
}

// bdFiles are, for each value of package pkg, its good file, its directed hostile files (strict mode) and mutants mutants, each with binwire's verdict given the reader's held set (bindiff.HeldOf), not the case's own: a C++ data reader holds no table of its own package, so a key no held table has is accepted.
func bdFiles(t *testing.T, b *brProject, pkg string, values []string, mutants int) []bdFile {
	t.Helper()
	p := bdPackage(t, b, pkg)
	held := brHeld(b.pkgs, p, nil)
	var out []bdFile
	for _, good := range bdGood(t, b, pkg, values) {
		name := good.value
		_, v := b.value(t, pkg, name)
		out = append(out, good)
		cases, err := bindiff.Hostile(good.data, p, bdLabelValue(p, v), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if c.Mode == binwire.Strict {
				out = append(out, bdFile{name + ": " + c.Name, name, c.File, bdWant(t, p, v, c.File, held)})
			}
		}
		for i, m := range bindiff.Mutants(good.data, mutants) {
			out = append(out, bdFile{fmt.Sprintf("%s: mutant %d %v", name, i, m.Ops), name, m.File, bdWant(t, p, v, m.File, held)})
		}
	}
	return out
}

// bdNoEntry reports a C++-only refusal (BINARY.md §6): a `noEntry` where binwire accepts.
func bdNoEntry(got, want bindiff.Result) bool {
	return !got.OK && want.OK && strings.Contains(got.Err, getterNoEntry)
}

// bdCompare fails each file whose verdict in any compiler differs from binwire's in full text, offsets and dump included. A C++-only noEntry (BINARY.md §6) is no disagreement for the files named in exempt, and only for them: each must be refused so by every compiler, and no other file may be. A file whose binwire text holds a backslash, a line feed or a carriage return is left out (the driver escapes them, bindiff's side does not yet). It returns how many files binwire accepted and refused.
func bdCompare(t *testing.T, got map[string][]bindiff.Result, files []bdFile, exempt ...string) (accepted, refused int) {
	t.Helper()
	skipped := 0
	for _, cc := range slices.Sorted(maps.Keys(got)) {
		var noEntry []string
		for i, r := range got[cc] {
			switch {
			case strings.ContainsAny(files[i].want.Err, "\\\n\r"):
				skipped++
			case bdNoEntry(r, files[i].want):
				noEntry = append(noEntry, files[i].name)
			case !bindiff.Agree(r, files[i].want):
				t.Errorf("%s: %s:\nC++:\n%s\nbinwire:\n%s", cc, files[i].name, clip(r.Text()), clip(files[i].want.Text()))
			}
		}
		if !slices.Equal(slices.Sorted(slices.Values(noEntry)), slices.Sorted(slices.Values(exempt))) {
			t.Errorf("%s: noEntry refusals of %q, want exactly %q", cc, noEntry, exempt)
		}
	}
	if skipped > 0 {
		t.Logf("%d verdicts left out: binwire's text holds a backslash, a line feed or a carriage return, which the driver escapes (bindiff's side does not yet)", skipped)
	}
	for _, f := range files {
		if f.want.OK {
			accepted++
		} else {
			refused++
		}
	}
	return accepted, refused
}

// clip is the head of a verdict text, for a failure message.
func clip(s string) string {
	const most = 600
	if len(s) > most {
		return s[:most] + "..."
	}
	return s
}
