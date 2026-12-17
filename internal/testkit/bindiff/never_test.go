package bindiff_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// BINARY.md §4.5, DECISIONS 690: the fixture NeverSource is, built, holds m with the bit area NeverFaults edit: a 0, n 1, o 2 and 3, x 4, n2 5, the Never? presence bits 1 and 5, 0x15 as built, right after the head and row end.
func TestNeverFixtureShape(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"project.canon":     "project nv {\n  canon: \"0.2\"\n}\n",
		"nv/nv.canon":       bindiff.NeverSource() + "emit json { out: \"json/\" }\nemit bin { out: \"bin/\" }\n",
		"nvlib/nvlib.canon": bindiff.NeverLibSource(),
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, problem := analyze(dir)
	if problem != "" {
		t.Fatal(problem)
	}
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "nv" })
	if i < 0 {
		t.Fatal("no package nv")
	}
	p := pkgs[i]
	j := slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == bindiff.NeverOrderValue })
	if j < 0 {
		t.Fatalf("no value %s", bindiff.NeverOrderValue)
	}
	rec, ok := p.Values[j].Type.Named.(*ir.Record)
	if !ok {
		t.Fatalf("value %s is no record", bindiff.NeverOrderValue)
	}
	if never := binwire.PlanOf(rec.Fields, rec.Methods).Never(); !slices.Equal(never, []int{1, 5}) {
		t.Errorf("m's Never? presence bits are %v, want 1 and 5", never)
	}
	file, err := binwire.Encode(inputOf(p, p.Values[j]))
	if err != nil {
		t.Fatal(err)
	}
	if area := int(binary.LittleEndian.Uint32(file[16:])) + 4; file[area] != 0x15 {
		t.Errorf("m's bit area is %#x, want 0x15", file[area])
	}
}

// DECISIONS 690: NeverFiles sets m's bit area and, for a cut, x's varint, to each fault's bytes after its head and row end, resealed; a source it hands out has no emit line, which each generator's test adds.
func TestNeverFiles(t *testing.T) {
	good := sampleNamed(t, "vec.misc").file
	area := int(binary.LittleEndian.Uint32(good[16:])) + 4
	files := bindiff.NeverFiles(good)
	if len(files) != len(bindiff.NeverFaults) {
		t.Fatalf("%d files, want %d", len(files), len(bindiff.NeverFaults))
	}
	for _, f := range files {
		if f.File[area] != f.Fault.Area || (f.Fault.Cut && f.File[area+1] != bindiff.VarintMore) {
			t.Errorf("%s: area byte %#x, next %#x", f.Fault.Name, f.File[area], f.File[area+1])
		}
		if ok, framed := crcsHold(f.File); !ok || !framed {
			t.Errorf("%s: checksums not resealed", f.Fault.Name)
		}
	}
	for _, src := range []string{bindiff.NeverSource(), bindiff.NeverLibSource()} {
		if src == "" || strings.Contains(src, "emit ") {
			t.Errorf("a never source is empty or holds an emit line: %.40q", src)
		}
	}
}
