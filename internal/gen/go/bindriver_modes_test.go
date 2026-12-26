package gogen_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdAllProject is the differential's project, whose package all holds every form of value.
func bdAllProject(t *testing.T) (*bdBuilt, bdProject) {
	t.Helper()
	return bdBuild(t, bdProjects[0]), bdProjects[0]
}

// ADR-0028 §9.6 Decision 1, §10.4 B2: in `walk` mode the driver reads every field of each accepted file and prints nothing; a refused file exits 1 with its text on stderr; in any mode an unreadable file or a line with no path exits 1, and an unknown mode exits 2, each with the text errors.go names.
func TestBinDriverWalk(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	exe := bdExeOf(t, b, "all")
	good := bdGood(t, b, "all")
	in, _ := bdInput(t, good)
	if o := bdExec(t, exe, in, "walk"); o.out != "" || o.err != "" || o.status != 0 {
		t.Errorf("walk of the good files: %+v", o)
	}
	cut := []diffFile{{"rows", "cut", good[0].file[:len(good[0].file)-1]}}
	cutIn, paths := bdInput(t, cut)
	if o := bdExec(t, exe, cutIn, "walk"); o.out != "" || o.status != 1 || !strings.HasPrefix(o.err, paths[0]+": rows.cbin: ") {
		t.Errorf("walk of a refused file: %+v", o)
	}
	missing := filepath.Join(t.TempDir(), "no", "such", "file.cbin")
	stops := []struct {
		name, in string
		mode     []string
		status   int
		err      string
	}{
		{"walk of an unreadable file", "rows " + missing + "\n", []string{"walk"}, 1, missing + ": " + gogen.DriverUnreadText + "\n"},
		{"dump of an unreadable file", "rows " + missing + "\n", nil, 1, missing + ": " + gogen.DriverUnreadText + "\n"},
		{"alloc of an unreadable file", "rows " + missing + "\n", []string{"alloc"}, 1, missing + ": " + gogen.DriverUnreadText + "\n"},
		{"a line with no path", "rows\n", nil, 1, "rows: " + gogen.DriverNoPathText + "\n"},
		{"an unknown mode", "", []string{"dump"}, 2, gogen.DriverModeText + "dump\n"},
	}
	for _, s := range stops {
		if o := bdExec(t, exe, s.in, s.mode...); o.out != "" || o.status != s.status || o.err != s.err {
			t.Errorf("%s: %+v, want status %d and %q", s.name, o, s.status, s.err)
		}
	}
	unknown := "nothing " + paths[0] + "\n"
	if o := bdExec(t, exe, unknown); o.status != 0 || o.out != "== "+paths[0]+"\nERR "+gogen.DriverUnknownText+"nothing\n" || o.err != "" {
		t.Errorf("dump of an unknown value: %+v", o)
	}
	if o := bdExec(t, exe, unknown, "walk"); o.status != 1 || o.out != "" || o.err != paths[0]+": "+gogen.DriverUnknownText+"nothing\n" {
		t.Errorf("walk of an unknown value: %+v", o)
	}
}

// ADR-0028 §10.4 B2: walk reads, and only reads. Built so that a getter panics, walk dies on the first file that holds the field (a walk that read nothing would not); built so that formatting a String panics, walk of a file holding strings goes on where the dump mode dies.
func TestBinDriverWalkReads(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	in, _ := bdInput(t, bdGood(t, b, "all")[:1])
	getter := bdPlanted(t, b, "all", bdReplace("go/all/all.gen.go", "func (self *Scalars) I8() int8 { return self.i8 }", "func (self *Scalars) I8() int8 { panic(1) }"))
	if o := bdExec(t, getter, in, "walk"); o.status == 0 {
		t.Errorf("walk read no field i8: %+v", o)
	}
	format := bdPlanted(t, b, "all", bdReplace(bdDriverFile("all"), "o.buf = append(o.buf, 's')", "panic(1)"))
	if o := bdExec(t, format, in, "walk"); o.status != 0 || o.out != "" {
		t.Errorf("walk formatted a String: %+v", o)
	}
	if o := bdExec(t, format, in); o.status == 0 {
		t.Errorf("the dump did not format the String the plant stops: %+v", o)
	}
}

// bdLookups is every lookup of the driver's address rule, which a plant makes panic: a table's or keyed list's Find, a coded table's Get and FindBy<code>.
var bdLookups = regexp.MustCompile(`c\.(Find\w*|Get)\(`)

// ADR-0028 §10.4 B2, B7: walk does no lookup of the address rule (a Find per row would make the walk n log n). Built so that each lookup panics, walk reads a table, a coded table and a keyed list to the end where the dump mode dies on each.
func TestBinDriverWalkNoAddress(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	plant := bdPlant{bdDriverFile("all"), func(text string) string {
		return bdLookups.ReplaceAllString(text, "abort(c).$1(") + "\nfunc abort[T any](c T) T { panic(1) }\n"
	}}
	exe := bdPlanted(t, b, "all", plant)
	for _, f := range []diffFile{bdFileOf(t, b, "all", "rows"), bdFileOf(t, b, "all", "nums"), bdFileOf(t, b, "all", "medals")} {
		in, _ := bdInput(t, []diffFile{f})
		if o := bdExec(t, exe, in, "walk"); o.status != 0 || o.out != "" || o.err != "" {
			t.Errorf("%s: walk looked a row up: %+v", f.value, o)
		}
		if o := bdExec(t, exe, in); o.status == 0 {
			t.Errorf("%s: the dump mode made no lookup the plant stops: %+v", f.value, o)
		}
	}
}

// bdFileOf is the good file of value name of package pkg.
func bdFileOf(t *testing.T, b *bdBuilt, pkg, name string) diffFile {
	t.Helper()
	return diffFile{name, "as built", bdValue(t, b.d, pkg, name).file}
}

// bdBound is n × S of a file of value v of package pkg, S the constant its module exports (CODEGEN.md §5.9, BINARY.md §7).
func bdBound(t *testing.T, b *bdBuilt, p *ir.Package, f diffFile) uint64 {
	t.Helper()
	e := bdGoEmit(p)
	module := b.d.files[strings.TrimPrefix(e.Out, outRoot)+"/"+e.GoPackage+".gen.go"]
	name := ir.PlanGoNames(p, e).AllocName(bdValue(t, b.d, p.Name, f.value).v)
	m := regexp.MustCompile(`const ` + name + ` = ([0-9]+)`).FindSubmatch(module)
	if m == nil {
		t.Fatalf("the module exports no %s", name)
	}
	perByte, _ := strconv.Atoi(string(m[1]))
	return uint64(len(f.file) * perByte)
}

// bdCalls are the allocations a file's Open made and those its read made: a `mallocs` line of stderr.
type bdCalls struct{ opened, read int }

// bdAlloc runs the alloc mode of exe on files, the first its warm-up: each file's block and the `mallocs` lines of stderr.
func bdAlloc(t *testing.T, exe string, files []diffFile) (blocks []bindiff.Alloc, calls []bdCalls) {
	t.Helper()
	in, paths := bdInput(t, files)
	o := bdExec(t, exe, in, "alloc")
	if o.status != 0 {
		t.Fatalf("alloc: %+v", o)
	}
	blocks, err := bindiff.ParseAlloc(strings.NewReader(o.out))
	if err != nil || len(blocks) != len(files) {
		t.Fatalf("%d alloc blocks for %d files: %v", len(blocks), len(files), err)
	}
	for i, blk := range blocks {
		if blk.Path != paths[i] {
			t.Fatalf("block %d is of %s, not %s", i, blk.Path, paths[i])
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(o.err), "\n") {
		var c bdCalls
		if _, err := fmt.Sscanf(line, "mallocs %d %d", &c.opened, &c.read); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		calls = append(calls, c)
	}
	return blocks, calls
}

// bdAllocRun is one alloc run of a value's files, the first its warm-up: its blocks, its `mallocs` lines, and what judges them.
type bdAllocRun struct {
	b       *bdBuilt
	x       *differential
	exe     string
	files   []diffFile
	blocks  []bindiff.Alloc
	mallocs []bdCalls
}

// bdAllocAttempts is how many times the alloc mode measures a file: a loaded machine adds allocations of its own to runtime.MemStats, so the least of the attempts is the file's (as testdata/binread/drvq/main.go measures).
const bdAllocAttempts = 3

// bdAllocAgain is how many times a file past its bound is measured again after the warm-up in a process of its own (as golden's allocWithin): the runtime allocates now and then beside a reader, and an excess that depends on the files opened before is measured alone and passes.
const bdAllocAgain = 2

// bdRemeasured is blk's bytes, or, past most, those of file i measured again, up to bdAllocAgain times, until within most; a verdict other than blk's is an error.
func bdRemeasured(i int, most uint64, blk bindiff.Alloc, measure func() bindiff.Alloc) (uint64, error) {
	bytes := blk.Bytes
	for again := 0; bytes > most && again < bdAllocAgain; again++ {
		got := measure()
		if got.OK != blk.OK || got.Err != blk.Err {
			return bytes, fmt.Errorf(bdVerdictChanged, i, blk.OK, blk.Err, got.OK, got.Err)
		}
		bytes = got.Bytes
	}
	return bytes, nil
}

// BINARY.md §6 (one verdict per bytes), §7: a file past its bound once is judged by a run of its own, whose verdict must be the same; one past it every time still fails.
func TestBdRemeasured(t *testing.T) {
	const bound = 512
	for _, c := range []struct {
		name  string
		first uint64
		later []uint64
		want  uint64
		runs  int
		// refused is the run again that gives another verdict, 0 for none.
		refused int
	}{
		{"within", 300, nil, 300, 0, 0},
		{"noise once", 5624, []uint64{300}, 300, 1, 0},
		{"noise twice", 5624, []uint64{5000, 300}, 300, 2, 0},
		{"past every time", 5624, []uint64{5000, 4000, 300}, 4000, bdAllocAgain, 0},
		{"refused when alone", 5624, []uint64{300}, 5624, 1, 1},
		{"refused the second time", 5624, []uint64{5000, 300}, 5000, 2, 2},
	} {
		runs := 0
		got, err := bdRemeasured(1, bound, bindiff.Alloc{OK: true, Bytes: c.first}, func() bindiff.Alloc {
			runs++
			return bindiff.Alloc{OK: runs != c.refused, Bytes: c.later[runs-1]}
		})
		if got != c.want || runs != c.runs || (err != nil) != (c.refused != 0) {
			t.Errorf("%s: %d bytes in %d runs again, %v, want %d in %d", c.name, got, runs, err, c.want, c.runs)
		}
	}
}

// bdVerdictChanged reports a reader whose verdict on file i differs between two runs of the same bytes.
const bdVerdictChanged = "file %d: verdict %v %q, then %v %q in a later attempt"

// bdLeastAlloc is measure's blocks and calls of its first attempt, each block's Bytes and each read's calls lowered to the least of bdAllocAttempts attempts, since Go's runtime allocates now and then by itself (5 times when it starts a thread): what allocates in every attempt keeps its overshoot.
func bdLeastAlloc(measure func() ([]bindiff.Alloc, []bdCalls)) ([]bindiff.Alloc, []bdCalls, error) {
	blocks, calls := measure()
	for range bdAllocAttempts - 1 {
		again, more := measure()
		for i := range blocks {
			if again[i].OK != blocks[i].OK || again[i].Err != blocks[i].Err {
				return blocks, calls, fmt.Errorf(bdVerdictChanged, i, blocks[i].OK, blocks[i].Err, again[i].OK, again[i].Err)
			}
			blocks[i].Bytes = min(blocks[i].Bytes, again[i].Bytes)
		}
		for i := range min(len(calls), len(more)) {
			calls[i].read = min(calls[i].read, more[i].read)
		}
	}
	return blocks, calls, nil
}

// BINARY.md §6 (one verdict per bytes), §7: a reader whose verdict changes between attempts is an error, not a least.
func TestBdLeastAllocVerdict(t *testing.T) {
	n := 0
	_, _, err := bdLeastAlloc(func() ([]bindiff.Alloc, []bdCalls) {
		n++
		return []bindiff.Alloc{{OK: n == 1, Err: "x"}}, []bdCalls{{}}
	})
	if err == nil {
		t.Error("a verdict changing between attempts was accepted")
	}
}

// BINARY.md §7 (n × S, measured by runtime.MemStats), ADR-0028 §10.4 B4: one noisy attempt does not fail a file, and a file past its bound, or a read that allocates, in every attempt keeps the least overshoot, so it still fails.
func TestBdLeastAlloc(t *testing.T) {
	const bound = 512
	for _, c := range []struct {
		name  string
		bytes []uint64
		want  uint64
		reads [bdAllocAttempts]int
		read  int
	}{
		{"one noisy attempt", []uint64{5624, 300, 5000}, 300, [bdAllocAttempts]int{5, 0, 0}, 0},
		{"the first attempt is the quiet one", []uint64{300, 5624, 5000}, 300, [bdAllocAttempts]int{0, 5, 0}, 0},
		{"every attempt past the bound", []uint64{5624, 4000, 5000}, 4000, [bdAllocAttempts]int{6, 1, 1}, 1},
	} {
		n := 0
		blocks, calls, err := bdLeastAlloc(func() ([]bindiff.Alloc, []bdCalls) {
			n++
			return []bindiff.Alloc{{Bytes: c.bytes[n-1], OK: true}}, []bdCalls{{read: c.reads[n-1]}}
		})
		if err != nil || n != bdAllocAttempts || blocks[0].Bytes != c.want || (blocks[0].Bytes > bound) != (c.want > bound) || calls[0].read != c.read {
			t.Errorf("%s: %d attempts, got %d bytes and %d calls, want %d and %d", c.name, n, blocks[0].Bytes, calls[0].read, c.want, c.read)
		}
	}
}

// bdAllocOf runs the alloc mode of exe over the good file, again and the files of value v of package pkg: the warm-up is the first.
func bdAllocOf(t *testing.T, b *bdBuilt, x *differential, exe string, files []diffFile) bdAllocRun {
	t.Helper()
	files = append(files[:1:1], files...)
	blocks, mallocs, err := bdLeastAlloc(func() ([]bindiff.Alloc, []bdCalls) { return bdAlloc(t, exe, files) })
	if err != nil {
		t.Fatal(err)
	}
	return bdAllocRun{b, x, exe, files, blocks, mallocs}
}

// problems are what is wrong with the run: of each file but the warm-up, a verdict binwire does not give or more than n × S bytes (and the rendering of a refusal); of each file, an allocation between the end of Open and the end of the walk, which reads through getters that return what Open built; of the good file, which follows the warm-up, no bytes or no allocations in Open.
func (r bdAllocRun) problems(t *testing.T) []string {
	t.Helper()
	var out []string
	if len(r.mallocs) != len(r.files) {
		return append(out, fmt.Sprintf("%d mallocs lines for %d files", len(r.mallocs), len(r.files)))
	}
	for i := 1; i < len(r.files); i++ {
		f, blk := r.files[i], r.blocks[i]
		want, _ := r.x.expected(t, f)
		if blk.OK != want.OK || blk.Err != want.Err {
			out = append(out, fmt.Sprintf("%s %s: alloc says %+v, binwire %s", f.value, f.name, blk, want.Text()))
		}
		most := bdBound(t, r.b, r.x.p, f)
		if !blk.OK {
			most += refusalCopies*uint64(len(blk.Err)) + refusalArgs
		}
		bytes, err := bdRemeasured(i, most, blk, func() bindiff.Alloc {
			alone, _ := bdAlloc(t, r.exe, []diffFile{r.files[0], f})
			return alone[len(alone)-1]
		})
		if err != nil {
			out = append(out, fmt.Sprintf("%s %s: %v", f.value, f.name, err))
		}
		if blk.Bytes = bytes; blk.Bytes > most {
			out = append(out, fmt.Sprintf("%s %s: %d bytes allocated, past n × S plus a refusal's rendering = %d", f.value, f.name, blk.Bytes, most))
		}
	}
	for i, c := range r.mallocs {
		if c.read != 0 {
			out = append(out, fmt.Sprintf("%s %s: the read allocated %d times between the end of Open and the end of the walk", r.files[i].value, r.files[i].name, c.read))
		}
	}
	if r.blocks[1].Bytes == 0 || r.mallocs[1].opened == 0 {
		out = append(out, fmt.Sprintf("%s: the good file allocated %d bytes in %d calls of Open: the counter is dead", r.files[1].value, r.blocks[1].Bytes, r.mallocs[1].opened))
	}
	return out
}

// bdValueFiles are the good file, the directed hostile files and the mutants of each value of package pkg, by value.
func bdValueFiles(t *testing.T, b *bdBuilt, pkg string) map[string][]diffFile {
	t.Helper()
	byValue := map[string][]diffFile{}
	for _, f := range bdFiles(t, b, pkg, bdMutants) {
		byValue[f.value] = append(byValue[f.value], f)
	}
	return byValue
}

// ADR-0028 §9.5, §9.6 Decision 1, §10.4 B4; BINARY.md §7: in `alloc` mode the first file is the warm-up; each file prints its status and `alloc <bytes>`, the bytes runtime.MemStats counted over Open and the read, at most n × <V>AllocPerByte, and when the file is refused what rendering its text allocates beside it (twice the text, and its arguments, as TestBinAllocBound allows), for the good file, the directed hostile set and the mutants of each value of every project, and the verdict of binwire's; stderr holds one `mallocs <calls in Open> <calls in the read>` line per file, some in Open for a good file and none in the read of any (ADR-0028 §10.4 B2, B4).
func TestBinDriverAlloc(t *testing.T) {
	t.Parallel()
	for _, pr := range bdProjects {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdBuild(t, pr)
			for _, pkg := range bdPackages(b.d) {
				x, exe := bdDifferential(t, b, pkg), bdExeOf(t, b, pkg)
				byValue := bdValueFiles(t, b, pkg)
				for _, v := range bdEmitted(b.d.pkgs[pkg]) {
					for _, problem := range bdAllocOf(t, b, x, exe, byValue[v.Name]).problems(t) {
						t.Errorf("%s: %s", pkg, problem)
					}
				}
			}
		})
	}
}

// bdAllocPlants are a dead counter and a reader that allocates what its file's length cannot bound: built so, the alloc run of rows of package all must fail its bound or its counter.
var bdAllocPlants = []struct {
	name  string
	plant bdPlant
}{
	{"a dead counter", bdReplace(bdDriverFile("all"), "after.TotalAlloc - before.TotalAlloc", "0")},
	{"a leak of 4096 bytes a byte", bdReplace("go/all/all.gen.go", "func openRows(label string, b []byte) (*Rows, error) {", "var leak []byte\n\nfunc openRows(label string, b []byte) (*Rows, error) {\n\tleak = make([]byte, len(b)*4096)")},
}

// ADR-0028 §10.4 B4: the allocation bound has teeth: a counter that counts nothing and a reader whose allocation outgrows n × S are failed on the good file of rows.
func TestBinDriverAllocPlanted(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	for _, p := range bdAllocPlants {
		t.Run(strings.ReplaceAll(p.name, " ", "_"), func(t *testing.T) {
			t.Parallel()
			exe := bdPlanted(t, b, "all", p.plant)
			files := []diffFile{bdFileOf(t, b, "all", "rows")}
			if len(bdAllocOf(t, b, bdDifferential(t, b, "all"), exe, files).problems(t)) == 0 {
				t.Errorf("%s passed the bound", p.name)
			}
		})
	}
}

// ADR-0028 §9.5, §9.6 Decision 1: the warm-up of `alloc` must be accepted: a refused or a missing first file exits 1 with its text on stderr and prints nothing.
func TestBinDriverAllocWarmUp(t *testing.T) {
	t.Parallel()
	b, _ := bdAllProject(t)
	exe := bdExeOf(t, b, "all")
	good := bdFileOf(t, b, "all", "rows")
	cut := diffFile{"rows", "cut", good.file[:len(good.file)-1]}
	in, paths := bdInput(t, []diffFile{cut, good})
	if o := bdExec(t, exe, in, "alloc"); o.status != 1 || o.out != "" || !strings.HasPrefix(o.err, paths[0]+": rows.cbin: ") {
		t.Errorf("a refused warm-up: %+v", o)
	}
	missing := filepath.Join(t.TempDir(), "no", "file.cbin")
	if o := bdExec(t, exe, "rows "+missing+"\n", "alloc"); o.status != 1 || o.out != "" || o.err != missing+": "+gogen.DriverUnreadText+"\n" {
		t.Errorf("a missing warm-up: %+v", o)
	}
}
