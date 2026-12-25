package cgen_test

import (
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// readerProgram links the driver source name, the readers of the packages below and the runtime, compiled by the first hosted row with flags, and returns the program and the directory it is in.
func readerProgram(t *testing.T, name string, flags []string, more map[string][]byte, packages ...string) (prog, dir string) {
	t.Helper()
	files := maps.Clone(dataProject(t).c)
	maps.Copy(files, more)
	files["main.c"] = []byte(driver(t, name))
	sources := []string{"main.c", dataNames[0] + "/" + binRuntime + "c", "far/far.gen.c", "own/own.gen.c"}
	for _, p := range packages {
		sources = append(sources, p+"/"+p+".gen.c")
	}
	dir = t.TempDir()
	return cProgram{dir, flags, files, sources}.linked(t), dir
}

// dataPaths writes the data files of values into dir and gives their paths.
func dataPaths(t *testing.T, dir string, values ...string) []string {
	t.Helper()
	out := make([]string, 0, len(values))
	for _, v := range values {
		writeInto(t, dir, map[string][]byte{v + binExt: dataProject(t).bins[v]})
		out = append(out, filepath.Join(dir, v+binExt))
	}
	return out
}

// CODEGEN.md §8a.12 CBR-04, §8a.3 CS-10, §8a.8 CS-34, DECISIONS 781 (1) (ADR-0031 §9.2 TestCBinTraps): a row past the last one traps At, Read, Key, Retired and GetId; an id of no member traps Get, one that is a member's modulo its code's width too, and an enum value or an id of that kind every helper that takes one; every accessor of a refused container but Len and the finds traps; a find of a key or an id no row has gives false and the handle 0.
func TestCBinTraps(t *testing.T) {
	t.Parallel()
	prog, dir := trapProgram(t, "data_traps.c", "forms", "mixed", "refs")
	out, err := exec.Command(prog, dataPaths(t, dir, "refs.nodes", "refs.posts", "refs.peers", "refs.chain", "refs.dens", "mixed.bytes", "mixed.wides", "mixed.shorts", "mixed.helds", "mixed.signeds", "forms.tiers")...).CombinedOutput()
	if want := "57 trapped, 31 right\n"; err != nil || string(out) != want {
		t.Errorf("%v\n%s\nwant %s", err, out, want)
	}
}

// trapProgram is the reader program name over packages, whose traps call its own data_trap.
func trapProgram(t *testing.T, name string, packages ...string) (prog, dir string) {
	t.Helper()
	flags := slices.Concat(sanitized, []string{"-include", "trap.h", "-DCANON_C_TRAP()=data_trap()"})
	return readerProgram(t, name, flags, map[string][]byte{"trap.h": []byte("void data_trap(void) __attribute__((noreturn));\n")}, packages...)
}

// CODEGEN.md §8a.12 CBR-04, §8a.6 CS-14 (ADR-0031 §4.3): At, ReadAt, KeyAt, ValueAt, ReadValueAt, At<Branch>, a table field's Key and Retired trap past the last element, and each accessor of a handle, a cursor, a cell or a recursive value traps when its place is outside the container's file; a cell's parameter past its type traps, and ReadRec of an absent value's handle.
func TestCBinCollTraps(t *testing.T) {
	t.Parallel()
	prog, dir := trapProgram(t, "data_traps_colls.c", "bags", "hollow", "nested", "trees")
	out, err := exec.Command(prog, dataPaths(t, dir, "bags.bags", "bags.nests", "bags.maps", "nested.tables", "nested.deps", "nested.cells", "trees.dirs", "trees.holders")...).CombinedOutput()
	if want := "177 trapped, 31 right\n"; err != nil || string(out) != want {
		t.Errorf("%v\n%s\nwant %s", err, out, want)
	}
}

// CODEGEN.md §8a.12 CBR-06 (ADR-0031 §5.4 TestBinReadConcurrentC): eight threads read every row of one coded table and of one table of nested values, by its number, its key, its id and its code, under -fsanitize=thread, and read what one thread alone reads.
func TestBinReadConcurrentC(t *testing.T) {
	t.Parallel()
	flags := []string{"-g", "-O1", "-fsanitize=thread", "-pthread"}
	trial := t.TempDir()
	writeInto(t, trial, map[string][]byte{"trial.c": []byte("int main(void) { return 0; }\n")})
	cmd := exec.Command(cc.Rows(t)[0].Compiler, append(slices.Clone(flags), "-o", "trial", "trial.c")...)
	cmd.Dir = trial
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("no ThreadSanitizer: %v\n%s", err, out)
	}
	prog, dir := readerProgram(t, "data_threads.c", flags, nil, "forms", "mixed", "refs")
	out, err := exec.Command(prog, dataPaths(t, dir, "refs.posts", "forms.items")...).CombinedOutput()
	if want := "8 threads\n"; err != nil || string(out) != want {
		t.Errorf("%v\n%s", err, out)
	}
}

// CODEGEN.md §8a.12 CBR-03 (ADR-0031 §3.3 TestBinContextSize): the five shapes of a container, their sizes on LP64 and ILP32, on every reference row.
func TestBinContextSize(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for _, name := range []string{"plain", "refs"} {
		fmt.Fprintf(&b, "#include \"%[1]s/%[1]s.gen.h\"\n", name)
	}
	for i, c := range []struct {
		container   string
		lp64, ilp32 int
	}{
		{"plain_Full", 16, 8},    // a record
		{"plain_Kinds", 40, 32},  // a table with String keys
		{"refs_Roads", 32, 28},   // a keyed list with String keys
		{"refs_Posts", 32, 28},   // a coded table
		{"plain_Sparse", 32, 24}, // a keyed list with integer keys
		{"refs_Turns", 32, 24},   // one with enum keys
	} {
		fmt.Fprintf(&b, "typedef char size_%d[sizeof(%s) == (sizeof(void *) == 8u ? %du : %du) ? 1 : -1];\n", i, c.container, c.lp64, c.ilp32)
	}
	dir := dataTree(t, map[string]string{"sizes.c": b.String() + "extern int sizes;\nint sizes;\n"})
	for i, row := range cc.ReaderRows(t) {
		name := fmt.Sprintf("sizes_%d.c", i)
		writeInto(t, dir, map[string][]byte{name: []byte("#include \"sizes.c\"\n")})
		cc.Object(t, dir, row, name)
	}
}

// hostReads are what the scan of a binary reader finds in the readers and the runtime of files, by file.
func hostReads(files map[string][]byte) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		reader := strings.HasSuffix(name, ".gen.c") && slices.Contains(readNames, filepath.Dir(name))
		if !reader && !strings.HasPrefix(filepath.Base(name), binRuntime) {
			continue
		}
		for _, f := range cc.ByteOrderFaults(name, string(files[name])) {
			out = append(out, name+" holds "+f)
		}
	}
	return out
}

// CODEGEN.md §8a.12 CBR-10, CBR-13 (ADR-0031 §5.4)
func TestCBinByteOrder(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for _, f := range hostReads(b.c) {
		t.Error(f)
	}
	planted := 0
	for _, name := range slices.Sorted(maps.Keys(b.c)) {
		for _, text := range cc.PlantWideRead(string(b.c[name])) {
			planted++
			files := maps.Clone(b.c)
			files[name] = []byte(text)
			if len(hostReads(files)) == 0 {
				t.Errorf("%s: a wide read passes the scan:\n%s", name, text[:strings.Index(text, "canon_bin_le64")])
			}
		}
	}
	if planted == 0 {
		t.Error("no shared read to plant in")
	}
}

// ADR-0031 §5.4: no generated file of the data fixtures reads a file byte itself, and one that did is found.
func TestCBinReadsNoFileByte(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	read, planted := 0, 0
	for _, name := range slices.Sorted(maps.Keys(b.c)) {
		if !strings.Contains(filepath.Base(name), generatedMark) {
			continue
		}
		header := string(b.c[filepath.Join(filepath.Dir(name), binRuntime+headerExt)])
		if header == "" {
			continue
		}
		read++
		for _, f := range cc.ByteReads(header, string(b.c[name])) {
			t.Errorf("%s reads file bytes: %s", name, f)
		}
		if strings.Contains(string(b.c[name]), byteParam) {
			planted++
			text := strings.Replace(string(b.c[name]), byteParam, byteParam+byteReadPlant, 1)
			if len(cc.ByteReads(header, text)) == 0 {
				t.Errorf("%s: a read of a byte passes the scan", name)
			}
		}
	}
	if read == 0 || planted == 0 {
		t.Errorf("%d generated files read, %d planted in", read, planted)
	}
}

// staleValue is a value a stale header is tried on: its package, its name and its rows' view, the reader's words for it.
type staleValue struct{ pkg, name, view string }

// staleItems and staleReach are those values: one of a coded table of this package holding another's record, one whose rows hold dependent values, a variant and coded refs.
var (
	staleItems = staleValue{"forms", "Items", "ItemView"}
	staleReach = staleValue{"mixed", "Reach", "ReachView"}
)

// units are the sources a stale header is tried on, by the object's name: a unit that opens the value, one that calls its Read alone, the reader, its owner's, and the runtime with the other package.
func (v staleValue) units(t *testing.T) map[string]string {
	t.Helper()
	value := v.pkg + "_" + v.name
	return map[string]string{
		"opens": driver(t, "data_open_unit.c", v.pkg, value),
		"reads": driver(t, "data_read_unit.c", v.pkg, value, v.pkg+"_"+v.view),
		v.pkg:   "#include \"" + v.pkg + "/" + v.pkg + ".gen.c\"\n",
		"own":   "#include \"own/own.gen.c\"\n",
		"rest":  "#include \"far/far.gen.c\"\n#include \"" + dataNames[0] + "/" + binRuntime + "c\"\n",
	}
}

// objects compiles v's units of names against b's headers on row, each at -O2 when it is a program's own.
func (b *dataBuild) objects(t *testing.T, row cc.Row, v staleValue, names ...string) map[string]string {
	t.Helper()
	dir, units, out := t.TempDir(), v.units(t), map[string]string{}
	writeInto(t, dir, b.c)
	for _, name := range names {
		writeInto(t, dir, map[string][]byte{name + ".c": []byte(units[name])})
		level := "-O0"
		if name == "opens" || name == "reads" {
			level = "-O2"
		}
		out[name] = cc.Object(t, dir, row, name+".c", level)
	}
	return out
}

// stampOf is the stamped name name has in b's file.
func (b *dataBuild) stampOf(t *testing.T, file, name string) string {
	t.Helper()
	s := regexp.MustCompile("\\b" + name + "_L[0-9a-f]{16}").FindString(string(b.c[file]))
	if s == "" {
		t.Fatalf("%s has no stamp of %s", file, name)
	}
	return s
}

// staleEdits are the changes a rebuilt package has that a stale unit does not know, by the value tried: what its views hold, this package's, then its owner's, whose stamp object missing names.
var staleEdits = map[staleValue][]staleEdit{
	staleItems: {
		{"a code of its own rows changed", "forms/forms.canon", "    code: 900\n", "    code: 901\n", ""},
		{"a member added to a view", "forms/forms.canon", "  /// Gold.\n", "  /// Tax.\n  tax: Int?\n  /// Gold.\n", ""},
		{"an enum reordered", "forms/forms.canon", "{ left, right = \"RIGHT\" }", "{ right = \"RIGHT\", left }", ""},
		{"the owner's enum reordered", "own/own.canon", "{ low = \"LOW\", mid, high }", "{ mid, low = \"LOW\", high }", "own_d_Tide"},
		{"a member added to the owner's view", "own/own.canon", "  /// Its row, maybe.\n", "  /// Its height.\n  z: Int?\n  /// Its row, maybe.\n", "own_d_SpotView"},
	},
	staleReach: {
		{"a dependent type's arms reordered", "mixed/mixed.canon", "  num => Int(0..10)\n  text => String(1..5)\n", "  text => String(1..5)\n  num => Int(0..10)\n", ""},
		{"a member added to a variant's case", "mixed/mixed.canon", "    /// What it says.\n", "    /// How far.\n    far: Int?\n    /// What it says.\n", ""},
		{"a row added to a coded table a ref names", "mixed/mixed.canon", "  two { code: -2 }\n", "  two { code: -2 }\n  nine { code: 9 }\n", ""},
		{"a row added to the owner's coded table", "own/own.canon", "  ring { code: -2, name: \"Ring\" }\n", "  ring { code: -2, name: \"Ring\" }\n  gem { code: 9, name: \"Gem\" }\n", "own_d_RelicId"},
	},
}

// staleEdit is one change: its name, the source, what it replaces and with what, and the owner's stamp object a stale reader misses, "" for a change of the value's own package.
type staleEdit struct{ name, source, from, to, missing string }

// CODEGEN.md §8a.12 CBR-01, §8a.3 CS-04, §8a.11 CT-17 (ADR-0031 §3.1, §9.2 TestCBinStaleHeader): a unit that opens a value, and one that only calls Read, compiled against an older header, fail to link with a reader rebuilt after a change of any type its views hold; with that reader stale too, the first fails to link with a rebuilt owner, at the stamp object Open reads.
func TestCBinStaleHeader(t *testing.T) {
	t.Parallel()
	for _, v := range []staleValue{staleItems, staleReach} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			v.stale(t)
		})
	}
}

// stale tries v's edits: a program links with its own reader, and with none rebuilt after one.
func (v staleValue) stale(t *testing.T) {
	t.Helper()
	old, header, rows := dataProject(t), v.pkg+"/"+v.pkg+".gen.h", hostedC99(t)
	was := make([]staleObjects, len(rows))
	for i, row := range rows {
		was[i] = staleObjects{row, v, old.objects(t, row, v, "opens", "reads", v.pkg, "own", "rest")}
		for _, unit := range []string{"opens", "reads"} {
			if out, err := was[i].link(t, unit); err != nil {
				t.Fatalf("%s: a unit does not link with its own reader: %v\n%s", row.Name, err, out)
			}
		}
	}
	for _, c := range staleEdits[v] {
		now, stamps, unit := edited(t, c.source, c.from, c.to), map[string]string{}, v.pkg
		if c.missing != "" {
			stamps["opens"], unit = old.stampOf(t, "own/own.gen.h", c.missing), "own"
		} else {
			word := v.pkg + "_d_" + v.name
			stamps["opens"], stamps["reads"] = old.stampOf(t, header, word+"_Open"), old.stampOf(t, header, word+"_Read")
		}
		for _, o := range was {
			objs := maps.Clone(o.objs)
			maps.Copy(objs, now.objects(t, o.row, v, unit))
			staleObjects{o.row, v, objs}.misses(t, c.name, stamps)
		}
	}
}

// staleObjects are the objects of a program of a value's units, by unit, the row that made them and the value.
type staleObjects struct {
	row   cc.Row
	value staleValue
	objs  map[string]string
}

// link links the unit that uses the value with the rest of the program.
func (o staleObjects) link(t *testing.T, unit string) (string, error) {
	t.Helper()
	return link(t, o.row, o.objs[unit], o.objs[o.value.pkg], o.objs["own"], o.objs["rest"])
}

// misses fails unless each unit of stamps names its stamped name there and does not link for want of it.
func (o staleObjects) misses(t *testing.T, edit string, stamps map[string]string) {
	t.Helper()
	for unit, name := range stamps { //canon:unordered each unit checked alone
		if !slices.Contains(cc.UndefinedSymbols(t, o.objs[unit]), name) {
			t.Errorf("%s, %s: the unit that %s the value does not name %s", o.row.Name, edit, unit, name)
		}
		if out, err := o.link(t, unit); err == nil || !strings.Contains(out, name) {
			t.Errorf("%s, %s: a stale unit links (%v), or fails without naming %s:\n%s", o.row.Name, edit, err, name, out)
		}
	}
}

// oneProject is a project file with the root the fixtures' emits write to.
const oneProject = "project %s {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"

// deepPackage is a package of a value nested to BINARY.md §7's bound, whose type is one level under one past it, and a value of that one.
func deepPackage(levels int) string {
	var b strings.Builder
	b.WriteString("package deep\n\nrecord D1 {\n  v: Int = 7\n}\n")
	for i := 2; i <= levels; i++ {
		fmt.Fprintf(&b, "\nrecord D%d {\n  beside: D1 = {}\n  d: D%d = {}\n}\n", i, i-1)
	}
	fmt.Fprintf(&b, "\nlet bound: D%d = {}\n\nlet past: D%d = {}\n\nemit c { out: \"@out/c/deep\", mode: data }\nemit bin { out: \"@out/bin/deep\" }\n", levels-1, levels)
	return b.String()
}

// CODEGEN.md §8a.12 CBR-02, BINARY.md §6.3, §7: a type that nests past 512 levels is read to its 512th one, a value one level deeper is `depth` at its first byte, and records beside each other are at one level.
func TestCBinReadDepth(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	writeInto(t, src, map[string][]byte{"project.canon": []byte(fmt.Sprintf(oneProject, "deep")), "deep/deep.canon": []byte(deepPackage(binwire.MaxDepth))})
	b := &dataBuild{pkgs: analyzed(t, src, map[string]string{"out": t.TempDir()}, false), c: map[string][]byte{}, bins: map[string][]byte{}}
	p := b.pkg(t, "deep")
	files, err := cgen.Generate(p, cEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b.c["deep/"+f.Path] = f.Content
	}
	bound, past := valueOf(t, p, "bound"), valueOf(t, p, "past")
	file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: bound})
	if err != nil {
		t.Fatal(err)
	}
	sources, names := b.driver(t, []string{"deep"})
	prog := cProgram{t.TempDir(), sanitized, sources, names}.linked(t)
	got := b.judged(t, prog, []asked{{"512 levels", p, bound, file}, {"513 levels", p, past, renamed(t, file, past.Schema)}, {"512 levels, cut", p, bound, spliced(file, splice{rowsAt(file), 1, []byte{0x80}})}})
	for i, want := range []string{"", "depth", "truncated"} {
		if v := variantOf(got[i]); v != want {
			t.Errorf("file %d is refused %q, want %q", i, v, want)
		}
	}
}
