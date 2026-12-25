package golden

import (
	"bytes"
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
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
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
	// cTreeRoot is deeper than any emit c climbs above the project, so each output keeps its relative path in a tree.
	cTreeRoot = "r/r/r/r/r/r/r/r"
	// cGeneralRegs is a reference row that has no double, so a data source that gives a Float by value cannot build there.
	cGeneralRegs = "-mgeneral-regs-only"
	// cInlineZeroes is the compiler whose -Os zeroes a struct with rep stos and calls nothing.
	cInlineZeroes = "gcc"
)

// cExamples are the packages of examples/ with an emit c (ADR-0030 §7.5).
var cExamples = []string{"features.binary", "features.binary.ids", "features.binary.staledep", "features.c", "features.c.zoo", "features.ids", "features.shared.core", "features.textemit", "resource.vocab", "telemetry"}

// cPool is the declaration of a package's string pool, its size captured.
var cPool = regexp.MustCompile(`(?m)^const unsigned char \w+_pool\[(\d+)\]`)

// cZeroedCall is the function a compiler calls to zero a large struct: memset, or Arm's own name for it.
var cZeroedCall = regexp.MustCompile(`memset|__aeabi_memclr`)

// cStamp is a header's declaration of a stamp object, its name captured (CS-04 rule 1).
var cStamp = regexp.MustCompile(`(?m)^extern const unsigned char (\w+_d_\w+_L[0-9a-f]{16});$`)

// cPackage is an example package with an emit c: its view as the build narrows it (ir.CopyOf), its golden C files by
// name, their directory in a tree, its driver (CT-02), the stem of its file names, the C packages it imports,
// transitively, and its cpp emit's view, the oracle's (J11).
type cPackage struct {
	view, cppView *ir.Package
	e, cpp        *ir.Emit
	files         map[string][]byte
	at, driver    string
	stem          string
	deps          []cPackage
}

var cPackagesMemo memo.Memo[[]cPackage]

// cPackages are the examples with an emit c, each paired with the C goldens its generator writes.
func cPackages(t *testing.T) []cPackage {
	t.Helper()
	cc.Find(t)
	return cPackagesMemo.Get(t, "the examples with an emit c", func() []cPackage { return readCPackages(t) })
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

// cRun compiles c's driver and sources in a new tree on row with flags, links them with link's flags and runs the program.
func (c cPackage) cRun(t *testing.T, row cc.Row, link []string, flags ...string) string {
	t.Helper()
	dir := c.tree(t, nil)
	var args []string
	for _, src := range c.linked() {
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

// cBakedPackages are the cPackages whose emit c is baked: a data one has no value of its own for a driver to dump, TestBinaryVerdicts and TestBinaryExampleProgram read its files.
func cBakedPackages(t *testing.T) []cPackage {
	t.Helper()
	return slices.DeleteFunc(slices.Clone(cPackages(t)), func(c cPackage) bool { return c.e.Mode == ir.ModeData })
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
	t.Parallel()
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
					cc.Object(t, dir, row, c.in(c.driver), cOptO2)
				})
			}
			for _, row := range cxxRows {
				t.Run(row.Name, func(t *testing.T) {
					t.Parallel()
					cc.Object(t, c.tree(t, uses), row, c.in(cHeaderUse))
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

// floatLeftOut reports, and logs, that c's .gen.c cannot be compiled on row: a data one gives a Float by value, and row
// has no double (DECISIONS 750 (5)).
func (c cPackage) floatLeftOut(t *testing.T, row cc.Row) bool {
	t.Helper()
	out := c.e.Mode == ir.ModeData && row.Optional && slices.Contains(row.Flags, cGeneralRegs) && cc.GivesFloat(c.files[c.stem+cHeaderSuffix])
	if out {
		t.Logf("%s: no double exists under %s, so %s, which gives a Float by value, cannot compile there", row.Name, cGeneralRegs, c.view.Name)
	}
	return out
}

// compileRow compiles c's source in dir on row at -O2, -Os and with CANON_C_PORTABLE_BITS, the binary runtime a data emit writes beside it, and the defines' user.
func (c cPackage) compileRow(t *testing.T, dir string, row cc.Row) {
	t.Helper()
	var sources []string
	if c.files[cBinRuntime] != nil {
		sources = append(sources, cBinRuntime)
	}
	if !c.floatLeftOut(t, row) {
		sources = append(sources, c.stem+cSourceSuffix)
	}
	for _, src := range sources {
		for _, flags := range [][]string{{cOptO2}, {cOptOs}, {cOptO2, cPortableBits}} {
			cc.Object(t, dir, row, c.in(src), flags...)
		}
	}
	if c.files[c.stem+cDefinesSuffix] != nil {
		cc.Object(t, dir, row, c.in(cDefinesUse))
	}
}

// CODEGEN.md §8a.11 CT-01, CT-02, CONFORMANCE.md §9.2: every example's C driver, built by gcc and clang over the goldens, dumps every value as binwire.DumpValue (or the C++ baked driver) does.
func TestCValues(t *testing.T) {
	t.Parallel()
	for _, c := range cBakedPackages(t) {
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
	t.Parallel()
	for _, c := range cBakedPackages(t) {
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

// cDataRules are what TestCNoAlloc holds a data package's objects to, per source: the sources whose external names it
// may leave undefined, the binary runtime's stamped names and another package's helpers and stamp objects
// (CBR-13, DECISIONS 755 (2), 778).
type cDataRules struct {
	src   string
	calls []string
}

// dataSources are the generated sources of the data package c, its own last: the binary runtime, each imported package's
// and c's.
func (c cPackage) dataSources() []cDataRules {
	runtime := c.in(cBinRuntime)
	calls := []string{runtime}
	out := []cDataRules{{src: runtime}}
	for _, p := range c.deps {
		src := p.in(p.stem + cSourceSuffix)
		calls = append(calls, src)
		out = append(out, cDataRules{src, []string{runtime}})
	}
	return append(out, cDataRules{c.in(c.stem + cSourceSuffix), calls})
}

// objectProblems are what is wrong with r's object in dir on row at opt: a data section, a relocation against data in
// its position-independent build, or an undefined symbol outside CBR-13's set.
func (r cDataRules) objectProblems(t *testing.T, dir string, row cc.Row, opt string) []string {
	t.Helper()
	defined := map[string]bool{useGOT: true}
	for _, src := range r.calls {
		for _, s := range cc.DefinedSymbols(t, cc.Object(t, dir, row, src, opt)) {
			defined[s] = true
		}
	}
	var out []string
	syms := row.Unexpected(cc.UndefinedSymbols(t, cc.Object(t, dir, row, r.src, opt)))
	if bad := slices.DeleteFunc(syms, func(s string) bool { return defined[s] }); len(bad) > 0 {
		out = append(out, fmt.Sprintf("%s: undefined %v", opt, bad))
	}
	obj := cc.Object(t, dir, row, r.src, opt, cPIC, cDataSections)
	if data := cc.DataSections(cc.Size(t, obj)); len(data) > 0 {
		out = append(out, fmt.Sprintf("%s: data sections %v", opt, data))
	}
	if relocs := cc.Relocs(t, obj); len(relocs) > 0 {
		out = append(out, fmt.Sprintf("%s: relocations into data %v", opt, relocs))
	}
	return out
}

// dataObjects checks every generated object of the data package c on row.
func (c cPackage) dataObjects(t *testing.T, row cc.Row) {
	t.Helper()
	dir := c.tree(t, nil)
	for _, r := range c.dataSources() {
		if r.src == c.in(c.stem+cSourceSuffix) && c.floatLeftOut(t, row) {
			continue
		}
		for _, opt := range []string{cOptO2, cOptOs} {
			for _, p := range r.objectProblems(t, dir, row, opt) {
				t.Errorf("%s: %s", r.src, p)
			}
		}
	}
}

// cDataPackages are the cPackages whose emit c is data.
func cDataPackages(t *testing.T) []cPackage {
	t.Helper()
	out := slices.DeleteFunc(slices.Clone(cPackages(t)), func(c cPackage) bool { return c.e.Mode != ir.ModeData })
	if len(out) == 0 {
		t.Fatal("no data package")
	}
	return out
}

// CODEGEN.md §8a.12 CBR-11, CBR-13, DECISIONS 728, 740, 778
func testCDataObjects(t *testing.T) {
	for _, c := range cDataPackages(t) {
		for _, row := range cc.ReaderRows(t) {
			t.Run(c.view.Name+" "+row.Name+" objects", func(t *testing.T) {
				t.Parallel()
				c.dataObjects(t, row)
			})
		}
	}
}

// cZeroed zeroes a whole view where the generated reader writes its members one by one (ADR-0031 §3.13).
var cZeroed = cPlant{"binary.gen.c", "features_binary_ItemView *out, const uint8_t *end) {\n",
	"features_binary_ItemView *out, const uint8_t *end) {\n    *out = (features_binary_ItemView){0};\n"}

// testCDataObjectsPlanted: the call a compiler makes of cZeroed is seen at -Os on every freestanding clang row.
func testCDataObjectsPlanted(t *testing.T) {
	c := acceptanceData(t)
	source := c.files[cZeroed.file]
	if !bytes.Contains(source, []byte(cZeroed.from)) {
		t.Fatalf("%s does not hold %q", cZeroed.file, cZeroed.from)
	}
	c.files[cZeroed.file] = bytes.Replace(source, []byte(cZeroed.from), []byte(cZeroed.to), 1)
	sources := c.dataSources()
	own := sources[len(sources)-1]
	for _, row := range cc.ReaderRows(t) {
		if row.Hosted || row.Optional || filepath.Base(row.Compiler) == cInlineZeroes {
			continue
		}
		t.Run("zeroed "+row.Name, func(t *testing.T) {
			t.Parallel()
			got := strings.Join(own.objectProblems(t, c.tree(t, nil), row, cOptOs), "; ")
			if !cZeroedCall.MatchString(got) {
				t.Errorf("%s: the zeroed view is not seen: %q", row.Name, got)
			}
		})
	}
}

// cCalls are calls no imported package's C answers: a helper none declares, and one it keeps to itself (CBR-13).
var cCalls = []struct{ name, own, imported string }{
	{"features_binary_ids_nope", "", ""},
	{"features_binary_ids_hidden", "", "__attribute__((used)) static void features_binary_ids_hidden(void) {}\n"},
}

// testCDataCallsPlanted: each of cCalls is an undefined symbol by name.
func testCDataCallsPlanted(t *testing.T) {
	row := cc.ReaderRows(t)[0]
	for _, call := range cCalls {
		t.Run("call "+call.name, func(t *testing.T) {
			t.Parallel()
			c := acceptanceData(t)
			c.files[cZeroed.file] = bytes.Replace(c.files[cZeroed.file], []byte(cZeroed.from),
				[]byte(cZeroed.from+"    extern void "+call.name+"(void);\n    "+call.name+"();\n"), 1)
			dep := c.deps[0]
			dep.files = maps.Clone(dep.files)
			dep.files[dep.stem+cSourceSuffix] = append(slices.Clone(dep.files[dep.stem+cSourceSuffix]), call.imported...)
			c.deps = []cPackage{dep}
			sources := c.dataSources()
			got := strings.Join(sources[len(sources)-1].objectProblems(t, c.tree(t, nil), row, cOptO2), "; ")
			if want := cOptO2 + ": undefined [" + call.name + "]"; got != want {
				t.Errorf("%s: %q, want %q", row.Name, got, want)
			}
		})
	}
}

// acceptanceData is the acceptance package's C, its files a copy a test may change.
func acceptanceData(t *testing.T) cPackage {
	t.Helper()
	packages := cDataPackages(t)
	c := packages[slices.IndexFunc(packages, func(c cPackage) bool { return c.view.Name == acceptancePkgs })]
	c.files = maps.Clone(c.files)
	return c
}

// CODEGEN.md §8a.11 CT-09, DECISIONS 728, 740: each driver runs to its end with allocators that abort; each data object has no data section and no relocation against data; on CS-34's rows at -O2 and -Os it leaves only the trap undefined.
func TestCNoAlloc(t *testing.T) {
	t.Parallel()
	testCDataObjects(t)
	testCDataObjectsPlanted(t)
	testCDataCallsPlanted(t)
	for _, c := range cBakedPackages(t) {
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
	got, err := cc.NoAlloc(t, dir, row, c.linked()...)
	if err != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	sameDump(t, row.Name, got, want)
	obj := cc.Object(t, dir, row, c.in(c.stem+cSourceSuffix), cOptO2, cPIC, cDataSections)
	if data := cc.DataSections(cc.Size(t, obj)); len(data) > 0 {
		t.Errorf("data sections %v", data)
	}
	if relocs := cc.Relocs(t, obj); len(relocs) > 0 {
		t.Errorf("relocations into data %v", relocs)
	}
}

// symbols checks the undefined symbols of c's data object on row (CS-34): only the trap, and the stamp objects of
// other packages its header redeclares (DECISIONS 755 (2)).
func (c cPackage) symbols(t *testing.T, row cc.Row) {
	t.Helper()
	dir := c.tree(t, nil)
	stamps := c.foreignStamps()
	for _, opt := range []string{cOptO2, cOptOs} {
		syms := cc.UndefinedSymbols(t, cc.Object(t, dir, row, c.in(c.stem+cSourceSuffix), opt))
		if bad := slices.DeleteFunc(row.Unexpected(syms), func(s string) bool { return stamps[s] }); len(bad) > 0 {
			t.Errorf("%s: undefined %v", opt, bad)
		}
	}
}

// foreignStamps are the stamp objects c's header redeclares that an imported package's header declares.
func (c cPackage) foreignStamps() map[string]bool {
	owned := map[string]bool{}
	for _, p := range c.deps {
		for _, m := range cStamp.FindAllSubmatch(p.files[p.stem+cHeaderSuffix], -1) {
			owned[string(m[1])] = true
		}
	}
	out := map[string]bool{}
	for _, m := range cStamp.FindAllSubmatch(c.files[c.stem+cHeaderSuffix], -1) {
		out[string(m[1])] = owned[string(m[1])]
	}
	return out
}
