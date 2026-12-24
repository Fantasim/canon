package cgen_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// dirtyBound is ADR-0031 §5.5's B5: how many KB of private memory an open and a walk of a mapped file may write, a scratch aside.
const dirtyBound = 64

// walkedFormat is the line of a walkmap: the private memory before the open and after the walk, in KB, and the scratch asked, in bytes.
const walkedFormat = "walkmap before_kb=%d after_kb=%d scratch=%d\n"

// goodLines are the requests of every value of package name's good files: a line each, those of a snapshot naming the others.
func goodLines(t *testing.T, b *dataBuild, name string) string {
	t.Helper()
	if b == snapsProject(t) {
		good := b.opening(t, name)
		l := lines{}
		dir := t.TempDir()
		for i, f := range good.files {
			l.text = append(l.text, good.values[i].Name+"="+dataFile(t, dir, i, f))
		}
		first := strings.Replace(l.text[0], "=", " ", 1)
		return strings.Join(append([]string{first}, l.text[1:]...), " ") + "\n"
	}
	return b.corpus(t, name, b.good(t, name)).lines()
}

// ADR-0031 §5.2, §5.5 (B2, B4, B5), CODEGEN.md §8a.12 CBR-11: over every good file, walk prints nothing, given the scratch it asks or the whole; alloc counts 0 bytes from the open to the walk's end, of a refused file too; walkmap over the mapped file writes at most dirtyBound KB beside the scratch.
func TestCBinDriverModes(t *testing.T) {
	t.Parallel()
	for _, set := range []struct {
		b     *dataBuild
		ds    []driven
		names []string
	}{{dataProject(t), dataDrivers(t), readNames}, {snapsProject(t), snapsDrivers(t), snapNames}} {
		for _, d := range set.ds {
			each.Row(t, set.names, func(name string) string { return d.name + " " + name }, func(t *testing.T, _ int, name string) {
				text := goodLines(t, set.b, name)
				for _, args := range [][]string{{"walk"}, {"walk", "open"}} {
					if r := ranOn(t, d.progs[name], text, args...); r != (ran{}) {
						t.Errorf("%v: exit %d, %q, %s", args, r.code, r.out, r.err)
					}
				}
				allocates(t, d.progs[name], text)
				if runtime.GOOS == "linux" && d.name != "sanitized" { // a sanitizer's shadow is private memory
					walksMapped(t, d.progs[name], text)
				}
			})
		}
	}
}

// allocates fails a driver that counts an allocation on the files of text, the same again and a file of no byte.
func allocates(t *testing.T, prog, text string) {
	t.Helper()
	first, _, _ := strings.Cut(text, "\n")
	fields := strings.SplitN(first, " ", 3)
	fields[1] = dataFile(t, t.TempDir(), 0, nil)
	r := ranOn(t, prog, text+text+strings.Join(fields, " ")+"\n", "alloc")
	got, err := bindiff.ParseAlloc(strings.NewReader(r.out))
	if err != nil || r.code != 0 || len(got) != 2*strings.Count(text, "\n")+1 {
		t.Fatalf("alloc: %d blocks, exit %d: %v\n%s", len(got), r.code, err, r.err)
	}
	for i, a := range got {
		if last := i == len(got)-1; a.Bytes != 0 || a.OK == last {
			t.Errorf("alloc: file %d: %+v", i, a)
		}
	}
}

// unwritten is, in KB, what the kernel counts as private and dirty of files the process only reads: every page of those on a tmpfs, which has nowhere to write them back; 0 elsewhere, where the driver has them written.
func unwritten(t *testing.T, paths []string) int {
	t.Helper()
	mounts, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, path := range paths {
		at, kind := "", ""
		for line := range strings.Lines(string(mounts)) {
			f := strings.Fields(line)
			if in := path == f[1] || strings.HasPrefix(path, strings.TrimSuffix(f[1], "/")+"/"); in && len(f[1]) >= len(at) {
				at, kind = f[1], f[2]
			}
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if kind == "tmpfs" {
			total += int(info.Size()>>10) + 4
		}
	}
	return total
}

// walksMapped fails a driver that writes more private memory than dirtyBound over a mapped file of text.
func walksMapped(t *testing.T, prog, text string) {
	t.Helper()
	files := []string{prog}
	for _, word := range strings.Fields(text) { // a value, a path or `<other>=<path>`, each path absolute
		if at := strings.IndexByte(word, '/'); at >= 0 {
			files = append(files, word[at:])
		}
	}
	bound := dirtyBound + unwritten(t, files)
	r := ranOn(t, prog, text, "walkmap")
	rows := strings.SplitAfter(strings.TrimSuffix(r.out, "\n"), "\n")
	if r.code != 0 || len(rows) != strings.Count(text, "\n") {
		t.Fatalf("walkmap: exit %d, %q, %s", r.code, r.out, r.err)
	}
	for _, row := range rows {
		var before, after, scratch int
		if _, err := fmt.Sscanf(row+"\n", walkedFormat, &before, &after, &scratch); err != nil {
			t.Fatalf("walkmap prints %q: %v", row, err)
		}
		if grown := after - before; before <= 0 || grown < 0 || grown > bound+scratch>>10 {
			t.Errorf("walkmap: %d KB more after the walk, scratch %d, want at most %d beside it", grown, scratch, bound)
		}
	}
}

// scanCase is a scan of three fields of a value: how many rows it reads and what it adds up to.
type scanCase struct {
	value  string
	fields []string
	rows   int
	sum    uint64
}

// scanned is what a scan mode prints: its name, the rows and the sum of the fields, the times aside.
var scanned = regexp.MustCompile(`^(scan3|array) rows=(\d+) (?:views_ns=\d+ build_ns=\d+ )?runs=[1-9]\d* cpu_ns=\d+ sum=(\d+)\n$`)

// ADR-0031 §5.2, §5.5 (C-scan): scan3 reads the three fields it is given of every row through Read, and array those of an array made once from the reader: both add the same values, those of the fixture, a string's length and a Float's bits for its value.
func TestCBinDriverScan(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for _, c := range []scanCase{
		{"plain.kinds", []string{"i8", "u8", "u16"}, 3, 127 - 128 + 255 + 1 + 65535 + 1},
		{"plain.kinds", []string{"s", "b", "s"}, 3, 2*(7+5) + 2},
		{"plain.bounds", []string{"below", "small", "below"}, 2, 2*(-3) + 200},
		{"coded.rewards", []string{"n", "badge", "n"}, 2, 2*(1+2) + 7 + 2},
	} {
		pkg, value, _ := strings.Cut(c.value, ".")
		line := value + " " + dataFile(t, t.TempDir(), 0, b.bins[c.value]) + "\n"
		for _, d := range dataDrivers(t) {
			c.scans(t, d.progs[pkg], line, "scan3")
			c.scans(t, d.progs[pkg], line, "array")
		}
	}
}

// scans fails a program whose scan mode of c's fields, on line, does not give c's rows and sum.
func (c scanCase) scans(t *testing.T, prog, line, mode string) {
	t.Helper()
	r := ranOn(t, prog, line, append([]string{mode}, c.fields...)...)
	got, want := scanned.FindStringSubmatch(r.out), []string{r.out, mode, strconv.Itoa(c.rows), strconv.FormatUint(c.sum, 10)}
	if r.code != 0 || !slices.Equal(got, want) {
		t.Errorf("%s: %s %v of %s: exit %d, %q, want sum %d; %s", prog, mode, c.fields, c.value, r.code, r.out, c.sum, r.err)
	}
}

// ADR-0031 §5.2: what a driver cannot do it says: a refused file or one that cannot be read stops a mode that prints no verdict, exit 1, its text on stderr; a mode it does not know, or one without its fields, exits 2; a value it does not know is `ERR` in a dump.
func TestCBinDriverRefuses(t *testing.T) {
	t.Parallel()
	b, s := dataProject(t), snapsProject(t)
	dir := t.TempDir()
	good, short := dataFile(t, dir, 0, b.bins["plain.kinds"]), dataFile(t, dir, 1, b.bins["plain.kinds"][:9])
	zones, roads := dataFile(t, dir, 2, s.bins["paths.zones"]), dataFile(t, dir, 3, s.bins["paths.roads"])
	away := filepath.Join(dir, "away"+binExt)
	refusal := "kinds" + binExt + ": "
	data, snaps := dataDrivers(t)[0].progs["plain"], snapsDrivers(t)[0].progs[pathsName]
	for _, c := range []struct {
		name, prog, line string
		args             []string
		code             int
		out, err         string
	}{
		{"no value of the package", data, "sorts " + good, nil, 0, "== " + good + "\nERR no such value sorts\n", ""},
		{"a refused file", data, "kinds " + short, []string{"walk"}, 1, "", refusal},
		{"a refused file, all of the scratch", data, "kinds " + short, []string{"walk", "open"}, 1, "", refusal},
		{"a refused file, mapped", data, "kinds " + short, []string{"walkmap"}, 1, "", refusal},
		{"a refused file to scan", data, "kinds " + short, []string{"scan3", "i8", "u8", "i16"}, 1, "", refusal},
		{"a refused warm-up", data, "kinds " + short, []string{"alloc"}, 1, "", refusal},
		{"no path", data, "kinds", nil, 1, "", "kinds"},
		{"no file", data, "kinds " + away, nil, 1, "", away},
		{"a directory", data, "kinds " + dir, []string{"walkmap"}, 1, "", dir},
		{"no mode of it", data, "kinds " + good, []string{"walks"}, 2, "", "no such mode walks"},
		{"two fields", data, "kinds " + good, []string{"scan3", "i8", "u8"}, 2, "", "no such mode scan3"},
		{"no field of the row", data, "kinds " + good, []string{"array", "i8", "u8", "u9"}, 1, "", "u9"},
		{"a record's fields", data, "full " + dataFile(t, dir, 4, b.bins["plain.full"]), []string{"scan3", "i", "u8", "k"}, 1, "", "4" + binExt},
		{"a snapshot's other file missing", snaps, "zones " + zones, nil, 1, "", zones},
		{"its own file twice", snaps, "zones " + zones + " zones=" + zones, nil, 1, "", "zones"},
		{"another's file twice", snaps, "zones " + zones + " roads=" + roads + " roads=" + roads, nil, 1, "", "roads"},
		{"a file of no value of it", snaps, "zones " + zones + " rods=" + roads, nil, 1, "", "rods"},
		{"a file of no name", snaps, "zones " + zones + " " + roads, nil, 1, "", roads},
	} {
		if runtime.GOOS != "linux" && slices.Contains(c.args, "walkmap") {
			c.code, c.err = 2, "no such mode walkmap"
		}
		r := ranOn(t, c.prog, c.line+"\n", c.args...)
		if r.code != c.code || r.out != c.out || !strings.Contains(r.err, c.err) || (r.err == "") != (c.err == "") {
			t.Errorf("%s: exit %d, %q, %q, want %d, %q, %q", c.name, r.code, r.out, r.err, c.code, c.out, c.err)
		}
	}
}

// ADR-0031 §5.2, CONFORMANCE.md §9.2: a fault in a driver or in the reader it reads through, a field swapped with another, an element or a row lost, a presence of another field, a value not of its row, shows on the good files; a Find or a Get that gives another row is `addr` and the row.
func TestCBinDriverPlanted(t *testing.T) {
	t.Parallel()
	b, d := dataProject(t), dataDrivers(t)[0]
	const elements, found = "for (i = 0u; i < n; i++)", "&out->i_);"
	each.Row(t, []struct {
		name, value string
		want        string
		plant
	}{
		{"the driver swaps two fields", "plain.bounds", "", plant{"plain/plain_driver.c", "(w->above)", "(w->below)"}},
		{"the driver loses an element", "vec.misc", "", plant{"vec/vec_driver.c", elements, "for (i = 1u; i < n; i++)"}},
		{"the driver loses a row", "plain.kinds", "", plant{"plain/plain_driver.c", "i < plain_Kinds_Len(v)", "i + 1u < plain_Kinds_Len(v)"}},
		{"the driver turns a presence", "plain.full", "", plant{"plain/plain_driver.c", "= plain_MaybeView_GetI(", "= !plain_MaybeView_GetI("}},
		{"the reader swaps two fields", "plain.bounds", "", plant{"plain/plain.gen.c",
			"out->above = (int64_t)canon_bin_get_svarint(&p);\n    out->below = ", "out->below = (int64_t)canon_bin_get_svarint(&p);\n    out->above = "}},
		{"the reader loses an element", "vec.misc", "", plant{"vec/vec.gen.c", "cur->n_ = m.n_;", "cur->n_ = m.n_ - 1u;"}},
		{"the reader reads another presence", "plain.sparse", "", plant{"plain/plain.gen.c", "(canon_bin_bit(bits, 2u) ? 2u : 0u)", "(canon_bin_bit(bits, 3u) ? 2u : 0u)"}},
		{"the reader finds another row", "coded.badges", "ERR addr 1\n", plant{"coded/coded.gen.c",
			"return canon_bin_find_int(&k, (int64_t)id, " + found, "{ const bool met = canon_bin_find_int(&k, (int64_t)id, " + found + " out->i_ = 0u; return met; }"}},
		{"the reader gets another row", "coded.badges", "ERR addr 0\n", plant{"coded/coded.gen.c",
			"(int64_t)id, &r.i_)) CANON_C_TRAP();", "(int64_t)id, &r.i_)) CANON_C_TRAP();\n    r.i_ ^= 1u;"}},
	}, func(c struct {
		name, value string
		want        string
		plant
	}) string {
		return c.name
	}, func(t *testing.T, _ int, c struct {
		name, value string
		want        string
		plant
	}) {
		pkg, _, _ := strings.Cut(c.value, ".")
		goods := b.corpus(t, pkg, b.good(t, pkg))
		bad := goods.disagreements(t, d.planted(t, b, pkg, c.plant))
		if text, ok := bad[c.value]; !ok || !strings.Contains(text, c.want) {
			t.Errorf("%s: the driver differs on %v, want on it, saying %q", c.value, bad, c.want)
		}
		t.Log(slices.Sorted(maps.Keys(bad)))
	})
}
