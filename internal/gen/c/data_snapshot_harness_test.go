package cgen_test

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The snapshot fixtures (CODEGEN.md §8a.12 CBR-14), a project of their own: chained, lists keyed by refs into another of its values; crossed, two whose refs name each other wherever a ref stands; paths, two values that take no scratch; solo, one beside others no snapshot holds; snaps, one of every kind; realm, whose table they name.
const (
	snapsDir                       = "testdata/snaps"
	pathsName, soloName, snapsName = "paths", "solo", "snaps"
	chainedName, realmName         = "chained", "realm"
	crossedName                    = "crossed"
	// together is what a request names in place of a value, for a package's snapshot; lostFile is the length of a NULL file in a request (testdata/drivers/data_snapshot.c.txt).
	together = "snapshot"
	lostFile = math.MaxUint32
)

// snapNames are the fixtures with a snapshot, in name order.
var snapNames = []string{chainedName, crossedName, pathsName, snapsName, soloName}

var (
	snapsBuilt           memo.Memo[*dataBuild]
	snapsProg, snapsRead memo.Memo[string]
)

// snapsProject is the snapshot fixtures' build, made once per run.
func snapsProject(t *testing.T) *dataBuild {
	t.Helper()
	return snapsBuilt.Get(t, "the snapshot fixtures' build", func() *dataBuild { return built(t, fixture.Project(t, snapsDir)) })
}

// snapshotProgram is the C program opening every snapshot, and its packages' other values, built once per run with sanitized.
func snapshotProgram(t *testing.T) string {
	t.Helper()
	b := snapsProject(t)
	return snapsProg.Get(t, "the snapshot program", func() string {
		files, sources := b.driver(t, snapNames)
		return cProgram{filepath.Join(kept, "snaps"), sanitized, files, sources}.linked(t)
	})
}

// referenceProgram is the C++ program loading the same snapshots, the reference of their order, their texts and the file a refusal names.
func referenceProgram(t *testing.T) string {
	t.Helper()
	b := snapsProject(t)
	return snapsRead.Get(t, "the C++ snapshot program", func() string {
		files, sources := map[string][]byte{}, []string{"main.cpp"}
		var includes, rows strings.Builder
		for _, name := range append([]string{realmName}, snapNames...) {
			p := b.pkg(t, name)
			i := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetCpp })
			made, err := cppgen.Generate(p, p.Emits[i])
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range made {
				full := name + "/" + f.Path
				files[full] = f.Content
				if strings.HasSuffix(full, ".cpp") {
					sources = append(sources, full)
				}
			}
			if name == realmName {
				continue
			}
			fmt.Fprintf(&includes, "#include \"%[1]s/%[1]s.gen.h\"\n", name)
			fmt.Fprintf(&rows, "        {\"%s\", {{", name)
			for _, v := range reloaded(t, p) {
				fmt.Fprintf(&rows, "\"%s\", ", v.Name)
			}
			fmt.Fprintf(&rows, "}, &Loaded<cs::%s::%sSnapshot>}},\n", name, strings.ToUpper(name[:1])+name[1:])
		}
		files["main.cpp"] = []byte(driver(t, "data_snapshot.cpp", includes.String(), rows.String()))
		dir := filepath.Join(kept, "snaps_cpp")
		writeInto(t, dir, files)
		return cxxLinked(t, dir, sources)
	})
}

// cxxLinked is the C++ program of sources, below dir, by the first compiler found.
func cxxLinked(t *testing.T, dir string, sources []string) string {
	t.Helper()
	compilers, include := cxx.Toolchain(t)
	flags := append(slices.Clone(cxx.Flags), "-O1", "-I", include, "-I", dir)
	objs := make([]string, len(sources))
	each.Row(t, sources, func(s string) string { return s }, func(t *testing.T, i int, src string) {
		objs[i] = src + ".o"
		cmd := exec.Command(compilers[0], append(slices.Clone(flags), "-c", "-o", objs[i], src)...)
		cmd.Dir = dir
		if out, err := cxx.Compile(cmd); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})
	link := exec.Command(compilers[0], slices.Concat(flags, objs, []string{"-o", "prog"})...)
	link.Dir = dir
	if out, err := cxx.Compile(link); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
	return filepath.Join(dir, "prog")
}

// reloaded are the values p's snapshot opens, in its order.
func reloaded(t *testing.T, p *ir.Package) []*ir.Value {
	t.Helper()
	return ir.PlanCNames(p, cEmit(p)).SnapshotValues()
}

// opens is how many opens p's reader has: one of each value its emit writes, those that reload together in one.
func opens(t *testing.T, p *ir.Package) int {
	t.Helper()
	n := len(p.Values)
	if selected := cEmit(p).Values; selected != nil {
		n = len(selected)
	}
	return n - max(0, len(reloaded(t, p))-1)
}

// snapSubjects are the snapshot fixtures with a golden, under their own emit c.
func snapSubjects(t *testing.T) []subject {
	t.Helper()
	b := snapsProject(t)
	var out []subject
	for _, name := range []string{pathsName, soloName} {
		p := b.pkg(t, name)
		out = append(out, subject{p, cEmit(p)})
	}
	return out
}

// opening is what one snapshot is opened from: a name, its package, the values it opens in their order, and the bytes of each one's file, nil for a NULL one.
type opening struct {
	name   string
	p      *ir.Package
	values []*ir.Value
	files  [][]byte
}

// opening is that of package name's files as canon build wrote them.
func (b *dataBuild) opening(t *testing.T, name string) opening {
	t.Helper()
	p := b.pkg(t, name)
	o := opening{name: name, p: p, values: reloaded(t, p)}
	for _, v := range o.values {
		o.files = append(o.files, b.bins[name+"."+v.Name])
	}
	return o
}

// with is o with file i replaced.
func (o opening) with(name string, i int, file []byte) opening {
	o.name, o.files = o.name+", "+name, slices.Clone(o.files)
	o.files[i] = file
	return o
}

// file is file i of o, as a test of one value asks for it.
func (o opening) file(i int) asked {
	return asked{o.p.Name + "." + o.values[i].Name, o.p, o.values[i], o.files[i]}
}

// changed is o with cuts made in file i, and what they are called.
func (o opening) changed(t *testing.T, name string, i int, cuts ...change) opening {
	t.Helper()
	return o.with(name, i, changed(t, o.file(i), cuts))
}

// blob is o as a request holds it: the length of each file, then their bytes.
func (o opening) blob() []byte {
	var lens, all []byte
	for _, f := range o.files {
		n := uint32(len(f))
		if f == nil {
			n = lostFile
		}
		lens, all = binary.LittleEndian.AppendUint32(lens, n), append(all, f...)
	}
	return append(lens, all...)
}

// requests writes the blobs of asks into one pack and gives the lines asking for each.
func requests(t *testing.T, asks []opening) []bindiff.Request {
	t.Helper()
	pack := filepath.Join(t.TempDir(), "pack"+binExt)
	f, err := os.Create(pack)
	if err != nil {
		t.Fatal(err)
	}
	out, at := make([]bindiff.Request, 0, len(asks)), 0
	for _, o := range asks {
		blob := o.blob()
		if _, err := f.Write(blob); err != nil {
			t.Fatal(err)
		}
		out = append(out, bindiff.Request{Value: o.p.Name + "." + together, Path: fmt.Sprintf("%s#%d,%d", pack, at, len(blob))})
		at += len(blob)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}

// opened fails each of asks on which the C snapshot and the C++ one do not say the same thing, byte for byte, the file it names and the offset included, or whose rows the C one does not read as binwire dumps each file; it returns the C one's verdicts. Past manyAsks they go to judges processes at once.
func (b *dataBuild) opened(t *testing.T, asks []opening) []bindiff.Result {
	t.Helper()
	prog, reference := snapshotProgram(t), referenceProgram(t)
	n := len(asks)
	if n > manyAsks {
		n = (n + judges - 1) / judges
	}
	parts := slices.Collect(slices.Chunk(asks, n))
	out := make([][]bindiff.Result, len(parts))
	each.Row(t, parts, func(part []opening) string { return part[0].name }, func(t *testing.T, i int, part []opening) {
		reqs := requests(t, part)
		got, err := bindiff.Run(exec.Command(prog), reqs)
		if err != nil {
			t.Fatal(err)
		}
		want, err := bindiff.Run(exec.Command(reference, t.TempDir()), reqs)
		if err != nil {
			t.Fatal(err)
		}
		dumps := map[string]string{}
		for k, o := range part {
			if want[k].OK {
				want[k].Dump = b.dumped(t, o, dumps)
			}
			if !bindiff.Agree(got[k], want[k]) {
				t.Errorf("%s:\nC   %s\nC++ %s", o.name, got[k].Text(), want[k].Text())
			}
		}
		out[i] = got
	})
	return slices.Concat(out...)
}

// dumped is binwire's dump of each file of o, one after the other; met holds those made, by value and bytes.
func (b *dataBuild) dumped(t *testing.T, o opening, met map[string]string) string {
	t.Helper()
	all := ""
	for i := range o.files {
		a := o.file(i)
		key := a.name + string(a.bytes)
		if _, ok := met[key]; !ok {
			r, err := bindiff.Reference(a.p, a.v, a.bytes, binwire.Strict, heldBy(b.pkgs, a.p))
			if err != nil || !r.OK {
				t.Errorf("%s: binwire refuses %s, which the snapshots accept: %v %s", o.name, a.name, err, r.Err)
			}
			met[key] = r.Dump
		}
		all += met[key]
	}
	return all
}

// snapsEdited is the snapshot fixtures' project built again with one of its sources changed: in each of edits, the first text by the second.
func snapsEdited(t *testing.T, source string, edits ...[2]string) *dataBuild {
	t.Helper()
	dir := fixture.Project(t, snapsDir)
	file, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(source)))
	if err != nil {
		t.Fatal(err)
	}
	text := string(file)
	for _, e := range edits {
		if n := strings.Count(text, e[0]); n != 1 {
			t.Fatalf("%s holds %q %d times, want once", source, e[0], n)
		}
		text = strings.Replace(text, e[0], e[1], 1)
	}
	writeInto(t, dir, map[string][]byte{source: []byte(text)})
	return built(t, dir)
}

// CODEGEN.md §8a.12 CBR-14, CBR-12, §2.3: canon build accepts an emit c of mode data over @reload values and writes what Generate gives, the binary runtime beside it, and nothing else.
func TestSnapshotFiles(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	for _, name := range snapNames {
		p := b.pkg(t, name)
		files, err := cgen.Generate(p, cEmit(p))
		if err != nil {
			t.Fatal(err)
		}
		made := map[string][]byte{}
		for _, f := range files {
			made[name+"/"+f.Path] = f.Content
		}
		wrote := maps.Clone(b.c)
		maps.DeleteFunc(wrote, func(path string, _ []byte) bool { return !strings.HasPrefix(path, name+"/") })
		if !maps.EqualFunc(made, wrote, slices.Equal) {
			t.Errorf("%s is not canon build's", name)
		}
	}
}
