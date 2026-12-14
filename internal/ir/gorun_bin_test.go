package ir_test

import (
	"encoding/binary"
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
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

const (
	goBinExt      = ".cbin"
	goBinOut      = "out"
	goBinDriver   = "gen/bindrv/main.go"
	goBinExe      = "bindrv.exe"
	goBinMutants  = 200
	goBinShown    = 8
	goBinHeadSize = 16
	goBinChar     = 'z'
	goBinListSep  = "  "
	goBinLabelSep = ":"
	goBinNoEntry  = "noEntry"
	goBinUnknown  = "unknownValue"
)

// goBinDriverText is the driver of an archive's data readers: each `<package>.<value> <path>` line of its stdin opened from its path, its verdict printed as bindiff.Parse reads it.
const goBinDriverText = `package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

%s)

var load = map[string]func(string) error{
%s}

func main() {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		value, path, _ := strings.Cut(in.Text(), " ")
		fmt.Printf("== %%s\n", path)
		if err := load[value](path); err != nil {
			fmt.Printf("ERR %%s\n", err)
			continue
		}
		fmt.Println("OK")
	}
}
`

// goBinValue is a value of a data-mode Go emit of a built archive, with its file.
type goBinValue struct {
	p    *ir.Package
	v    *ir.Value
	e    *ir.Emit
	pl   *ir.GoNamePlan
	held binwire.Held
	file []byte
	// lists is held with the owners' keyed lists (goBinHeld.owner).
	lists binwire.Held
}

// goBinHeld is the keys of target, `<package>.<let>`, a reader of value holds. owner says target is a keyed list of the package whose class refs it: the reader refuses a key it lacks `noEntry`, where binwire, given the keys, says `unknownValue` (CODEGEN.md §2.8, §5.9). Else a ref's chain ends in target's closed ids, which binwire judges from BIN-HELDCHAIN on.
type goBinHeld struct {
	value, target string
	keys          map[string]bool
	owner         bool
}

func (b goBinValue) name() string { return b.p.Name + "." + b.v.Name }

// goBinValues are the values the data-mode Go emits of the project built in dir select, each with the file its bin emit wrote at <package>/out (BINARY.md §5.1), in package then declaration order.
func goBinValues(t *testing.T, dir string) []goBinValue {
	t.Helper()
	var out []goBinValue
	pkgs := analyzed(t, dir)
	for _, p := range pkgs {
		for _, e := range p.Emits {
			if e.Target == ir.TargetGo && e.Mode == ir.ModeData {
				out = append(out, goBinEmitted(t, dir, goBinValue{p: p, e: e, pl: ir.PlanGoNames(p, e), held: bindiff.HeldOf(pkgs, p, e)})...)
			}
		}
	}
	return out
}

// goBinEmitted is of for each value its emit selects, with its file.
func goBinEmitted(t *testing.T, dir string, of goBinValue) []goBinValue {
	t.Helper()
	var out []goBinValue
	for _, v := range of.pl.Emitted() {
		file, err := os.ReadFile(filepath.Join(dir, of.p.Dir, goBinOut, v.Name+goBinExt))
		if err != nil {
			t.Fatal(err)
		}
		of.v, of.file = v, file
		out = append(out, of)
	}
	return out
}

// holding is b with what a reader of it holds beyond bindiff.HeldOf, its owners' lists apart.
func (b goBinValue) holding(also []goBinHeld) goBinValue {
	b.held = maps.Clone(b.held)
	if b.held == nil {
		b.held = binwire.Held{}
	}
	for _, h := range also {
		if h.value == b.name() && !h.owner {
			b.held[h.target] = h.keys
		}
	}
	b.lists = maps.Clone(b.held)
	for _, h := range also {
		if h.value == b.name() && h.owner {
			b.lists[h.target] = h.keys
		}
	}
	return b
}

// goBinFiles are b's file, its directed hostile set, seeded mutants, and one file per byte of its chunks set to each of three other values, so that every key, ordinal and count of it is faulted where it stands (BINARY.md §6.3).
func goBinFiles(t *testing.T, b goBinValue) [][]byte {
	t.Helper()
	out := [][]byte{b.file}
	cases, err := bindiff.Hostile(b.file, b.p, b.v, nil)
	if err != nil {
		t.Fatalf("%s: %v", b.name(), err)
	}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			out = append(out, c.File)
		}
	}
	for _, m := range bindiff.Mutants(b.file, goBinMutants) {
		out = append(out, m.File)
	}
	for at := int(binary.LittleEndian.Uint32(b.file[goBinHeadSize:])); at < len(b.file); at++ {
		for _, x := range []byte{b.file[at] ^ 1, b.file[at] + 1, goBinChar} {
			f := slices.Clone(b.file)
			f[at] = x
			out = append(out, bindiff.Reseal(f))
		}
	}
	return out
}

// goBinVariants checks every data reader of the project built in dir against binwire.Verdict (D-GOBINAGREE; BINARY.md §6, §6.5): each file of goBinFiles of each value that is not @reload is accepted or refused alike, with the same text, its path its label; it is the variants met. also is what a reader holds beyond bindiff.HeldOf (TestTwoFaultsRun).
func goBinVariants(t *testing.T, dir string, also ...goBinHeld) map[string]bool {
	t.Helper()
	var imports, loads strings.Builder
	var reqs []bindiff.Request
	var want []bindiff.Result
	met, seen := map[string]bool{}, map[string]bool{}
	cases := t.TempDir()
	for _, b := range goBinValues(t, dir) {
		if b.v.Reload {
			continue
		}
		b = b.holding(also)
		if !seen[b.e.GoImport] {
			seen[b.e.GoImport] = true
			fmt.Fprintf(&imports, "\t%q\n", b.e.GoImport)
		}
		fmt.Fprintf(&loads, "\t%q: func(p string) error { _, err := %s.%s(p); return err },\n", b.name(), b.e.GoPackage, b.pl.LoaderName(b.v))
		for _, file := range goBinFiles(t, b) {
			path := filepath.Join(cases, strconv.Itoa(len(reqs))+goBinExt)
			if err := os.WriteFile(path, file, e2eFileMode); err != nil {
				t.Fatal(err)
			}
			r, variant := goBinVerdict(t, b, path, file)
			met[variant] = true
			reqs, want = append(reqs, bindiff.Request{Value: b.name(), Path: path}), append(want, r)
		}
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, goBinDriver)), e2eDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, goBinDriver), fmt.Appendf(nil, goBinDriverText, imports.String(), loads.String()), e2eFileMode); err != nil {
		t.Fatal(err)
	}
	exe, gen := filepath.Join(cases, goBinExe), filepath.Join(dir, e2eGenRoot)
	runIn(t, gen, exec.Command(goRunBinary, "build", "-o", exe, "./bindrv"))
	got, err := bindiff.Run(exec.Command(exe), reqs)
	if err != nil {
		t.Fatal(err)
	}
	diffs, err := bindiff.Compare(got, want)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diffs[:min(len(diffs), goBinShown)] {
		t.Errorf("the Go reader says %sbinwire %s", d.Got, d.Want)
	}
	if len(diffs) > goBinShown {
		t.Errorf("%d files of %d disagree", len(diffs), len(reqs))
	}
	return met
}

// goBinVerdict is the verdict b's reader must give on file, labelled path, and the variant of its refusal, "" when it accepts it: binwire's, or, where that holding the owners' lists refuses a key first, that refusal as `noEntry` (goBinHeld).
func goBinVerdict(t *testing.T, b goBinValue, path string, file []byte) (bindiff.Result, string) {
	t.Helper()
	r, variant := goBinRefusal(t, b, path, file, b.held)
	owner, _ := goBinRefusal(t, b, path, file, b.lists)
	if owner.Err == r.Err {
		return r, variant
	}
	words, tail := goBinKeyWords(goBinUnknown)
	entryWords, entryTail := goBinKeyWords(goBinNoEntry)
	owner.Err = strings.Replace(strings.TrimSuffix(owner.Err, tail), words, entryWords, 1) + entryTail
	return owner, goBinNoEntry
}

// goBinKeyWords are the words of E8154's variant named name between its site and its key, and after its key, as the registry writes them.
func goBinKeyWords(name string) (between, after string) {
	for _, v := range diag.E8154.Def().Variants {
		if v.Name == name {
			_, rest, _ := strings.Cut(v.Template, "{site}")
			between, after, _ = strings.Cut(rest, "{key}")
		}
	}
	return between, after
}

// goBinRefusal is binwire's verdict on file, its reader holding held, and the variant of its refusal.
func goBinRefusal(t *testing.T, b goBinValue, path string, file []byte, held binwire.Held) (bindiff.Result, string) {
	t.Helper()
	_, err := binwire.Verdict(b.p, b.v, file, binwire.Reader{Label: path, Held: held})
	if err == nil {
		return bindiff.Result{Path: path, OK: true}, ""
	}
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) {
		t.Fatalf("%s: %v", b.name(), err)
	}
	return bindiff.Result{Path: path, Err: refusal.Text(path)}, refusal.Variant
}

// goBinEdit sets the bytes of a file at the item labelled label (binwire.Listing), off bytes in, to to.
type goBinEdit struct {
	name, label string
	off         int
	to          string
}

// goBinWrite writes file as <name>.cbin in the cases directory of the project in dir, beside gen.
func goBinWrite(t *testing.T, dir, name string, file []byte) {
	t.Helper()
	cases := filepath.Join(dir, cppRunCases)
	if err := os.MkdirAll(cases, e2eDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cases, name+goBinExt), file, e2eFileMode); err != nil {
		t.Fatal(err)
	}
}

// goBinEdited is value name's file in the project built in dir changed by e, resealed.
func goBinEdited(t *testing.T, dir, name string, e goBinEdit) []byte {
	t.Helper()
	for _, b := range goBinValues(t, dir) {
		if b.name() != name {
			continue
		}
		listing, err := binwire.Listing(b.file, b.p, b.v)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(listing), "\n") {
			f := strings.Split(line, goBinListSep)
			if len(f) < 3 || f[2] != e.label && !strings.HasPrefix(f[2], e.label+goBinLabelSep) {
				continue
			}
			at, err := strconv.ParseInt(f[0], 16, 64)
			if err != nil {
				t.Fatal(err)
			}
			out := slices.Clone(b.file)
			copy(out[int(at)+e.off:], e.to)
			return bindiff.Reseal(out)
		}
		t.Fatalf("%s: no item %s in\n%s", name, e.label, listing)
	}
	t.Fatalf("no value %s", name)
	return nil
}
