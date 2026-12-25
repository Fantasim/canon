package golden

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The hand-written program over the generated C of examples/features/binary (ADR-0031 §9.2 EX-CBIN).
const (
	useDir     = "testdata/cbinuse"
	useProgram = "read_binary.c"
	useFiles   = "load_file.c"
	useHeader  = "load.h"
	useChecks  = "checks.txt"
	useROM     = "rom.c"
	useOut     = "features/binary/expected/binary/out"
	useGOT     = "_GLOBAL_OFFSET_TABLE_" // the linker's own, which a position-independent object may name
	useDamaged = "damaged"
	useStale   = "stale"
	useOpen    = "fopen"
	useNoRoom  = "FAILED: items: the scratch fits\n"
	// useCleanExit is useRun's error for status 1 with nothing on the standard error.
	useCleanExit = "exit status 1\n"
	// usePortable names the clang build that reads the bits by shifts.
	usePortable = " portable bits"
	useInclude  = "-I"
	useNoStack  = "-fno-stack-protector"
	useDumpHead = "== features."
	// useTitle is the sword's title in items.cbin: one letter of it changed fails only its chunk's checksum.
	useTitle     = "Sword"
	useTitleAt   = 2
	useTitleBit  = 1
	useOldField  = "  /// Shown name.\n  name: String\n}\n\n/// Every level."
	useNewField  = "  /// Shown name.\n  name: String\n  /// Added since the reader was built.\n  note: String?\n}\n\n/// Every level."
	useBytesLine = 16
)

// useGeneratedName is a symbol of the generated readers or of the binary runtime, which one of their objects defines.
var useGeneratedName = regexp.MustCompile(`^(features_binary|canon_bin)_`)

// useGenerated are the directories of the generated C the program includes and links, under useOut.
var useGenerated = []string{"c/binary", "c/ids", "staledep/c"}

// useValues are the values the program reads: package, value and the directory of its golden file under useOut.
var useValues = []struct{ pkg, value, dir string }{
	{acceptancePkgs, "big", "data"}, {acceptancePkgs, "capped", "data"}, {acceptancePkgs, "levels", "data"},
	{acceptancePkgs, "items", "data"}, {acceptancePkgs, "scalars", "data"}, {acceptancePkgs, "tree", "data"},
	{staledepPkg, "specs", "staledep"}, {staledepPkg, "rows", "staledep"},
}

// useSources are the sources one build of the program links: its own two, then the generated ones.
var useSources = []string{useProgram, useFiles, "out/c/binary/binary.gen.c", "out/c/ids/ids.gen.c",
	"out/staledep/c/staledep.gen.c", "out/c/binary/canon_c_bin.c"}

// useTree is the generated C, the program and its loader, each at its path, with a change to one of them where given.
func useTree(t *testing.T, plant cPlant) string {
	t.Helper()
	files := map[string][]byte{}
	for _, dir := range useGenerated {
		from := filepath.Join(examplesDir, filepath.FromSlash(useOut), filepath.FromSlash(dir))
		names, err := os.ReadDir(from)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			files[path.Join("out", dir, n.Name())] = readFile(t, filepath.Join(from, n.Name()))
		}
	}
	for _, name := range []string{useProgram, useFiles, useHeader} {
		files[name] = readFile(t, filepath.Join(useDir, name))
	}
	if plant.file != "" {
		if !bytes.Contains(files[plant.file], []byte(plant.from)) {
			t.Fatalf("%s does not hold %q", plant.file, plant.from)
		}
		files[plant.file] = bytes.Replace(files[plant.file], []byte(plant.from), []byte(plant.to), 1)
	}
	dir := workDir(t, "cbinuse")
	writeFiles(t, dir, files)
	return dir
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// useData are the files the program loads, by name: the goldens, items with one letter of a title changed, and levels
// built from a shape the reader was not built from.
func useData(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, v := range useValues {
		out[v.value] = readFile(t, filepath.Join(examplesDir, filepath.FromSlash(useOut), v.dir, v.value+".cbin"))
	}
	damaged := bytes.Clone(out["items"])
	at := bytes.Index(damaged, []byte(useTitle))
	if at < 0 {
		t.Fatalf("items.cbin does not hold %q", useTitle)
	}
	damaged[at+useTitleAt] ^= useTitleBit
	out[useDamaged] = damaged
	out[useStale] = staleLevels(t)
	return out
}

// staleLevels is levels.cbin of the acceptance package with a field added to its record: another schema.
func staleLevels(t *testing.T) []byte {
	t.Helper()
	o := openExamplesCopy(t, func(t *testing.T, proj string) {
		name := filepath.Join(proj, filepath.FromSlash("features/binary/binary.canon"))
		src := string(readFile(t, name))
		if !strings.Contains(src, useOldField) {
			t.Fatalf("%s no longer declares Level as the test widens it", name)
		}
		writeFiles(t, proj, map[string][]byte{"features/binary/binary.canon": []byte(strings.Replace(src, useOldField, useNewField, 1))})
	})
	b := buildBinary(t, o.p, o.copy, []string{acceptancePkgs})
	bv, ok := b.valueOf(acceptancePkgs, "levels")
	if !ok {
		t.Fatal("no file of levels")
	}
	return bv.file
}

// romSource holds every file of data as a constant array behind load() (ADR-0031 D5).
func romSource(data map[string][]byte) []byte {
	var b strings.Builder
	b.WriteString("#include \"canon_c.h\"\n#include \"load.h\"\n")
	names := slices.Sorted(maps.Keys(data))
	for _, name := range names {
		fmt.Fprintf(&b, "\nstatic const uint8_t %s_cbin[] = {", name)
		for i, c := range data[name] {
			if i%useBytesLine == 0 {
				b.WriteString("\n   ")
			}
			fmt.Fprintf(&b, " 0x%02x,", c)
		}
		b.WriteString("\n};\n")
	}
	b.WriteString("\nconst uint8_t *load(const char *name, size_t *len) {\n    const canon_str want = canon_str_of(name);\n")
	for _, name := range names {
		fmt.Fprintf(&b, "    if (canon_str_eq(want, canon_str_of(%[1]q))) {\n        *len = sizeof %[1]s_cbin;\n        return %[1]s_cbin;\n    }\n", name)
	}
	b.WriteString("    return NULL;\n}\n")
	return []byte(b.String())
}

// useBuild compiles sources in dir on row with flags and links them into the program.
func useBuild(t *testing.T, dir string, row cc.Row, sources []string, flags ...string) (string, []string) {
	t.Helper()
	flags = append(slices.Clone(flags), useInclude, ".", useInclude, "out/c/binary", useInclude, "out/staledep/c")
	var objs []string
	for _, src := range sources {
		objs = append(objs, cc.Object(t, dir, row, filepath.FromSlash(src), flags...))
	}
	prog := filepath.Join(dir, cProgram)
	link := slices.Concat(objs, flags, []string{cLinkOut, prog})
	cmd := exec.Command(row.Compiler, link...)
	cmd.Dir = dir
	if out, err := cxx.Compile(cmd); err != nil || len(out) != 0 {
		t.Fatalf("%s: link: %v\n%s", row.Name, err, out)
	}
	return prog, objs
}

// useRun is what the program prints, run in a directory holding files.
func useRun(t *testing.T, prog string, files map[string][]byte) (string, error) {
	t.Helper()
	dir := workDir(t, "cbinrun")
	named := map[string][]byte{}
	for name, body := range files {
		named[name+".cbin"] = body
	}
	writeFiles(t, dir, named)
	ctx, cancel := context.WithTimeout(context.Background(), cxx.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		err = fmt.Errorf("%w\n%s", err, stderr.String())
	}
	return string(out), err
}

// useReport is the program's output in two parts: its checks, and each value's dump by name.
func useReport(out string) (string, map[string]string) {
	at := strings.Index(out, useDumpHead)
	if at < 0 {
		return out, nil
	}
	dumps := map[string]string{}
	name := ""
	for line := range strings.Lines(out[at:]) {
		if head, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), cBlockHead); ok {
			name = head
			continue
		}
		dumps[name] += strings.TrimSuffix(line, "\n")
	}
	return out[:at], dumps
}

// useBuilds are cBuilds and clang under both sanitizers reading bits by shifts (ADR-0031 §5.4, CS-31).
func useBuilds(t *testing.T) []cBuild {
	t.Helper()
	builds := cBuilds(t)
	clang := cHosted(t)[1]
	return append(builds, cBuild{filepath.Base(clang.Compiler) + sanitizedTag + usePortable, clang, []string{cOptO2, cSanitizers, cNoRecover, cPortableBits}, true})
}

// useUnread is what a C data emit of the program's packages carries and useValues does not read, or the reverse.
func useUnread(t *testing.T) []string {
	t.Helper()
	b := acceptance(t)
	read := map[string]bool{}
	for _, v := range useValues {
		read[v.pkg+"."+v.value] = true
	}
	var out []string
	for _, pkg := range []string{acceptancePkgs, staledepPkg} {
		p := b.pkg(pkg)
		e := dataEmit(p, ir.TargetC)
		for _, v := range p.Values {
			name := pkg + "." + v.Name
			if e.Values != nil && !slices.Contains(e.Values, v.Name) {
				continue
			}
			if !read[name] {
				out = append(out, name+" is not read")
			}
			delete(read, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(read)) {
		out = append(out, name+" is not carried")
	}
	return out
}

// useLinked is the program linked against the constant arrays of rom instead of files.
func useLinked(t *testing.T, plant cPlant, cb cBuild, rom []byte) (string, []string, []string) {
	t.Helper()
	dir := useTree(t, plant)
	writeFiles(t, dir, map[string][]byte{useROM: rom})
	sources := slices.Replace(slices.Clone(useSources), 1, 2, useROM)
	prog, objs := useBuild(t, dir, cb.row, sources, cb.flags...)
	return prog, sources, objs
}

// useWant are binwire's dumps of the values' golden files, by name: the program prints in that form so the test can
// compare every row with them, the program itself holding no expected value.
func useWant(t *testing.T) map[string]string {
	t.Helper()
	b := acceptance(t)
	out := map[string]string{}
	for _, v := range useValues {
		p := b.pkg(v.pkg)
		i := slices.IndexFunc(p.Values, func(x *ir.Value) bool { return x.Name == v.value })
		m, failed := ir.DataMethods(p)
		out[v.pkg+"."+v.value] = binwire.DumpValue(p, &p.Values[i].Type, p.Values[i].V, m)
		if err := failed(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// useRefusal is binwire's text of file read as value, with the label <value>.cbin: the text the program must render.
func useRefusal(t *testing.T, value string, file []byte) string {
	t.Helper()
	b := acceptance(t)
	p := b.pkg(acceptancePkgs)
	i := slices.IndexFunc(p.Values, func(x *ir.Value) bool { return x.Name == value })
	held := bindiff.HeldOf(b.pkgs, p, dataEmit(p, ir.TargetC))
	_, err := binwire.Verdict(p, p.Values[i], file, binwire.Reader{Mode: binwire.Strict, Held: held})
	var r *binwire.RefusalError
	if !errors.As(err, &r) {
		t.Fatalf("binwire does not refuse the %s file: %v", value, err)
	}
	return "refused: " + r.Text(value+".cbin")
}

// useCompare is what is wrong with a run of the program, "" for nothing: its status, its checks against the golden and
// every dump against binwire's.
func useCompare(out string, runErr error, checks string, want map[string]string) string {
	got, dumps := useReport(out)
	var bad []string
	if runErr != nil {
		bad = append(bad, "status: "+runErr.Error())
	}
	if got != checks {
		bad = append(bad, "checks:\n"+got)
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if diff := dumpDiff(dumps[name], want[name]); diff != "" {
			bad = append(bad, name+": "+diff)
		}
	}
	return strings.Join(bad, "\n")
}

// CODEGEN.md §8a.12 CBR-01, CBR-02, CBR-04, CBR-05, CBR-08, CBR-09, CBR-11, CBS-01, CBS-02, CBS-06, CBS-07, CBS-08, D5
func TestBinaryExampleProgram(t *testing.T) {
	t.Parallel()
	if !readsC(runtime.GOOS) {
		t.Skipf(cLeftOut, runtime.GOOS)
	}
	if unread := useUnread(t); len(unread) != 0 {
		t.Errorf("useValues: %v", unread)
	}
	builds := useBuilds(t)
	data, want := useData(t), useWant(t)
	checks := checksGolden(t, builds[0], data)
	for _, text := range []string{useRefusal(t, "items", data[useDamaged]), useRefusal(t, "levels", data[useStale])} {
		if !strings.Contains(checks, text+"\n") {
			t.Errorf("the checks do not hold binwire's text %q:\n%s", text, checks)
		}
	}
	rom := romSource(data)
	for _, cb := range builds {
		t.Run(cb.name, func(t *testing.T) {
			t.Parallel()
			prog, _ := useBuild(t, useTree(t, cPlant{}), cb.row, useSources, cb.flags...)
			files, err := useRun(t, prog, data)
			if bad := useCompare(files, err, checks, want); bad != "" {
				t.Error(bad)
			}
			prog, linked, objs := useLinked(t, cPlant{}, cb, rom)
			out, err := useRun(t, prog, nil)
			if err != nil || out != files {
				t.Errorf("linked into the program, it prints otherwise: %v\n%s", err, dumpDiff(out, files))
			}
			if !cb.sanitized {
				useObjects(t, cb.row, linked, objs)
			}
		})
	}
}

// useObjects checks the program's objects (CBR-11, CBR-13): none names an allocator, the readers' and the arrays' have
// no writable data, and a reader calls nothing but the trap and the other generated objects.
func useObjects(t *testing.T, row cc.Row, sources, objs []string) {
	t.Helper()
	for i, obj := range objs {
		syms := cc.UndefinedSymbols(t, obj)
		for _, s := range syms {
			// The program's own stdio is the loader's: load_file.c opens its files.
			if slices.Contains(cc.Allocators, s) && (sources[i] != useFiles || s != useOpen) {
				t.Errorf("%s: %s names %s", row.Name, sources[i], s)
			}
		}
		if sources[i] == useProgram {
			continue
		}
		if data := cc.DataSections(cc.Size(t, obj)); len(data) > 0 {
			t.Errorf("%s: %s has writable data %v", row.Name, sources[i], data)
		}
		for _, s := range row.Unexpected(syms) {
			if s != useGOT && !useGeneratedName.MatchString(s) {
				t.Errorf("%s: %s leaves %s undefined", row.Name, sources[i], s)
			}
		}
	}
}

// checksGolden is testdata/cbinuse/checks.txt, written by -update from the first build's run.
func checksGolden(t *testing.T, cb cBuild, data map[string][]byte) string {
	t.Helper()
	if *update {
		prog, _ := useBuild(t, useTree(t, cPlant{}), cb.row, useSources, cb.flags...)
		out, err := useRun(t, prog, data)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		got, _ := useReport(out)
		compareOrUpdate(t, filepath.Join(useDir, useChecks), []byte(got))
	}
	return string(readFile(t, filepath.Join(useDir, useChecks)))
}

// usePlants are a wrong reader or program that TestBinaryExampleProgram's comparison must catch: each a text of the
// tree changed once, and a part of what the comparison then says.
var usePlants = []struct {
	what  string
	plant cPlant
	says  string
}{
	{"a wrong Find", cPlant{"out/c/binary/canon_c_bin.c", "    *row = at;\n", "    *row = at == 0u ? 0u : at - 1u;\n"}, "Find gives the row At gives"},
	{"a cursor that skips an element", cPlant{"out/c/binary/binary.gen.c",
		"features_binary_d_fill_features_binary_Node(b, &p, &(*out), end, words, left);\n    cur->p_ = p;\n    ++cur->i_;",
		"features_binary_d_fill_features_binary_Node(b, &p, &(*out), end, words, left);\n    cur->p_ = p;\n    cur->i_ += 2u;"}, "features.binary.tree: line 1"},
	{"a dump line changed", cPlant{useProgram, "put_int(r->small);", "put_int(r->small + 1);"}, "features.binary.big: line 1"},
	{"a refusal accepted", cPlant{"out/c/binary/canon_c_bin.c", "!= canon_bin_le32(entry + 4)) {", "!= canon_bin_le32(entry + 4) && size == 0u) {"}, "a file with a changed byte is refused"},
}

// ADR-0031 §9.2 EX-CBIN: each wrong reader or program of usePlants is caught, by the status, the checks or a dump.
func TestBinaryExampleProgramPlanted(t *testing.T) {
	t.Parallel()
	if !readsC(runtime.GOOS) {
		t.Skipf(cLeftOut, runtime.GOOS)
	}
	cb := cBuilds(t)[0]
	data, want := useData(t), useWant(t)
	checks := string(readFile(t, filepath.Join(useDir, useChecks)))
	for _, c := range usePlants {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			prog, _ := useBuild(t, useTree(t, c.plant), cb.row, useSources, cb.flags...)
			out, err := useRun(t, prog, data)
			if bad := useCompare(out, err, checks, want); !strings.Contains(bad, c.says) {
				t.Errorf("%s is not seen by %q:\n%s", c.what, c.says, bad)
			}
		})
	}
}

// useShort makes the program's scratch array one word long: items needs two.
var useShort = cPlant{useProgram, "#define SCRATCH_WORDS 4096u", "#define SCRATCH_WORDS 1u"}

// CODEGEN.md §8a.12 CBR-08
func TestBinaryExampleProgramShortScratch(t *testing.T) {
	t.Parallel()
	if !readsC(runtime.GOOS) {
		t.Skipf(cLeftOut, runtime.GOOS)
	}
	data := useData(t)
	rom := romSource(data)
	for _, cb := range useBuilds(t) {
		if !cb.sanitized {
			continue
		}
		t.Run(cb.name, func(t *testing.T) {
			t.Parallel()
			files, _ := useBuild(t, useTree(t, useShort), cb.row, useSources, cb.flags...)
			linked, _, _ := useLinked(t, useShort, cb, rom)
			for _, prog := range []string{files, linked} {
				out, err := useRun(t, prog, data)
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 || err.Error() != useCleanExit || !strings.HasSuffix(out, useNoRoom) {
					t.Errorf("not a clean refusal: %v\n%s", err, out)
				}
			}
		})
	}
}
