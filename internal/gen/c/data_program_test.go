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
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// sanitized are the flags of the program the data tests share: every read past a file's end, misaligned load, signed overflow and shift out of range stops it.
// No sanitized build here has -g, which writes its directory in the object and keeps it out of the compile cache; the libFuzzer build of binfuzz_test.go has it, and is not kept.
var sanitized = []string{"-O0", "-fsanitize=address,undefined", "-fno-sanitize-recover=all", "-fno-omit-frame-pointer"}

// kept is the directory of the programs the tests of this package share, removed when they end.
var (
	kept        string
	dataProgram memo.Memo[string]
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "canon-c-data-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	kept = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// writeInto writes files, by their path below dir.
func writeInto(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, files[name], 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// dataDriver are the sources of the program reading every value of names' data emits: the project's C, each package's part, the frame.
func (b *dataBuild) driver(t *testing.T, names []string) (files map[string][]byte, sources []string) {
	t.Helper()
	files = maps.Clone(b.c)
	var protos, calls strings.Builder
	for _, name := range names {
		p := b.pkg(t, name)
		text, err := cgen.DataDriverSource(p, cEmit(p))
		if err != nil {
			t.Fatal(err)
		}
		files[name+"/"+name+"_data.c"] = []byte(text)
		fmt.Fprintf(&protos, "bool data_%s(const char *value, const char *label, const uint8_t *bytes, size_t len);\n", name)
		fmt.Fprintf(&calls, "        if (strncmp(line, \"%[1]s.\", %[2]du) == 0) met = data_%[1]s(dot + 1, label, b + 1, len);\n", name, len(name)+1)
	}
	files["data_driver.h"] = []byte(driver(t, "data_driver.h", names[0]))
	files["data_main.c"] = []byte(driver(t, "data_main.c", protos.String(), calls.String()))
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if strings.HasSuffix(path, ".c") && (!strings.HasSuffix(path, "/"+binRuntime+"c") || strings.HasPrefix(path, names[0]+"/")) {
			sources = append(sources, path) // the runtime once, in whichever directory
		}
	}
	return files, sources
}

// cProgram is a program of the first row's compiler: its directory, the flags of its units and its link, the files it is made of, and those compiled.
type cProgram struct {
	dir     string
	flags   []string
	files   map[string][]byte
	sources []string
}

// linked writes the program's files and gives its path once the first row's compiler has compiled and linked it.
func (p cProgram) linked(t *testing.T) string {
	t.Helper()
	return p.linkedBy(t, cc.Rows(t)[0], p.flags)
}

// linkedBy is linked by row's compiler, its objects linked with links.
func (p cProgram) linkedBy(t *testing.T, row cc.Row, links []string) string {
	t.Helper()
	writeInto(t, p.dir, p.files)
	dir, sources := p.dir, p.sources
	objs, failures := make([]string, len(sources)), make([]string, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		wg.Go(func() {
			objs[i] = src + ".o"
			cmd := exec.Command(row.Compiler, slices.Concat(row.Flags, p.flags, []string{"-c", "-o", objs[i], src})...)
			cmd.Dir = dir
			if out, err := cxx.Compile(cmd); err != nil || len(out) > 0 {
				failures[i] = fmt.Sprintf("%s: %s: %v\n%s", row.Name, src, err, out)
			}
		})
	}
	wg.Wait()
	if text := strings.Join(slices.DeleteFunc(failures, func(s string) bool { return s == "" }), "\n"); text != "" {
		t.Fatal(text)
	}
	link := exec.Command(row.Compiler, slices.Concat(links, objs, []string{"-o", "prog"})...)
	link.Dir = dir
	if out, err := cxx.Compile(link); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
	return filepath.Join(dir, "prog")
}

// sharedProgram is the program reading every data fixture, built once per run with sanitized.
func sharedProgram(t *testing.T) string {
	t.Helper()
	b := dataProject(t)
	return dataProgram.Get(t, "the data program", func() string {
		files, sources := b.driver(t, readNames)
		return cProgram{filepath.Join(kept, "data"), sanitized, files, sources}.linked(t)
	})
}

// asked is one file a test has the C reader and binwire both judge: a name, its package, its value, its bytes.
type asked struct {
	name  string
	p     *ir.Package
	v     *ir.Value
	bytes []byte
}

// verdict is binwire's verdict on one asked file: as a driver prints it, and the refusal, nil when it accepts it.
type verdict struct {
	bindiff.Result
	refusal *binwire.RefusalError
}

// Past manyAsks files, judged gives them to judges processes at once.
const judges, manyAsks = 4, 2000

// judged fails each file of asks on which prog and binwire.Verdict, holding what p's C reader holds (BINARY.md §6.3), do not say the same thing, byte for byte: the verdict dump, or the refusal's text with its offset; it returns binwire's verdicts.
func (b *dataBuild) judged(t *testing.T, prog string, asks []asked) []verdict {
	t.Helper()
	held := map[string]binwire.Held{}
	for _, a := range asks {
		if held[a.p.Name] == nil {
			held[a.p.Name] = heldBy(b.pkgs, a.p)
		}
	}
	if len(asks) <= manyAsks {
		return judge(t, prog, asks, held)
	}
	parts := slices.Collect(slices.Chunk(asks, (len(asks)+judges-1)/judges))
	out := make([][]verdict, len(parts))
	each.Row(t, parts, func(part []asked) string { return part[0].name }, func(t *testing.T, i int, part []asked) {
		out[i] = judge(t, prog, part, held)
	})
	return slices.Concat(out...)
}

// judge is judged in one process, held what each package's reader holds.
func judge(t *testing.T, prog string, asks []asked, held map[string]binwire.Held) []verdict {
	t.Helper()
	pack, at := filepath.Join(t.TempDir(), "pack"+binExt), 0
	var all bytes.Buffer
	reqs, want := make([]bindiff.Request, 0, len(asks)), make([]verdict, 0, len(asks))
	for _, a := range asks {
		path := fmt.Sprintf("%s#%d,%d", pack, at, len(a.bytes))
		all.Write(a.bytes)
		at += len(a.bytes)
		r, err := bindiff.Reference(a.p, a.v, a.bytes, binwire.Strict, held[a.p.Name])
		if err != nil {
			t.Fatalf("%s: %v", a.name, err)
		}
		r.Path = path
		v := verdict{Result: r}
		if !r.OK {
			v.refusal = refusalOf(a, held[a.p.Name])
		}
		want = append(want, v)
		reqs = append(reqs, bindiff.Request{Value: a.p.Name + "." + a.v.Name, Path: path})
	}
	if err := os.WriteFile(pack, all.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := bindiff.Run(exec.Command(prog), reqs)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i].Path != want[i].Path || !bindiff.Agree(got[i], want[i].Result) {
			t.Errorf("%s:\nC       %s\nbinwire %s", asks[i].name, got[i].Text(), want[i].Text())
		}
	}
	return want
}

// refusalOf is binwire's refusal of a, nil when it accepts it.
func refusalOf(a asked, held binwire.Held) *binwire.RefusalError {
	_, err := binwire.Verdict(a.p, a.v, a.bytes, binwire.Reader{Label: a.v.Name, Mode: binwire.Strict, Held: held})
	var r *binwire.RefusalError
	errors.As(err, &r)
	return r
}

// good are the data files of names, as canon build wrote them.
func (b *dataBuild) good(t *testing.T, names ...string) []asked {
	t.Helper()
	var out []asked
	for _, name := range names {
		p := b.pkg(t, name)
		for _, v := range p.Values {
			file, ok := b.bins[name+"."+v.Name]
			if !ok {
				t.Fatalf("no data file of %s.%s", name, v.Name)
			}
			out = append(out, asked{name + "." + v.Name, p, v, file})
		}
	}
	return out
}

// CODEGEN.md §8a.12 CBR-02, CBR-04, §8a.6 CS-20-CS-23, BINARY.md §4 (ADR-0031 §9.2): the C reader accepts each file canon build writes for the fixtures, and its views, keys and retired marks print binwire's verdict dump; every accessor agrees with them.
func TestCBinReadGood(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for i, r := range b.judged(t, sharedProgram(t), b.good(t, hostileNames...)) {
		if !r.OK {
			t.Errorf("binwire refuses file %d: %s", i, r.Err)
		}
	}
}
