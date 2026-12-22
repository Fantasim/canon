package golden

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The C goldens of the examples with an emit c, and how CODEGEN.md §8a.11's tests build and read them.
const (
	cRuntimeFile    = "canon_c.h"
	cSourceSuffix   = ".gen.c"
	cHeaderSuffix   = ".gen.h"
	cDefinesSuffix  = ".defines.gen.h"
	cDriverDir      = "testdata/crun"
	cHeaderUse      = "header_use.cpp"
	cDefinesUse     = "defines_use.c"
	cTemplateSuffix = ".txt"
	cCppSource      = ".cpp"
	cManifestFields = 2
	cBlockHead      = "== "
	cC99Suffix      = "-std=c99"
	cOptO2          = "-O2"
	cOptOs          = "-Os"
	cPortableBits   = "-DCANON_C_PORTABLE_BITS"
	cSanitizers     = "-fsanitize=address,undefined"
	cNoRecover      = "-fno-sanitize-recover=all"
	cLinkOut        = "-o"
	cPIC            = "-fPIC"
	cDataSections   = "-fdata-sections"
	cProgram        = "driver"
	// cLongPool is the pool size one example must pass (CODEGEN.md §8a.11 CT-07).
	cLongPool = 4096
)

// cExamples are the packages of examples/ with an emit c (ADR-0030 §7.5).
var cExamples = []string{"features.ids", "features.shared.core", "features.textemit", "resource.vocab", "telemetry"}

// cPool is the declaration of a package's string pool, its size captured.
var cPool = regexp.MustCompile(`(?m)^const unsigned char \w+_pool\[(\d+)\]`)

// cPackage is an example package with an emit c: its view as the build narrows it (ir.CopyOf), its golden C files by
// name, its driver (CT-02), the stem of its file names, and its cpp emit's view, the oracle's (J11).
type cPackage struct {
	view, cppView *ir.Package
	e, cpp        *ir.Emit
	files         map[string][]byte
	driver, stem  string
}

var cPackagesMemo memo.Memo[[]cPackage]

// cPackages are the examples with an emit c, each paired with the C goldens its generator writes.
func cPackages(t *testing.T) []cPackage {
	t.Helper()
	cc.Find(t)
	return cPackagesMemo.Get(t, "the examples with an emit c", func() []cPackage { return readCPackages(t) })
}

func readCPackages(t *testing.T) []cPackage {
	t.Helper()
	opened := openExamplesCopy(t)
	a, err := opened.p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	proj, _, err := readProject(opened.copy)
	if err != nil {
		t.Fatal(err)
	}
	goldens := cGoldens(t)
	var out []cPackage
	var names []string
	for _, p := range a.IR() {
		for _, e := range p.Emits {
			if e.Target != ir.TargetC {
				continue
			}
			c := newCPackage(t, proj, p, e, goldens)
			out, names = append(out, c), append(names, p.Name)
		}
	}
	if slices.Sort(names); !slices.Equal(names, cExamples) {
		t.Fatalf("packages with an emit c: %v, want %v", names, cExamples)
	}
	if len(goldens) != 0 {
		t.Fatalf("C goldens no emit c writes: %v", slices.Sorted(maps.Keys(goldens)))
	}
	return out
}

// newCPackage is p under its emit c, with its goldens, driver and baked cpp emit.
func newCPackage(t *testing.T, proj *project.Project, p *ir.Package, e *ir.Emit, goldens map[string]map[string][]byte) cPackage {
	t.Helper()
	c := cPackage{view: ir.CopyOf(proj, p, e), e: e, stem: p.Name[strings.LastIndex(p.Name, ".")+1:]}
	c.claim(t, goldens)
	for _, o := range p.Emits {
		if o.Target == ir.TargetCpp && o.Mode == ir.ModeBaked {
			c.cpp, c.cppView = o, ir.CopyOf(proj, p, o)
		}
	}
	return c
}

// claim takes from goldens the directory that holds what c's emit generates, byte for byte, and writes c's driver.
func (c *cPackage) claim(t *testing.T, goldens map[string]map[string][]byte) {
	t.Helper()
	files, err := cgen.Generate(c.view, c.e)
	if err != nil {
		t.Fatalf("%s: %v", c.view.Name, err)
	}
	for _, dir := range slices.Sorted(maps.Keys(goldens)) {
		golden := goldens[dir]
		if len(golden) != len(files) || slices.ContainsFunc(files, func(f ir.File) bool { return !bytes.Equal(golden[f.Path], f.Content) }) {
			continue
		}
		c.files = golden
		delete(goldens, dir)
		break
	}
	if c.files == nil {
		t.Fatalf("%s: no golden directory holds the %d files its emit c writes (run TestExamples)", c.view.Name, len(files))
	}
	if bytes.Contains(c.files[c.stem+cHeaderSuffix], []byte(cHeaderSuffix+`"`)) {
		t.Fatalf("%s: its header includes another package's, which these tests do not lay out", c.view.Name)
	}
	drv, err := cgen.DriverSource(c.view, c.e)
	if err != nil || len(drv) != 1 {
		t.Fatalf("%s: DriverSource wrote %d files: %v", c.view.Name, len(drv), err)
	}
	c.driver, c.files = drv[0].Path, maps.Clone(c.files)
	c.files[c.driver] = drv[0].Content
}

// cGoldens are the files of every examples/**/expected directory holding canon_c.h that a MANIFEST lists, by
// directory and name.
func cGoldens(t *testing.T) map[string]map[string][]byte {
	t.Helper()
	manifests, err := discoverManifests(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]map[string][]byte{}
	for _, m := range manifests {
		text, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(text)) {
			fields := strings.Fields(line)
			if len(fields) != cManifestFields {
				continue
			}
			at := filepath.Join(filepath.Dir(m), filepath.FromSlash(fields[1]))
			body, err := os.ReadFile(at)
			if err != nil {
				t.Fatal(err)
			}
			if dirs[filepath.Dir(at)] == nil {
				dirs[filepath.Dir(at)] = map[string][]byte{}
			}
			dirs[filepath.Dir(at)][path.Base(fields[1])] = body
		}
	}
	maps.DeleteFunc(dirs, func(_ string, files map[string][]byte) bool { return files[cRuntimeFile] == nil })
	return dirs
}

// tree writes c's golden files and driver, and the more sources given, into a new directory.
func (c cPackage) tree(t *testing.T, more map[string][]byte) string {
	t.Helper()
	files := maps.Clone(c.files)
	maps.Copy(files, more)
	dir := t.TempDir()
	writeFiles(t, dir, files)
	return dir
}

// cHosted are gcc's and clang's C99 rows.
func cHosted(t *testing.T) []cc.Row {
	t.Helper()
	rows := slices.DeleteFunc(cc.StandardRows(t), func(r cc.Row) bool { return !strings.HasSuffix(r.Name, cC99Suffix) })
	if len(rows) == 0 {
		t.Fatal("no C99 row")
	}
	return rows
}

// cRun compiles c's driver and source in a new tree on row with flags, links them with link's flags and runs the program.
func (c cPackage) cRun(t *testing.T, row cc.Row, link []string, flags ...string) string {
	t.Helper()
	dir := c.tree(t, nil)
	var args []string
	for _, src := range []string{c.driver, c.stem + cSourceSuffix} {
		args = append(args, cc.Object(t, dir, row, src, flags...))
	}
	prog := filepath.Join(dir, cProgram)
	if out, err := exec.Command(row.Compiler, slices.Concat(args, link, []string{cLinkOut, prog})...).CombinedOutput(); err != nil {
		t.Fatalf("%s: link: %v\n%s", row.Name, err, out)
	}
	var stderr bytes.Buffer
	run := exec.Command(prog)
	run.Stderr = &stderr
	out, err := run.Output()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s%s", row.Name, flags, err, out, stderr.String())
	}
	return string(out)
}

// want is what c's driver must print: per selected value, in declaration order, its name line and binwire.DumpValue's
// dump, or, where that is "", the C++ baked driver's (CT-01, J11).
func (c cPackage) want(t *testing.T) string {
	t.Helper()
	m, failed := ir.DataMethods(c.view)
	var oracle map[string]string
	var b strings.Builder
	for _, v := range c.view.Values {
		if c.e.Values != nil && !slices.Contains(c.e.Values, v.Name) {
			continue
		}
		name := c.view.Name + "." + v.Name
		dump := binwire.DumpValue(c.view, &v.Type, v.V, m)
		if dump == "" {
			if oracle == nil {
				oracle = c.cppDumps(t)
			}
			if dump = oracle[name]; dump == "" {
				t.Fatalf("%s: neither DumpValue nor the C++ baked driver dumps it", name)
			}
			t.Logf("%s: DumpValue is \"\", the C++ baked driver is the reference", name)
		}
		b.WriteString(cBlockHead + name + "\n" + dump + "\n")
	}
	if err := failed(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// cppDumps are the dumps the C++ baked driver of c's package prints, by value.
func (c cPackage) cppDumps(t *testing.T) map[string]string {
	t.Helper()
	if c.cpp == nil {
		t.Fatalf("%s: no baked emit cpp to serve as the oracle", c.view.Name)
	}
	files, err := cppgen.Generate(c.cppView, c.cpp)
	if err != nil {
		t.Fatal(err)
	}
	drv, err := cppgen.BakedDriverSource(c.cppView, c.cpp)
	if err != nil {
		t.Fatal(err)
	}
	tree := map[string][]byte{}
	var sources []string
	for _, f := range append(files, drv...) {
		tree[f.Path] = f.Content
		if path.Ext(f.Path) == cCppSource {
			sources = append(sources, f.Path)
		}
	}
	dir := t.TempDir()
	writeFiles(t, dir, tree)
	outs := buildAndRun(t, dir, sources)
	out := map[string]string{}
	name := ""
	for line := range strings.Lines(outs[0]) {
		line = strings.TrimSuffix(line, "\n")
		if head, ok := strings.CutPrefix(line, cBlockHead); ok {
			name = head
			continue
		}
		out[name] = line
	}
	return out
}

// sameDump fails t on the first line where got and want differ.
func sameDump(t *testing.T, what, got, want string) {
	t.Helper()
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			t.Errorf("%s: line %d is\n%s\nwant\n%s", what, i+1, g[i], w[i])
			return
		}
	}
	if len(g) != len(w) {
		t.Errorf("%s: %d lines, want %d", what, len(g), len(w))
	}
}

// CODEGEN.md §8a.11 CT-07: every example's C goldens and driver compile with -Werror on every reference and standard row (C99 to C23, freestanding Cortex-M4, big-endian with CANON_C_PORTABLE_BITS), each header from C++17 and C++20; one pool passes 4 KB.
func TestExamplesCCompile(t *testing.T) {
	pkgs := cPackages(t)
	reference, standard := cc.Rows(t), cc.StandardRows(t)
	cxxRows := cc.CXXRows(t)
	longest := 0
	for _, c := range pkgs {
		if m := cPool.FindSubmatch(c.files[c.stem+cSourceSuffix]); m != nil {
			n, err := strconv.Atoi(string(m[1]))
			if err != nil {
				t.Fatal(err)
			}
			longest = max(longest, n)
		}
		uses := c.useSources(t)
		t.Run(c.view.Name, func(t *testing.T) {
			t.Parallel()
			for _, row := range reference {
				t.Run(row.Name, func(t *testing.T) {
					t.Parallel()
					c.compileRow(t, c.tree(t, uses), row)
				})
			}
			for _, row := range standard {
				t.Run(row.Name, func(t *testing.T) {
					t.Parallel()
					dir := c.tree(t, uses)
					c.compileRow(t, dir, row)
					cc.Object(t, dir, row, c.driver, cOptO2)
				})
			}
			for _, row := range cxxRows {
				t.Run(row.Name, func(t *testing.T) {
					t.Parallel()
					cc.Object(t, c.tree(t, uses), row, cHeaderUse)
				})
			}
		})
	}
	if longest <= cLongPool {
		t.Errorf("the longest pool has %d bytes, want one past %d", longest, cLongPool)
	}
}

// useSources are the translation units that include c's header from C++ and its defines header, if any, from C.
func (c cPackage) useSources(t *testing.T) map[string][]byte {
	t.Helper()
	includes := map[string]string{cHeaderUse: c.stem + cHeaderSuffix}
	if c.files[c.stem+cDefinesSuffix] != nil {
		includes[cDefinesUse] = c.stem + cDefinesSuffix
	}
	out := map[string][]byte{}
	for _, name := range slices.Sorted(maps.Keys(includes)) {
		text, err := os.ReadFile(filepath.Join(cDriverDir, name+cTemplateSuffix))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = fmt.Appendf(nil, string(text), includes[name])
	}
	return out
}

// compileRow compiles c's source in dir on row at -O2, -Os and with CANON_C_PORTABLE_BITS, and the defines' user.
func (c cPackage) compileRow(t *testing.T, dir string, row cc.Row) {
	t.Helper()
	for _, flags := range [][]string{{cOptO2}, {cOptOs}, {cOptO2, cPortableBits}} {
		cc.Object(t, dir, row, c.stem+cSourceSuffix, flags...)
	}
	if c.files[c.stem+cDefinesSuffix] != nil {
		cc.Object(t, dir, row, cDefinesUse)
	}
}

// CODEGEN.md §8a.11 CT-01, CT-02, CONFORMANCE.md §9.2: every example's C driver, built by gcc and clang over the goldens, dumps every value as binwire.DumpValue (or the C++ baked driver) does.
func TestCValues(t *testing.T) {
	for _, c := range cPackages(t) {
		t.Run(c.view.Name, func(t *testing.T) {
			t.Parallel()
			want := c.want(t)
			for _, row := range cHosted(t) {
				sameDump(t, row.Name, c.cRun(t, row, nil, cOptO2), want)
			}
		})
	}
}

// CODEGEN.md §8a.11 CT-08: the drivers under AddressSanitizer and UndefinedBehaviorSanitizer, with and without CANON_C_PORTABLE_BITS, give the same dump.
func TestCSanitized(t *testing.T) {
	for _, c := range cPackages(t) {
		t.Run(c.view.Name, func(t *testing.T) {
			t.Parallel()
			want := c.want(t)
			for _, row := range cHosted(t) {
				for _, bits := range [][]string{nil, {cPortableBits}} {
					t.Run(row.Name+strings.Join(bits, ""), func(t *testing.T) {
						t.Parallel()
						san := []string{cSanitizers, cNoRecover}
						got := c.cRun(t, row, san, slices.Concat([]string{cOptO2}, san, bits)...)
						sameDump(t, row.Name, got, want)
					})
				}
			}
		})
	}
}

// CODEGEN.md §8a.11 CT-09, DECISIONS 728, 740: each driver runs to its end with allocators that abort; each data object has no data section and no relocation against data; on CS-34's rows at -O2 and -Os it leaves only the trap undefined.
func TestCNoAlloc(t *testing.T) {
	for _, c := range cPackages(t) {
		t.Run(c.view.Name, func(t *testing.T) {
			t.Parallel()
			want := c.want(t)
			for _, row := range cHosted(t) {
				t.Run(row.Name, func(t *testing.T) {
					t.Parallel()
					c.noAlloc(t, row, want)
				})
			}
			for _, row := range cc.Rows(t) {
				t.Run(row.Name+" symbols", func(t *testing.T) {
					t.Parallel()
					c.symbols(t, row)
				})
			}
		})
	}
}

// noAlloc links c's driver with the aborting allocators on row and reads its data object's sections and relocations.
func (c cPackage) noAlloc(t *testing.T, row cc.Row, want string) {
	t.Helper()
	dir := c.tree(t, nil)
	src := c.stem + cSourceSuffix
	got, err := cc.NoAlloc(t, dir, row, c.driver, src)
	if err != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	sameDump(t, row.Name, got, want)
	obj := cc.Object(t, dir, row, src, cOptO2, cPIC, cDataSections)
	if data := cc.DataSections(cc.Size(t, obj)); len(data) > 0 {
		t.Errorf("data sections %v", data)
	}
	if relocs := cc.Relocs(t, obj); len(relocs) > 0 {
		t.Errorf("relocations into data %v", relocs)
	}
}

// symbols checks the undefined symbols of c's data object on row (CS-34).
func (c cPackage) symbols(t *testing.T, row cc.Row) {
	t.Helper()
	dir := c.tree(t, nil)
	for _, opt := range []string{cOptO2, cOptOs} {
		if bad := row.Unexpected(cc.UndefinedSymbols(t, cc.Object(t, dir, row, c.stem+cSourceSuffix, opt))); len(bad) > 0 {
			t.Errorf("%s: undefined %v", opt, bad)
		}
	}
}
