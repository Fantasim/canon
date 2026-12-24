package bindiff_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

// fakeDriver names the protocol the test binary speaks when run as a driver: the reference's verdicts ("strict"),
// the same with every refusal's offset moved by one ("offset"), without the last file's block ("drop"), with the
// first block's path changed ("rename"), or a failure ("fail"); "echo" accepts each file with its request's line for dump.
const fakeDriver = "BINDIFF_FAKE_DRIVER"

// TestMain runs the test binary as a fake driver when fakeDriver is set (ADR-0028 §9.6 Decision 1).
func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeDriver); mode != "" {
		os.Exit(drive(mode))
	}
	os.Exit(m.Run())
}

// byteAt is a refusal text's offset.
var byteAt = regexp.MustCompile(`: byte ([0-9]+):`)

// drive reads `<package>.<value> <path>` lines and prints each file's block as the protocol says.
func drive(mode string) int {
	if mode == "fail" {
		fmt.Fprintln(os.Stderr, "driver failed")
		return 3
	}
	if mode == "crlf" {
		fmt.Print("== a\r\nOK\r\n")
		return 0
	}
	if mode == "echo" {
		for in := bufio.NewScanner(os.Stdin); in.Scan(); {
			fmt.Print("== " + strings.Fields(in.Text())[1] + "\nOK\n" + in.Text() + "\n")
		}
		return 0
	}
	if mode == "junk" {
		fmt.Fprint(os.Stderr, "junk on stderr")
		fmt.Print("== a\nJUNKLINE\n" + strings.Repeat("z", junkPad))
		return 0
	}
	all, errText := loadSamples(sampleDirs)
	if errText != "" {
		fmt.Fprintln(os.Stderr, errText)
		return 1
	}
	var lines []string
	for in := bufio.NewScanner(os.Stdin); in.Scan(); {
		lines = append(lines, in.Text())
	}
	if mode == "drop" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		name, path, _ := strings.Cut(l, " ")
		file, err := os.ReadFile(path)
		j := slices.IndexFunc(all, func(x sample) bool { return x.name == name })
		if err != nil || j < 0 {
			return 1
		}
		if mode == "rename" && i == 0 {
			path += ".other"
		}
		fmt.Print("== " + path + "\n" + verdictText(all[j], file, mode))
	}
	return 0
}

// verdictText is the reference's verdict on file as the fake driver prints it: each offset moved by one in "offset".
func verdictText(s sample, file []byte, mode string) string {
	r, err := bindiff.Reference(s.p, s.v, file, binwire.Strict, nil)
	if err != nil {
		return "ERR " + err.Error() + "\n"
	}
	if mode == "offset" {
		r.Err = byteAt.ReplaceAllStringFunc(r.Err, func(m string) string {
			n, _ := strconv.Atoi(byteAt.FindStringSubmatch(m)[1])
			return ": byte " + strconv.Itoa(n+1) + ":"
		})
	}
	return r.Text()
}

// requestsOf writes each sample's hostile cases and 8 mutants under dir and returns their requests and the
// reference's verdicts.
func requestsOf(t *testing.T, dir string) ([]bindiff.Request, []bindiff.Result) {
	var reqs []bindiff.Request
	var want []bindiff.Result
	for _, name := range []string{"vec.scalars", "coded.badges", "fix.probe"} {
		s := sampleNamed(t, name)
		cases, err := bindiff.Hostile(s.file, s.p, s.v, nil)
		if err != nil {
			t.Fatal(err)
		}
		files := [][]byte{s.file}
		for _, c := range cases {
			files = append(files, c.File)
		}
		for _, m := range bindiff.Mutants(s.file, 8) {
			files = append(files, m.File)
		}
		for i, f := range files {
			path := filepath.Join(dir, name+"."+strconv.Itoa(i)+".cbin")
			if err := os.WriteFile(path, f, 0o644); err != nil {
				t.Fatal(err)
			}
			r, err := bindiff.Reference(s.p, s.v, f, binwire.Strict, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Path = path
			reqs, want = append(reqs, bindiff.Request{Value: name, Path: path}), append(want, r)
		}
	}
	return reqs, want
}

// ADR-0028 §9.6 Decisions 1 and 2: Run feeds a driver (the test binary speaking the protocol) every file and parses its blocks; a driver that gives the reference's verdicts agrees on all of them; one that moves each offset by one disagrees on every file refused at an offset and on no other: a class match is no agreement.
func TestRunAgainstTheReference(t *testing.T) {
	reqs, want := requestsOf(t, t.TempDir())
	driver := func(mode string) *exec.Cmd {
		cmd := exec.CommandContext(context.Background(), os.Args[0])
		cmd.Env = append(os.Environ(), fakeDriver+"="+mode)
		return cmd
	}
	got, err := bindiff.Run(driver("strict"), reqs)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := bindiff.Compare(got, want); err != nil || len(d) > 0 {
		t.Fatalf("the reference driver: %d disagreements (%v)", len(d), err)
	}
	got, err = bindiff.Run(driver("offset"), reqs)
	if err != nil {
		t.Fatal(err)
	}
	d, err := bindiff.Compare(got, want)
	refused := 0
	for _, w := range want {
		if byteAt.MatchString(w.Err) {
			refused++
		}
	}
	if err != nil || len(d) != refused || refused == 0 {
		t.Errorf("the offset driver: %d disagreements, want %d (%v)", len(d), refused, err)
	}
	if _, err := bindiff.Run(driver("fail"), reqs); !errors.Is(err, bindiff.ErrDriver) {
		t.Errorf("a failing driver: %v, want ErrDriver", err)
	} else if !strings.Contains(err.Error(), "driver failed") {
		t.Errorf("a failing driver's error does not quote its stderr: %v", err)
	}
	for _, mode := range []string{"drop", "rename"} {
		if _, err := bindiff.Run(driver(mode), reqs); !errors.Is(err, bindiff.ErrProtocol) {
			t.Errorf("driver %s: %v, want ErrProtocol", mode, err)
		}
	}
}

// junkPad is more than twice the head of a driver's output an error quotes.
const junkPad = 5000

// ADR-0028 §9.6 Decision 1: a protocol break quotes the head of the driver's stdout and stderr, bounded, and still is ErrProtocol.
func TestRunQuotesTheDriversOutput(t *testing.T) {
	cmd := exec.CommandContext(context.Background(), os.Args[0])
	cmd.Env = append(os.Environ(), fakeDriver+"=junk")
	_, err := bindiff.Run(cmd, []bindiff.Request{{Value: "vec.scalars", Path: "a"}})
	if !errors.Is(err, bindiff.ErrProtocol) {
		t.Fatalf("junk output: %v, want ErrProtocol", err)
	}
	for _, want := range []string{"JUNKLINE", "junk on stderr"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not quote %q: %.200s", want, err)
		}
	}
	if len(err.Error()) > junkPad {
		t.Errorf("the quoted output is not bounded: %d bytes", len(err.Error()))
	}
}

// ADR-0028 §9.6 Decision 1: a Windows driver's text-mode lines end \r\n; Run folds them to \n on Windows only.
func TestRunFoldsCRLFOnWindowsOnly(t *testing.T) {
	run := func(goos string) error {
		cmd := exec.CommandContext(context.Background(), os.Args[0])
		cmd.Env = append(os.Environ(), fakeDriver+"=crlf")
		_, err := bindiff.RunOn(cmd, []bindiff.Request{{Value: "vec.scalars", Path: "a"}}, goos)
		return err
	}
	if err := run("windows"); err != nil {
		t.Errorf("windows: %v", err)
	}
	if err := run("linux"); !errors.Is(err, bindiff.ErrProtocol) {
		t.Errorf("linux: %v, want ErrProtocol", err)
	}
}

// ADR-0028 §9.6 Decision 1: a request is one line of a value and a path separated by a space, so Run refuses a path holding a space, a line feed or a carriage return (DECISIONS 719), or an empty one, before it starts the driver (ErrRequest).
func TestRunRefusesARequestTheProtocolCannotCarry(t *testing.T) {
	for _, path := range []string{"a b.cbin", "a\nb.cbin", "a\rb.cbin", ""} {
		cmd := exec.CommandContext(context.Background(), os.Args[0])
		cmd.Env = append(os.Environ(), fakeDriver+"=strict")
		if _, err := bindiff.Run(cmd, []bindiff.Request{{Value: "vec.scalars", Path: path}}); !errors.Is(err, bindiff.ErrRequest) {
			t.Errorf("path %q: %v, want ErrRequest", path, err)
		}
		if cmd.ProcessState != nil {
			t.Errorf("path %q: the driver ran", path)
		}
	}
}

// ADR-0031 §5.2: a value of a snapshot is asked for with `<other>=<path>` for each other value after its own path, one line; Run refuses the words that would not read back as such a list, a value named twice, the one asked for among them, and a request of no value (ErrRequest).
func TestRunSnapshotLine(t *testing.T) {
	run := func(value, with string) ([]bindiff.Result, error) {
		cmd := exec.CommandContext(context.Background(), os.Args[0])
		cmd.Env = append(os.Environ(), fakeDriver+"=echo")
		return bindiff.Run(cmd, []bindiff.Request{{Value: value, Path: "1.cbin"}, {Value: "a", Path: "2.cbin", With: with}})
	}
	got, err := run("a", "b=3.cbin c=/x=y/4.cbin")
	want := []bindiff.Result{{Path: "1.cbin", OK: true, Dump: "a 1.cbin\n"}, {Path: "2.cbin", OK: true, Dump: "a 2.cbin b=3.cbin c=/x=y/4.cbin\n"}}
	if err != nil || !sameResults(got, want) {
		t.Errorf("the driver read %+v (%v)", got, err)
	}
	for _, with := range []string{"b", "b=", "=3.cbin", " b=3.cbin", "b=3.cbin ", "b=3.cbin  c=4.cbin", "b=3.cbin\n", "b=3\r.cbin", "b=3.cbin c", "b=3.cbin b=4.cbin", "b=3.cbin c=4.cbin b=3.cbin", "a=3.cbin"} {
		if _, err := run("a", with); !errors.Is(err, bindiff.ErrRequest) {
			t.Errorf("with %q: %v, want ErrRequest", with, err)
		}
	}
	if _, err := run("", "b=3.cbin"); !errors.Is(err, bindiff.ErrRequest) {
		t.Errorf("a request of no value: %v, want ErrRequest", err)
	}
}

// ADR-0028 §9.6 Decision 1: the protocol's blocks, and each way to break it.
func TestParse(t *testing.T) {
	cases := []struct {
		name, out string
		want      []bindiff.Result
		err       error
	}{
		{"empty", "", nil, nil},
		{"accepted", "== a\nOK\nr1\nr2\n", []bindiff.Result{{Path: "a", OK: true, Dump: "r1\nr2\n"}}, nil},
		{
			"accepted, empty dump", "== a\nOK\n== b\nERR b.cbin: notData\n",
			[]bindiff.Result{{Path: "a", OK: true}, {Path: "b", Err: "b.cbin: notData"}},
			nil,
		},
		{"an address check", "== a\nERR addr 3\n", []bindiff.Result{{Path: "a", Err: "addr 3"}}, nil},
		{"a line first", "OK\n", nil, bindiff.ErrProtocol},
		{"no status", "== a\n== b\nOK\n", nil, bindiff.ErrProtocol},
		{"no status at the end", "== a\n", nil, bindiff.ErrProtocol},
		{"a line after ERR", "== a\nERR x\nmore\n", nil, bindiff.ErrProtocol},
		{"another status", "== a\nFAIL\n", nil, bindiff.ErrProtocol},
		{"no newline", "== a\nOK", nil, bindiff.ErrProtocol},
	}
	for _, c := range cases {
		got, err := bindiff.Parse(strings.NewReader(c.out))
		if !errors.Is(err, c.err) || err == nil && !sameResults(got, c.want) {
			t.Errorf("%s: %+v, %v", c.name, got, err)
		}
	}
}

// sameResults compares results by their path and text.
func sameResults(a, b []bindiff.Result) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Path != b[i].Path || a[i].Text() != b[i].Text() {
			return false
		}
	}
	return true
}

// BINARY.md §6.3, ADR-0028 §9.4 (adjudication R23): a driver holds the tables of the packages its copy imports baked or embedded, with their keys; a copy whose import is in types mode holds none; a keyed list is no table; ids' copies select shades alone, and hold tags' ids all the same (DECISIONS 413, CODEGEN.md §2.1, §5.3). CODEGEN.md §5.8, §8a.12 CBS-07 (owed 112): a Go, C++ or C data driver also holds each load.defines table its package's refs name, with its define names: a C one with such a table alone, an imported one alone, both, and neither, a baked C copy none; a TypeScript one none.
func TestHeldOf(t *testing.T) {
	pkgs, errText := analyze(fixture.Project(t, "testdata/held"))
	if errText != "" {
		t.Fatal(errText)
	}
	tags, codes := map[string]bool{"red": true, "blue": true}, map[string]bool{"C_ONE": true, "C_TWO": true}
	both := binwire.Held{"ids.tags": tags, "use.codes": codes}
	want := map[string]map[ir.Target]binwire.Held{
		"use":    {ir.TargetGo: both, ir.TargetCpp: both, ir.TargetC: both, ir.TargetTS: nil},
		"tagged": {ir.TargetC: {"ids.tags": tags}},
		"coded":  {ir.TargetC: {"coded.codes": {"C_TWO": true}}},
		"bare":   {ir.TargetC: nil},
		"fixed":  {ir.TargetC: nil},
	}
	for _, p := range pkgs {
		for _, e := range p.Emits {
			w, ok := want[p.Name][e.Target]
			if !ok {
				continue
			}
			if got := bindiff.HeldOf(pkgs, p, e); !reflect.DeepEqual(got, w) {
				t.Errorf("%s, target %v: %v, want %v", p.Name, e.Target, got, w)
			}
			delete(want[p.Name], e.Target)
		}
		if len(want[p.Name]) > 0 {
			t.Errorf("%s: no emit of %v", p.Name, want[p.Name])
		}
		delete(want, p.Name)
	}
	if len(want) > 0 {
		t.Errorf("no package of %v", want)
	}
}
