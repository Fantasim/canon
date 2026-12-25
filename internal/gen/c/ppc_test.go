package cgen_test

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/ppc"
	"github.com/fantasim/canonlang/internal/testkit/ppc/config"
)

const (
	// ppcMemory holds the snaps snapshot, which stops at 128 MiB; ppcSteps is many times the longest run's.
	ppcMemory = 1 << 30
	ppcSteps  = 1 << 34
	ppcLevel  = "-O2"
	cHeader   = "canon_c.h"
	// ppcRuntime is the object a variant compiles again on its own: the only unit a checksum table is in.
	ppcRuntime = binRuntime + "c"
)

// ppcBuild are the drivers of names' data emits, their C written in dir, built for the interpreter with the flags of a variant.
type ppcBuild struct {
	tc      ppc.Toolchain
	dir     string
	sources map[string][]string
}

func newPPCBuild(t *testing.T, names []string, files map[string][]byte, sources map[string][]string) ppcBuild {
	t.Helper()
	dir := t.TempDir()
	writeInto(t, dir, files)
	return ppcBuild{ppc.NewToolchain(t, dir), dir, sources}
}

// objects compiles each source of the programs once, and gives each one's object by its source.
func (b ppcBuild) objects(t *testing.T, sources []string, flags []string) map[string]string {
	t.Helper()
	made := make([]string, len(sources))
	each.Row(t, sources, func(s string) string { return s }, func(t *testing.T, i int, src string) {
		made[i] = b.tc.Compile(t, b.dir, src, flags...)
	})
	if t.Failed() {
		t.FailNow()
	}
	out := map[string]string{}
	for i, src := range sources {
		out[src] = made[i]
	}
	return out
}

// all are the sources of every program, each once.
func (b ppcBuild) all() []string {
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Values(b.sources))...))))
}

// program links package name's program of objects, as out.
func (b ppcBuild) program(t *testing.T, name, out string, objects map[string]string) *ppc.Program {
	t.Helper()
	var linked []string
	for _, src := range b.sources[name] {
		linked = append(linked, objects[src])
	}
	return b.tc.Link(t, filepath.Join(b.dir, out+".elf"), linked...)
}

// ppcRan runs prog on the lines of its standard input, the files it opens being the host's; err is a run the
// interpreter stopped, which gives the output up to it.
func ppcRan(prog *ppc.Program, lines string) (ran, uint64, error) {
	var out, stderr bytes.Buffer
	res, err := prog.Run(ppc.Config{
		Stdin: strings.NewReader(lines), Stdout: &out, Stderr: &stderr, Memory: ppcMemory, Steps: ppcSteps,
		Open: func(name string) (ppc.File, error) { return os.Open(name) },
	})
	return ran{out.String(), stderr.String(), res.Exit}, res.Steps, err
}

// ppcSame fails t when the PowerPC run is not the x86-64 one, byte for byte.
func ppcSame(t *testing.T, got, want ran) {
	t.Helper()
	if got.out == want.out && got.code == want.code {
		return
	}
	at := 0
	for at < len(got.out) && at < len(want.out) && got.out[at] == want.out[at] {
		at++
	}
	from := strings.LastIndexByte(want.out[:at], '\n') + 1
	t.Errorf("exit %d on powerpc, %d on the host; byte %d of %d and %d differs\npowerpc %.200q\nhost    %.200q\n%s",
		got.code, want.code, at, len(got.out), len(want.out), got.out[min(from, len(got.out)):], want.out[from:], got.err)
}

// ppcAsked are the files the drivers of name read: every file canon build wrote of its values and, under config.All, the
// directed hostile set and the mutants of TestCBinDriver; else the directed set alone, of the packages of ppcHostile.
func ppcAsked(t *testing.T, b *dataBuild, name string) []asked {
	t.Helper()
	goods := b.good(t, name)
	if config.All() {
		return damaged(t, name, goods)
	}
	out := slices.Clone(goods)
	if slices.Contains(ppcHostile, name) {
		out = append(out, hostile(t, goods, 0)...)
	}
	return out
}

// ppcPlanted are the packages the plants are seen on: those with a coded table (coded), with every order of keys and
// repeated ones (sorts), with scalars at the ends of their ranges (vec). ppcHostile are those whose directed hostile set
// the default run reads: these and plain, whose set shows the generated range checks of a Float and a Float32.
var (
	ppcPlanted = []string{"coded", "sorts", "vec"}
	ppcHostile = append(slices.Clone(ppcPlanted), "plain")
)

// ppcSet is what a package's driver is run on: its lines, what the host's build prints of them and how many it answered.
type ppcSet struct {
	name, lines string
	want        ran
	answers     int
}

// ppcHosted runs the host's driver prog on c. It fails unless the run exits 0 and prints one block per request, each
// binwire's: two runs that read nothing would be equal.
func ppcHosted(t *testing.T, prog string, c corpus) ppcSet {
	t.Helper()
	if bad := c.disagreements(t, prog); len(bad) != 0 {
		t.Fatalf("%s: the host's reader is not binwire: %q", c.name, slices.Sorted(maps.Keys(bad)))
	}
	s := ppcSet{name: c.name, lines: linesText(c.reqs)}
	s.want = ranOn(t, prog, s.lines)
	answered, err := bindiff.Parse(strings.NewReader(s.want.out))
	if err != nil || s.want.code != 0 || len(answered) == 0 || len(answered) != len(c.want) {
		t.Fatalf("%s: the host answers %d of %d files, exit %d: %v\n%s", c.name, len(answered), len(c.want), s.want.code, err, s.want.err)
	}
	s.answers = len(answered)
	return s
}

// ppcBigEndian builds the drivers of the data emits of sets' packages for the interpreter, in each variant, and fails
// where one does not print what the host's prints, byte for byte.
func ppcBigEndian(t *testing.T, b *dataBuild, host driven, sets []corpus) {
	t.Helper()
	names := make([]string, len(sets))
	hosted := make([]ppcSet, len(sets))
	read := 0
	for i, c := range sets {
		names[i], hosted[i] = c.name, ppcHosted(t, host.progs[c.name], c)
		read += hosted[i].answers
	}
	files, sources := b.driverFiles(t, names)
	bld := newPPCBuild(t, names, files, sources)
	level := map[string]string{} // the last large-table build's objects, one level each
	for _, v := range ppc.Variants() {
		t.Run(v.Name, func(t *testing.T) {
			start := time.Now()
			units := bld.all()
			small := v.Flags[len(v.Flags)-1] == ppc.SmallTable
			if small {
				units = slices.DeleteFunc(units, func(s string) bool { return !strings.HasSuffix(s, ppcRuntime) })
			}
			objects := bld.objects(t, units, v.Flags)
			if small {
				rebuilt := objects
				objects = maps.Clone(level)
				maps.Copy(objects, rebuilt)
			} else {
				level = objects
			}
			compiled := time.Since(start)
			var steps uint64
			for _, s := range hosted {
				got, n, err := ppcRan(bld.program(t, s.name, s.name, objects), s.lines)
				if err != nil {
					t.Fatalf("%s: %v\n%s", s.name, err, got.err)
				}
				steps += n
				ppcSame(t, got, s.want)
			}
			t.Logf("%d files, %d steps, compiled in %v, total %v", read, steps, compiled, time.Since(start))
		})
	}
}

// CODEGEN.md §8a.12 CBR-10, ADR-0031 §5.4, §9.2 BE-RUN: a few generated functions are reached by no set (73 in a coverage run), each through a runtime helper tested elsewhere.
func TestCBinReadBigEndian(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	sets := make([]corpus, len(readNames))
	for i, name := range readNames {
		sets[i] = b.corpus(t, name, ppcAsked(t, b, name))
	}
	ppcBigEndian(t, b, dataDrivers(t)[1], sets) // [1]: clang at -O2
}

// ppcSnapshot is what the driver of the snapshot of name reads: each value's good file and, under config.All, the lines of
// TestCBinDriverSnapshot.
func ppcSnapshot(t *testing.T, b *dataBuild, name string) corpus {
	t.Helper()
	var l *lines
	if config.All() {
		l = b.snapshotLines(t, name)
	} else {
		l = b.linesOf(t, name)
		for i := range l.values {
			l.add(t, l.file(i).name, i, nil)
		}
	}
	c := corpus{name: name, reqs: l.reqs, want: l.want}
	for _, n := range l.names {
		c.asks = append(c.asks, asked{name: n})
	}
	return c
}

// CODEGEN.md §8a.12 CBR-14, ADR-0031 §9.2 BE-RUN
func TestCBinSnapshotBigEndian(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	sets := make([]corpus, len(snapNames))
	for i, name := range snapNames {
		sets[i] = ppcSnapshot(t, b, name)
	}
	ppcBigEndian(t, b, snapsDrivers(t)[1], sets)
}

// BINARY.md §11, ADR-0031 §9.2 BE-RUN: under config.All alone.
func TestCBinVectorsBigEndian(t *testing.T) {
	t.Parallel()
	if !config.All() {
		t.Skip("the vectors run under " + config.AllEnv)
	}
	b := vectorsProject(t)
	names := slices.Sorted(maps.Keys(vectorValues))
	sets, _ := vectorSets(t, b, names)
	ppcBigEndian(t, b, b.vectorDrivers(t, names)[1], sets)
}

// with is objects with the object of source replaced.
func with(objects map[string]string, source, object string) map[string]string {
	out := maps.Clone(objects)
	out[source] = object
	return out
}
