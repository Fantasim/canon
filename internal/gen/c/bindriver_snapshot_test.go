package cgen_test

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// lines are the requests that open a snapshot with one or two of its files damaged, the others good, what each is called, the files it names in the values' order, and what the driver is to say of it, whole (bindiff.Snapshot).
type lines struct {
	opening
	ref   *bindiff.Snapshot
	dir   string
	good  []string
	names []string
	files [][][]byte
	reqs  []bindiff.Request
	want  []bindiff.Result
	standing
}

// standing is how many verdicts of a snapshot's driver are binwire's on one of its files, and how many are DECISIONS 688's: a ref of the file asked for to a key another does not hold, or a ref of another to a key the one asked for lacks.
type standing struct{ same, own, other int }

// linesOf are the lines of package name's snapshot, none yet.
func (b *dataBuild) linesOf(t *testing.T, name string) *lines {
	t.Helper()
	o := b.opening(t, name)
	ref, err := bindiff.NewSnapshot(o.p, o.values, o.files, heldBy(b.pkgs, o.p))
	if err != nil {
		t.Fatal(err)
	}
	l := &lines{opening: o, ref: ref, dir: t.TempDir()}
	for i, f := range o.files {
		l.good = append(l.good, dataFile(t, l.dir, i, f))
	}
	return l
}

// add adds the request for value i, called name, each of bad in place of the good file of its value.
func (l *lines) add(t *testing.T, name string, i int, bad map[int][]byte) bindiff.Result {
	t.Helper()
	files, paths := slices.Clone(l.opening.files), slices.Clone(l.good)
	for k := range files {
		if file, ok := bad[k]; ok {
			files[k], paths[k] = file, dataFile(t, l.dir, (len(l.reqs)+1)*len(files)+k, file)
		}
	}
	want, err := l.ref.Reference(i, files)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	req, err := l.ref.Request(i, paths)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	want.Path = req.Path
	switch {
	case !want.Across:
		l.same++
	case strings.HasPrefix(want.Err, l.values[i].Name+binExt+":"):
		l.own++
	default:
		l.other++
	}
	l.names, l.files, l.reqs, l.want = append(l.names, name), append(l.files, files), append(l.reqs, req), append(l.want, want)
	return want
}

// snapshotLines are the requests of package name's snapshot: each value's good file, its directed hostile set and its mutants, then two files damaged at once.
func (b *dataBuild) snapshotLines(t *testing.T, name string) *lines {
	t.Helper()
	l := b.linesOf(t, name)
	for i := range l.values {
		g := l.file(i)
		asks := damaged(t, name, []asked{g})
		if path, ok := townOf[g.name]; ok {
			asks = append(asks, asked{g.name + " naming a key a driver escapes", g.p, g.v, changed(t, g, []change{{path, 0, text(escapedKey)}})})
		}
		for _, a := range asks {
			if want := l.add(t, a.name, i, map[int][]byte{i: a.bytes}); a.name == g.name && !want.OK {
				t.Errorf("the good file of %s is refused: %s", g.name, want.Err)
			}
		}
	}
	l.pairs(t)
	return l
}

// escapedKey is a key no table holds, of every character a driver's line escapes.
const escapedKey = "\\\n\r"

// townOf is where a file names a key by its text: the roads' ref across the snapshot, which `noEntry` quotes, and the places' ref to a table no snapshot opens, which binwire's own refusal quotes.
var townOf = map[string]string{"paths.roads": "roads[0].from", "snaps.places": "places[0].town"}

// pairs adds to l the snapshots of which two neighbours are damaged, both in their heads or both in their rows, where the first is refused, or the first in its rows and the second in its head, where the second is: each head comes before any row.
func (l *lines) pairs(t *testing.T) {
	t.Helper()
	turned := func(i, at int, what string) asked {
		a := l.file(i)
		a.bytes, a.name = slices.Clone(a.bytes), a.name+what
		a.bytes[at] ^= 1
		return a
	}
	heads, rows := make([]asked, len(l.values)), make([]asked, len(l.values))
	for i, f := range l.opening.files {
		heads[i], rows[i] = turned(i, rowCountAt, " head"), turned(i, word32(f, headSizeAt), " rows")
	}
	for i := range len(l.values) - 1 {
		for _, p := range []struct{ first, second, told asked }{{heads[i], heads[i+1], heads[i]}, {rows[i], rows[i+1], rows[i]}, {rows[i], heads[i+1], heads[i+1]}} {
			name := p.first.name + ", " + p.second.name
			got := l.add(t, name, i, map[int][]byte{i: p.first.bytes, i + 1: p.second.bytes})
			// Each byte turned breaks the checksum of its head or its chunk, so no key is looked up.
			if want, err := bindiff.Reference(p.told.p, p.told.v, p.told.bytes, binwire.Strict, nil); err != nil || got.Err != want.Err {
				t.Errorf("%s is owed %q (%v), want %q", name, got.Err, err, want.Err)
			}
		}
	}
}

// differences says how prog, told the fault named, 0 for none, differs from what l wants of it, a line each.
func (l *lines) differences(t *testing.T, prog string, fault int) []string {
	t.Helper()
	cmd := exec.Command(prog)
	cmd.Env = append(os.Environ(), faultEnv+"="+strconv.Itoa(fault))
	return l.differ(t, cmd, l.reqs, l.want)
}

// differ says how cmd, asked reqs, l's lines as it reads them, differs from want, a line each.
func (l *lines) differ(t *testing.T, cmd *exec.Cmd, reqs []bindiff.Request, want []bindiff.Result) []string {
	t.Helper()
	got, err := bindiff.Run(cmd, reqs)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for i, r := range got {
		if !bindiff.Agree(r, want[i]) {
			out = append(out, fmt.Sprintf("%s:\ndriver %.300s\nwant   %.300s", l.names[i], r.Text(), want[i].Text()))
		}
	}
	return out
}

// loaded says how the C++ snapshot, loading the files of each of l's lines, differs from what l wants of a driver, a line each; it dumps no row.
func (l *lines) loaded(t *testing.T) []string {
	t.Helper()
	asks, want := make([]opening, len(l.reqs)), slices.Clone(l.want)
	for i, files := range l.files {
		asks[i] = opening{l.names[i], l.p, l.values, files}
		want[i].Dump = ""
	}
	return l.differ(t, exec.Command(referenceProgram(t), t.TempDir()), requests(t, asks), want)
}

// CODEGEN.md §8a.12 CBR-14, CBS-09, BINARY.md §6, DECISIONS 688, 774 (ADR-0031 §5.1, §5.2): the lines naming the files of a snapshot, one of them damaged, get from the driver the refusal of the first of them a reader in the order of their heads, then of their rows, refuses, its text whole: binwire's on the damaged file, or, where a ref across the snapshot misses its key, 688's case, `noEntry` at the ref, in the damaged file or in a good one before its turn or after; and the damaged file's dump where none is. The C++ snapshot says the same of the same files.
func TestCBinDriverSnapshot(t *testing.T) {
	t.Parallel()
	b, ds := snapsProject(t), snapsDrivers(t)
	met := make([]standing, len(snapNames))
	each.Row(t, snapNames, func(name string) string { return name }, func(t *testing.T, i int, name string) {
		l := b.snapshotLines(t, name)
		for _, d := range ds {
			for _, bad := range l.differences(t, d.progs[name], 0) {
				t.Errorf("%s: %s", d.name, bad)
			}
		}
		met[i] = l.standing
		t.Logf("%d lines by %d C programs and the C++ one: %+v", len(l.reqs), len(ds), l.standing)
		for _, bad := range l.loaded(t) {
			t.Errorf("C++: %s", bad)
		}
	})
	for _, s := range met[1:] {
		met[0].own, met[0].other = met[0].own+s.own, met[0].other+s.other
	}
	if met[0].own == 0 || met[0].other == 0 {
		t.Errorf("688's case is met in %d damaged files and %d good ones, want both", met[0].own, met[0].other)
	}
}

// CODEGEN.md §8a.12 CBR-14 (R7): a reader that checks the files of a snapshot in another order, its rows or its heads from the last value to the first, or its rows two by two, or that names another file than the one it refuses, does not say on every damaged file what it is to.
func TestCBinDriverSnapshotOrder(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	source, fn := string(b.c[snapsName+"/"+snapsName+".gen.c"]), snapsName+"_d_check_files"
	rows := regexp.MustCompile(`if \(!`+snapsName+`_d_rows_\w+\(.*;`).FindAllString(source, -1)
	heads := regexp.MustCompile(`if \(!`+snapsName+`_d_head_\w+\(.*;`).FindAllString(source, -1)
	last, turned, headsLast := slices.Clone(rows), slices.Clone(rows), slices.Clone(heads)
	slices.Reverse(last)
	slices.Reverse(headsLast)
	for i := 0; i+1 < len(turned); i += 2 {
		turned[i], turned[i+1] = turned[i+1], turned[i]
	}
	named := regexp.MustCompile(`\d+u\);`).ReplaceAllString(strings.Join(rows, "\n"), "0u);")
	var faults []misread
	for _, order := range [][]string{slices.Concat(heads, last), slices.Concat(heads, turned), slices.Concat(headsLast, rows), append(slices.Clone(heads), named)} {
		faults = append(faults, misread{fn: fn, does: strings.Join(append(order, "return true;"), "\n")})
	}
	l, prog := b.snapshotLines(t, snapsName), snapsDrivers(t)[0].faulty(t, b, snapsName, faults)
	if bad := l.differences(t, prog, 0); len(bad) != 0 {
		t.Errorf("without a fault it differs: %q", bad)
	}
	for i, f := range faults {
		bad := l.differences(t, prog, i+1)
		if len(bad) == 0 {
			t.Errorf("the driver says what it is to of a reader that does %s", f.does)
		}
		t.Logf("fault %d differs on %d files of %d", i+1, len(bad), len(l.reqs))
	}
}
