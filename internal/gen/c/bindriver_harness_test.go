package cgen_test

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// driven are the programs of a project's generated data drivers by package, built one way: its name, the row and the flags, and the directory of the files and the objects.
type driven struct {
	name  string
	row   cc.Row
	flags []string
	dir   string
	progs map[string]string
}

// The programs of each project's drivers, built once per run (ADR-0031 §5.2): by gcc and by clang at -O2, then by gcc with sanitized.
var dataDriven, vectorsDriven, snapsDriven memo.Memo[[]driven]

// dataDrivers are those of the data fixtures; the readers under sanitized are sharedProgram's.
func dataDrivers(t *testing.T) []driven {
	t.Helper()
	b := dataProject(t)
	return dataDriven.Get(t, "the data fixtures' drivers", func() []driven {
		return b.drivers(t, readNames, "data", compiled{sanitized, filepath.Dir(sharedProgram(t))})
	})
}

// snapsDrivers are those of the snapshot fixtures; the readers under sanitized are snapshotProgram's.
func snapsDrivers(t *testing.T) []driven {
	t.Helper()
	b := snapsProject(t)
	return snapsDriven.Get(t, "the snapshot fixtures' drivers", func() []driven {
		return b.drivers(t, snapNames, "snaps", compiled{sanitized, filepath.Dir(snapshotProgram(t))})
	})
}

// compiled is where a program is compiled, and the flags beside its row's.
type compiled struct {
	flags []string
	dir   string
}

// drivers builds names' drivers in directories named after what, and under sanitizers as last says.
func (b *dataBuild) drivers(t *testing.T, names []string, what string, last compiled) []driven {
	t.Helper()
	files, sources := b.driverFiles(t, names)
	rows := hostedC99(t)
	var out []driven
	for _, row := range rows {
		out = append(out, driven{name: row.Name, row: row, flags: []string{"-O2"}, dir: filepath.Join(kept, what+"-"+row.Name)})
	}
	out = append(out, driven{name: "sanitized", row: rows[0], flags: last.flags, dir: last.dir})
	for i := range out {
		out[i].build(t, files, sources)
	}
	return out
}

// driverFiles are the project's C and the generated driver of each of names, and the sources each one's program links: the driver first, the runtime once, its package's reader and those of the packages it imports.
func (b *dataBuild) driverFiles(t *testing.T, names []string) (files map[string][]byte, sources map[string][]string) {
	t.Helper()
	files, sources = maps.Clone(b.c), map[string][]string{}
	for _, name := range names {
		p := b.pkg(t, name)
		made, err := cgen.DriverSource(p, cEmit(p))
		if err != nil || len(made) != 1 {
			t.Fatalf("%s: DriverSource wrote %d files: %v", name, len(made), err)
		}
		again, err := cgen.DriverSource(p, cEmit(p))
		if err != nil || !bytes.Equal(made[0].Content, again[0].Content) {
			t.Errorf("%s: DriverSource differs between two runs: %v", name, err)
		}
		files[name+"/"+made[0].Path] = made[0].Content
		sources[name] = b.readers(t, name, []string{name + "/" + made[0].Path, names[0] + "/" + binRuntime + "c"})
	}
	return files, sources
}

// readers are met, then the .gen.c of package name and of those it imports, directly or not, met does not hold.
func (b *dataBuild) readers(t *testing.T, name string, met []string) []string {
	t.Helper()
	src := name + "/" + name + ".gen.c"
	if _, ok := b.c[src]; !ok || slices.Contains(met, src) {
		return met
	}
	met = append(met, src)
	for _, imp := range b.pkg(t, name).Imports {
		met = b.readers(t, imp.Name, met)
	}
	return met
}

// build writes files, compiles each of sources once, but those whose object another program left in d.dir, and links d's programs.
func (d *driven) build(t *testing.T, files map[string][]byte, sources map[string][]string) {
	t.Helper()
	writeInto(t, d.dir, files)
	all := slices.Compact(slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Values(sources))...))))
	all = slices.DeleteFunc(all, func(src string) bool {
		_, err := os.Stat(filepath.Join(d.dir, src+".o"))
		return err == nil
	})
	each.Row(t, all, func(src string) string { return d.name + " " + src }, func(t *testing.T, _ int, src string) {
		cc.Object(t, d.dir, d.row, src, d.flags...)
	})
	if t.Failed() {
		t.FailNow()
	}
	d.progs = map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		d.progs[name] = d.linked(t, d.dir, name+".prog", sources[name])
	}
}

// linked is the program prog of dir made of the objects of sources, d's but for those of dir.
func (d *driven) linked(t *testing.T, dir, prog string, sources []string) string {
	t.Helper()
	args := slices.Clone(d.flags)
	for _, src := range sources {
		obj := filepath.Join(dir, src+".o")
		if _, err := os.Stat(obj); err != nil {
			obj = filepath.Join(d.dir, src+".o")
		}
		args = append(args, obj)
	}
	cmd := exec.Command(d.row.Compiler, append(args, "-o", prog)...)
	cmd.Dir = dir
	if out, err := cxx.Compile(cmd); err != nil {
		t.Fatalf("%s: link %s: %v\n%s", d.name, prog, err, out)
	}
	return filepath.Join(dir, prog)
}

// plant is a text of one of a project's files, met first there, replaced by another.
type plant struct{ file, from, to string }

// planted is package name's program built as d's with one plant in its files.
func (d *driven) planted(t *testing.T, b *dataBuild, name string, p plant) string {
	t.Helper()
	files, sources := b.driverFiles(t, []string{name})
	if !bytes.Contains(files[p.file], []byte(p.from)) {
		t.Fatalf("%s does not hold %q", p.file, p.from)
	}
	files[p.file] = bytes.Replace(files[p.file], []byte(p.from), []byte(p.to), 1)
	dir := t.TempDir()
	writeInto(t, dir, files)
	for _, src := range sources[name] {
		if src == p.file || strings.HasSuffix(src, "/"+binRuntime+"c") {
			cc.Object(t, dir, d.row, src, d.flags...)
		}
	}
	return d.linked(t, dir, name+".prog", sources[name])
}

// corpus is what the driver of package name reads: files, the requests naming them, and binwire's verdict of each, holding what the package's reader holds.
type corpus struct {
	name string
	asks []asked
	reqs []bindiff.Request
	want []bindiff.Result
}

// corpus writes asks, the files of package name's values, each in a file of its own.
func (b *dataBuild) corpus(t *testing.T, name string, asks []asked) corpus {
	t.Helper()
	dir, held := t.TempDir(), heldBy(b.pkgs, b.pkg(t, name))
	c := corpus{name: name, asks: asks}
	for i, a := range asks {
		r, err := bindiff.Reference(a.p, a.v, a.bytes, binwire.Strict, held)
		if err != nil {
			t.Fatalf("%s: %v", a.name, err)
		}
		r.Path = dataFile(t, dir, i, a.bytes)
		c.reqs, c.want = append(c.reqs, bindiff.Request{Value: a.v.Name, Path: r.Path}), append(c.want, r)
	}
	return c
}

// dataFile writes file as the i-th data file of dir.
func dataFile(t *testing.T, dir string, i int, file []byte) string {
	t.Helper()
	path := filepath.Join(dir, strconv.Itoa(i)+binExt)
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// disagreements says, by name, on which files of c prog does not print what binwire says, byte for byte.
func (c corpus) disagreements(t *testing.T, prog string) map[string]string {
	t.Helper()
	got, err := bindiff.Run(exec.Command(prog), c.reqs)
	if err != nil {
		t.Fatalf("%s: %v", c.name, err)
	}
	out := map[string]string{}
	for i, r := range got {
		if !bindiff.Agree(r, c.want[i]) {
			out[c.asks[i].name] = fmt.Sprintf("driver  %.300s\nbinwire %.300s", r.Text(), c.want[i].Text())
		}
	}
	return out
}

// linesText are the lines asking for reqs, as bindiff.Run writes them, for a mode whose output is not verdicts.
func linesText(reqs []bindiff.Request) string {
	var out strings.Builder
	for _, r := range reqs {
		out.WriteString(strings.TrimSuffix(r.Value+" "+r.Path+" "+r.With, " ") + "\n")
	}
	return out.String()
}

// ran is what a driver gave on the lines of its stdin: both outputs and its exit code.
type ran struct {
	out, err string
	code     int
}

// ranOn runs prog with args on lines.
func ranOn(t *testing.T, prog, lines string, args ...string) ran {
	t.Helper()
	return ranIn(t, nil, prog, lines, args...)
}

// ranIn is ranOn with env added to the environment.
func ranIn(t *testing.T, env []string, prog, lines string, args ...string) ran {
	t.Helper()
	var out, stderr bytes.Buffer
	cmd := exec.Command(prog, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(lines), &out, &stderr
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return ran{out.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}
