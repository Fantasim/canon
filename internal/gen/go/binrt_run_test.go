package gogen_test

import (
	"encoding/hex"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/diag/catalog"
)

// The driver module: the rt package as a data emit writes it and testdata/binrt/drv, which reads files through it.
const (
	driverSrc     = "testdata/binrt/drv"
	driverPkg     = "drv"
	driverExe     = "drv.exe"
	rtGoPath      = "rt/rt.go"
	rtBinPath     = "rt/bin.go"
	errorsSpec    = "../../../spec/ERRORS.md"
	planSpec      = "../../../spec/IMPLEMENTATION-PLAN.md"
	siteArg       = "site"
	noValueName   = "noValue"
	fieldSep      = " "
	lineSep       = "\n"
	tabSep        = "\t"
	caseMode      = "case"
	bigMode       = "big"
	fileMode      = "file"
	tplMode       = "tpl"
	pastMaxFile   = 1<<30 + 8
	sparseName    = "sparse.cbin"
	missingName   = "missing.cbin"
	validName     = "valid.cbin"
	maxReadAlloc  = 1 << 20
	openPrefix    = "cannot open "
	readPrefix    = "cannot read "
	defaultReader = "rtv.mix"
)

// binNightly runs TestBinReadFileLength, which makes a sparse file of 2^30 + 8 bytes (ADR-0028 §7 test 21).
var binNightly = flag.Bool("gobinrt.nightly", false, "run TestBinReadFileLength: a sparse file of 2^30 + 8 bytes read through rt.ReadBinFile")

// driverValues are the values the driver holds a reader of, `<package>.<value>`.
var driverValues = []string{
	"rtv.mix", "rtv.node", "rtv.look", "rtv.items", "rtv.few", "rtv.shades", "rtv.steps", "rtv.tbl",
	"vec.cells", "coded.badges", "coded.streams",
}

// buildDriver writes rt/rt.go and rt/bin.go from their embedded texts and the driver into a module, which it
// formats, vets and builds; it is the driver's path.
func buildDriver(t *testing.T) string {
	t.Helper()
	files := map[string][]byte{rtGoPath: readText(t, runtimeText), rtBinPath: readText(t, binRuntimeText)}
	entries, err := os.ReadDir(driverSrc)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		files[driverPkg+"/"+e.Name()] = readText(t, filepath.Join(driverSrc, e.Name()))
	}
	dir := writeModule(t, files, "", "", nil)
	if out := run(t, dir, exec.Command("gofmt", "-s", "-l", ".")); len(out) > 0 {
		t.Errorf("gofmt -s would change:\n%s", out)
	}
	run(t, dir, exec.Command("go", "vet", "./..."))
	exe := filepath.Join(dir, driverExe)
	run(t, dir, exec.Command("go", "build", "-o", exe, "./"+driverPkg))
	return exe
}

func readText(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// drive runs the driver on lines, after the site-holding E8154 templates, and is its output, one line per case.
func drive(t *testing.T, exe string, lines []string) []string {
	t.Helper()
	var in strings.Builder
	for _, v := range diag.E8154.Def().Variants {
		if slices.ContainsFunc(v.Args, func(a diag.Arg) bool { return a.Name == siteArg }) {
			in.WriteString(tplMode + fieldSep + v.Name + fieldSep + v.Template + lineSep)
		}
	}
	for _, l := range lines {
		in.WriteString(l + lineSep)
	}
	cmd := exec.Command(exe)
	cmd.Stdin = strings.NewReader(in.String())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("driver: %v", err)
	}
	got := strings.Split(strings.TrimSuffix(string(out), lineSep), lineSep)
	if len(got) != len(lines) {
		t.Fatalf("driver: %d verdicts for %d cases", len(got), len(lines))
	}
	return got
}

// caseLine is the driver's line opening file as value name.
func caseLine(name string, bv binValue, file []byte) string {
	return strings.Join([]string{caseMode, name, bv.v.Schema, hex.EncodeToString(file)}, fieldSep)
}

// runtimeVariants are the E8154 variants rt/bin.go holds (ERRORS.md §1.6): every one whose arguments hold no site, but noValue and the five TypeScript-only variants §1.6 names.
func runtimeVariants(t *testing.T) []string {
	t.Helper()
	cat, err := catalog.Parse(readText(t, errorsSpec), readText(t, planSpec))
	if err != nil || len(cat.BinTSOnly) == 0 {
		t.Fatalf("ERRORS.md §1.6 names no TypeScript-only variants: %v", err)
	}
	var out []string
	for _, v := range diag.E8154.Def().Variants {
		site := slices.ContainsFunc(v.Args, func(a diag.Arg) bool { return a.Name == siteArg })
		if !site && v.Name != noValueName && !slices.Contains(cat.BinTSOnly, v.Name) {
			out = append(out, v.Name)
		}
	}
	return out
}

// BINARY.md §6.1-§6.3 (BIN-24, BIN-26), §6.5, ERRORS.md §1.6: rt/bin.go, compiled in a module and driven as a generated reader drives it, gives binwire.Verdict's verdict on each directed case, byte for byte: every E8154 variant whose arguments hold no site, and the ties of BINARY.md §6's order; the cases reach every such variant.
func TestBinRuntimeVerdicts(t *testing.T) {
	values := binValues(t)
	cases := binCases(t, values)
	lines := make([]string, len(cases))
	for i, c := range cases {
		lines[i] = caseLine(c.value, values[c.value], c.file)
	}
	got := drive(t, buildDriver(t), lines)
	reached := map[string]bool{}
	for i, c := range cases {
		want, variant := values[c.value].verdict(t, c.file)
		reached[variant] = true
		if got[i] != want {
			t.Errorf("%s (%s):\n got %s\nwant %s", c.name, c.value, got[i], want)
		}
		if c.variant != variant {
			t.Errorf("%s: binwire's verdict is %q, the case means %q", c.name, variant, c.variant)
		}
	}
	for _, v := range runtimeVariants(t) {
		if !reached[v] {
			t.Errorf("no case reaches %s", v)
		}
	}
}

// BINARY.md §6 (BIN-24), §6.5: resealed and stale random mutants of every value the driver reads get binwire.Verdict's verdict from rt/bin.go, byte for byte, accepted or refused.
func TestBinRuntimeMutants(t *testing.T) {
	values := binValues(t)
	var lines, wants, names []string
	for _, name := range driverValues {
		bv := values[name]
		for i, m := range mutants(bv.file, name) {
			want, _ := bv.verdict(t, m)
			lines, wants = append(lines, caseLine(name, bv, m)), append(wants, want)
			names = append(names, name+mutantSep+itoa(i))
		}
	}
	got := drive(t, buildDriver(t), lines)
	for i := range lines {
		if got[i] != wants[i] {
			t.Errorf("%s:\n got %s\nwant %s", names[i], got[i], wants[i])
		}
	}
}

// BINARY.md §6.1 step 1, CODEGEN.md §5.9: OpenBin given more than 2^30 bytes refuses `length` before reading any; a file ReadBinFile cannot open is `cannot open <path>`, one it cannot read `cannot read <path>`; a valid file is read whole and opens.
func TestBinRuntimeReadFile(t *testing.T) {
	values := binValues(t)
	bv := values[defaultReader]
	dir := t.TempDir()
	valid := filepath.Join(dir, validName)
	if err := os.WriteFile(valid, bv.file, filePerm); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, missingName)
	lines := []string{
		strings.Join([]string{bigMode, defaultReader, bv.v.Schema, itoa(pastMaxFile)}, fieldSep),
		strings.Join([]string{fileMode, defaultReader, bv.v.Schema, missing}, fieldSep),
		strings.Join([]string{fileMode, defaultReader, bv.v.Schema, dir}, fieldSep),
		strings.Join([]string{fileMode, defaultReader, bv.v.Schema, valid}, fieldSep),
	}
	wants := []string{diag.E8154.TextLength(binLabel, pastMaxFile), openPrefix + missing, readPrefix + dir, okVerdict}
	got := drive(t, buildDriver(t), lines)
	for i, want := range wants {
		if text, _, _ := strings.Cut(got[i], tabSep); text != want {
			t.Errorf("%s:\n got %s\nwant %s", lines[i], text, want)
		}
	}
}

// BINARY.md §6.1 step 1 (adjudication R16), nightly: rt.ReadBinFile refuses a sparse file of 2^30 + 8 bytes whose first bytes are no magic with `length` naming its size, before reading any of it: the call allocates far less than 2^30 bytes.
func TestBinReadFileLength(t *testing.T) {
	if !*binNightly {
		t.Skip("nightly only: -gobinrt.nightly makes a sparse file of 2^30 + 8 bytes")
	}
	bv := binValues(t)[defaultReader]
	path := filepath.Join(t.TempDir(), sparseName)
	if err := os.WriteFile(path, []byte(sparseName), filePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, pastMaxFile); err != nil {
		t.Fatal(err)
	}
	got := drive(t, buildDriver(t), []string{strings.Join([]string{fileMode, defaultReader, bv.v.Schema, path}, fieldSep)})
	text, alloc, _ := strings.Cut(got[0], tabSep)
	if want := diag.E8154.TextLength(path, pastMaxFile); text != want {
		t.Errorf("got %s\nwant %s", text, want)
	}
	if n, err := parseUint(alloc); err != nil || n > maxReadAlloc {
		t.Errorf("ReadBinFile allocated %s bytes, want at most %d", alloc, maxReadAlloc)
	}
}
