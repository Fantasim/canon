package cgen_test

import (
	"errors"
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
func readerProgram(t *testing.T, name string, flags []string, more map[string][]byte) (prog, dir string) {
	t.Helper()
	files := maps.Clone(dataProject(t).c)
	maps.Copy(files, more)
	files["main.c"] = []byte(driver(t, name))
	sources := []string{"main.c", dataNames[0] + "/" + binRuntime + "c", "far/far.gen.c", "forms/forms.gen.c", "mixed/mixed.gen.c", "own/own.gen.c", "refs/refs.gen.c"}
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
	flags := slices.Concat(sanitized, []string{"-include", "trap.h", "-DCANON_C_TRAP()=data_trap()"})
	prog, dir := readerProgram(t, "data_traps.c", flags, map[string][]byte{"trap.h": []byte("void data_trap(void) __attribute__((noreturn));\n")})
	out, err := exec.Command(prog, dataPaths(t, dir, "refs.nodes", "refs.posts", "refs.peers", "refs.chain", "refs.dens", "mixed.bytes", "mixed.wides", "mixed.shorts", "mixed.helds", "mixed.signeds", "forms.tiers")...).CombinedOutput()
	if want := "57 trapped, 31 right\n"; err != nil || string(out) != want {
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
	prog, dir := readerProgram(t, "data_threads.c", flags, nil)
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
	for i, row := range readerRows(t) {
		name := fmt.Sprintf("sizes_%d.c", i)
		writeInto(t, dir, map[string][]byte{name: []byte("#include \"sizes.c\"\n")})
		cc.Object(t, dir, row, name)
	}
}

var (
	cComment = regexp.MustCompile("(?s)/\\*.*?\\*/|//[^\\n]*")
	// wideRead is a way to read file bytes in the host's own order or through another unit's copy (CBR-10, CBR-13).
	wideRead = regexp.MustCompile("\\(\\s*(?:const\\s+|volatile\\s+)*(?:u?int(?:16|32|64)_t|size_t|float|double|canon_\\w+|unsigned|int|long)(?:\\s+const)?\\s*\\*\\s*\\)|\\bmem(?:cpy|move|cmp|set)\\b|__BYTE_ORDER|(?i:endian)|<string\\.h>|\\bunion\\b")
)

// CODEGEN.md §8a.12 CBR-10, CBR-13 (ADR-0031 §5.4 TestCBinByteOrder): the runtime and every data fixture's .gen.c read a file's bytes by shifts alone: no cast of a byte's address to a wider type, no memcpy, no byte-order macro, no <string.h>.
func TestCBinByteOrder(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for _, name := range slices.Sorted(maps.Keys(b.c)) {
		reader := strings.HasSuffix(name, ".gen.c") && slices.Contains(append(slices.Clone(dataNames), shapeName), filepath.Dir(name))
		if !reader && !strings.HasPrefix(filepath.Base(name), binRuntime) {
			continue
		}
		for _, m := range wideRead.FindAllString(cComment.ReplaceAllString(string(b.c[name]), ""), -1) {
			if m != "union" || !strings.HasSuffix(name, ".gen.c") {
				t.Errorf("%s holds %q", name, m)
			}
		}
	}
	for _, bad := range []string{"(const uint32_t *)p", "(uint64_t const *)p", "(float *) p", "memcpy(a, b, n)", "#if __BYTE_ORDER__ == 1", "htole32(x) /* endian */ BIG_ENDIAN"} {
		if !wideRead.MatchString(bad) {
			t.Errorf("the scan does not see %q", bad)
		}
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

// ADR-0031 §9.1, §9.2: until GEN-C-BINCOLL and GEN-C-BINSNAP land, a data value whose rows hold a list, a keyed list, a map, a table field, a finite method's cells or a recursive type, or that is @reload, stops the emit with an error of its own that names the value.
func TestDataUnbuilt(t *testing.T) {
	t.Parallel()
	src := map[string][]byte{"project.canon": []byte(fmt.Sprintf(oneProject, "unbuilt"))}
	cases := []struct {
		name, body string
		want       error
	}{
		{"list", "record R {\n  xs: [Int]\n}\nlet v: R = { xs: [1] }\n", cgen.ErrDataCollection},
		{"nested", "record S {\n  xs: [Int]?\n}\nvariant W {\n  one\n  two {\n    s: S\n  }\n}\nrecord R {\n  w: W\n}\nlet v: R = { w: one }\n", cgen.ErrDataCollection},
		{"keyed", "record S {\n  k: Int\n}\nrecord R {\n  xs: [S] keyed by k\n}\nlet v: R = { xs: [{ k: 1 }] }\n", cgen.ErrDataCollection},
		{"map", "record R {\n  m: {String: Int}\n}\nlet v: R = { m: { \"a\": 1 } }\n", cgen.ErrDataCollection},
		{"tables", "record S {\n  k: Int\n}\nrecord R {\n  t: table S\n}\nlet v: R = { t: { a { k: 1 } } }\n", cgen.ErrDataCollection},
		{"cells", "record R {\n  n: Int\n  export fn twice(self, b: Bool) -> Int { return if b { n * 2 } else { n } }\n}\nlet v: R = { n: 1 }\n", cgen.ErrDataCells},
		{"tree", "record R {\n  n: Int\n  next: R?\n}\nlet v: R = { n: 1 }\n", cgen.ErrDataRecursive},
		{"reload", "record R {\n  n: Int\n}\n@reload\nlet v: R = { n: 1 }\n", cgen.ErrDataReload},
	}
	for _, c := range cases {
		src[c.name+"/"+c.name+".canon"] = []byte("package " + c.name + "\n\n" + c.body + "\nemit c { out: \"@out/c/" + c.name + "\", mode: data }\nemit bin { out: \"@out/bin/" + c.name + "\" }\n")
	}
	dir := t.TempDir()
	writeInto(t, dir, src)
	b := &dataBuild{pkgs: analyzed(t, dir, map[string]string{"out": t.TempDir()}, true)}
	for _, c := range cases {
		p := b.pkg(t, c.name)
		if files, err := cgen.Generate(p, cEmit(p)); !errors.Is(err, c.want) || !strings.HasSuffix(err.Error(), ": v") || files != nil {
			t.Errorf("%s: %v, want %v naming v", c.name, err, c.want)
		}
	}
}
