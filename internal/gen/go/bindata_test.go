package gogen_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// The Canon projects whose binary data the run tests read through generated data-mode Go (ADR-0028 §7, the tests the switch moves).
const (
	dataProjectHead = "project data {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n  go_module {\n    out: \"" + dataModule + "\"\n  }\n}\n"
	dataProjectFile = "project.canon"
	dataBinFmt      = "bin/%s/%s.cbin"
	dataCasesDir    = "bincases"
	dataCasesSrc    = "testdata/bindata/bincases/bincases.go"
	dataCasesFile   = "cases.json"
	dataBadDir      = "bad"
	dataFilePerm    = 0o644
	dataDirPerm     = 0o755
	dataExt         = ".cbin"
	dataSnapshot    = "snapshot"
	ownerVariant    = "noEntry of an owner's list"
)

// dataBuild is a Canon project built through the real pipeline: the module its emits make, and its packages' IR.
type dataBuild struct {
	files map[string][]byte
	pkgs  map[string]*ir.Package
}

// buildDataDir builds the project in directory src, whose emits write `bin/<package>/` and `go/<package>`, twice, equal (CODEGEN.md §2.7).
func buildDataDir(t *testing.T, src string, allowed ...diag.Code) *dataBuild {
	t.Helper()
	files := projectFiles(t, src, allowed...)
	files["go.mod"] = []byte("module " + dataModule + "\n\ngo " + goVersion(t) + "\n")
	a, err := openProject(t, src).Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	d := &dataBuild{files: files, pkgs: map[string]*ir.Package{}}
	for _, p := range a.IR() {
		d.pkgs[p.Name] = p
	}
	return d
}

// buildDataSources writes the sources (path to text, beside the project file) into a temporary project and builds it.
func buildDataSources(t *testing.T, sources map[string]string, allowed ...diag.Code) *dataBuild {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{dataProjectFile: dataProjectHead}
	for p, s := range sources { //canon:unordered each file alone
		all[p] = s
	}
	for p, s := range all { //canon:unordered each file alone
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), dataDirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), dataFilePerm); err != nil {
			t.Fatal(err)
		}
	}
	return buildDataDir(t, dir, allowed...)
}

func dataBinPath(pkg, name string) string {
	return strings.Join([]string{"bin", pkg, name + dataExt}, "/")
}

// value is the value name of package pkg with its encoded file.
func (d *dataBuild) value(t *testing.T, pkg, name string) binValue {
	t.Helper()
	p := d.pkgs[pkg]
	if p == nil {
		t.Fatalf("no package %s", pkg)
	}
	for _, v := range p.Values {
		if v.Name == name {
			file, ok := d.files[dataBinPath(pkg, name)]
			if !ok {
				t.Fatalf("no file for %s.%s", pkg, name)
			}
			return binValue{p: p, v: v, file: file}
		}
	}
	t.Fatalf("no value %s.%s", pkg, name)
	return binValue{}
}

// dataVerdict is binwire's verdict on file as bv, labelled label, with Go's held set: "ok", or the refusal's text and variant.
func dataVerdict(t *testing.T, bv binValue, label string, file []byte, held binwire.Held) (string, string) {
	t.Helper()
	_, err := binwire.Verdict(bv.p, bv.v, file, binwire.Reader{Label: label, Held: held})
	if err == nil {
		return okVerdict, ""
	}
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) {
		t.Fatalf("%s: %v", bv.v.Name, err)
	}
	return refusal.Text(label), refusal.Variant
}

// dataCase is a file the reader of value is to refuse (or accept, variant ""), by the variant of binwire's refusal.
type dataCase struct {
	name, value string
	file        []byte
	variant     string
}

// dataOwners are, per package, what its reader holds with the keyed lists its classes' owners resolve refs into: a key one lacks is `noEntry` (CODEGEN.md §2.8, §5.9; ownerRefusal), a case's ownerVariant.
var dataOwners = map[string]binwire.Held{
	"game.world": emberOwners,
	"app":        {"lib.top": lpReaderHeld["lib.top"], "lib.ks": {"c": true, "d": true}},
}

// snapCase is a case read by a snapshot's Store.Reload of the directory snap: file is its value's file, extra the directory's other files.
type snapCase struct {
	dataCase
	snap  string
	extra map[string][]byte
}

// badCases are the cases of package pkg built into the data a run test writes (badCasesOf).
func (d *dataBuild) badCases(t *testing.T, pkg string, held binwire.Held, cases []dataCase) map[string][]byte {
	t.Helper()
	return badCasesOf(t, func(name string) binValue { return d.value(t, pkg, name) }, held, cases)
}

// badCasesOf are cases built into the data a run test writes: each file at bad/<name>.cbin, and the cases file the smoke test reads, whose wants are binwire's verdicts, labelled as the reader labels them (the path it is given). Each case must be of its variant, so the oracle and the case agree.
func badCasesOf(t *testing.T, find func(name string) binValue, held binwire.Held, cases []dataCase, snaps ...snapCase) map[string][]byte {
	t.Helper()
	data := map[string][]byte{}
	var out []struct{ Name, Path, Value, Want string }
	add := func(c dataCase, file, path, label, loader string) {
		want, variant := dataVerdict(t, find(c.value), label, c.file, held)
		if bv := find(c.value); c.variant == ownerVariant && variant == "" { // binwire has no owner's list to refuse it by
			text, _ := dataVerdict(t, bv, label, c.file, dataOwners[bv.p.Name])
			want, variant = ownerRefusal(text), ownerVariant
		}
		if variant != c.variant {
			t.Errorf("%s: binwire says %q (%s), the case wants %q", c.name, variant, want, c.variant)
		}
		data[file] = c.file
		out = append(out, struct{ Name, Path, Value, Want string }{c.name, path, loader, want})
	}
	for i, c := range cases {
		c.name = fmt.Sprintf("%02d-%s", i, slug(c.name))
		path := "testdata/" + dataBadDir + "/" + c.name + dataExt
		add(c, dataBadDir+"/"+c.name+dataExt, path, path, c.value)
	}
	for _, s := range snaps {
		dir := "testdata/" + s.snap
		for p, b := range s.extra { //canon:unordered each file alone
			data[s.snap+"/"+p] = b
		}
		add(s.dataCase, s.snap+"/"+s.value+dataExt, dir, dir+"/"+s.value+dataExt, dataSnapshot)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	data[dataCasesFile] = raw
	return data
}

// encodeValue is the value name of the hand-built package p with the file binwire encodes from its V (the IR holds the value tree its baked emit builds).
func encodeValue(t *testing.T, p *ir.Package, name string) binValue {
	t.Helper()
	methods, _ := ir.DataMethods(p)
	for _, v := range p.Values {
		if v.Name != name {
			continue
		}
		file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: v, Methods: methods})
		if err != nil {
			t.Fatalf("%s.%s: %v", p.Name, name, err)
		}
		return binValue{p: p, v: v, file: file}
	}
	t.Fatalf("no value %s.%s", p.Name, name)
	return binValue{}
}

// withCases is files and the cases runner a smoke test imports.
func withCases(t *testing.T, files map[string][]byte) map[string][]byte {
	t.Helper()
	return mergeData(files, map[string][]byte{dataCasesDir + "/bincases.go": readText(t, dataCasesSrc)})
}

// runBuilt vets and tests with -race the module of the build with the smoke test and data, beside the cases runner.
func (d *dataBuild) runBuilt(t *testing.T, pkgDir, smoke string, data map[string][]byte) {
	t.Helper()
	runData(t, withCases(t, d.files), pkgDir, smoke, data)
}

// mergeData is the union of data sets.
func mergeData(sets ...map[string][]byte) map[string][]byte {
	out := map[string][]byte{}
	for _, s := range sets {
		mergeInto(out, s)
	}
	return out
}

// slug is name as a file name: letters and digits, the rest a dash.
func slug(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, name)
}

// generateGoWith runs gen twice on each Go emit of each package (CODEGEN.md §2.7: equal both times), the outputs keyed by their module path.
func generateGoWith(t *testing.T, gen generator, pkgs ...*ir.Package) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, p := range pkgs {
		for _, e := range p.Emits {
			if e.Target == ir.TargetGo {
				mergeInto(out, generateEmitTwice(t, gen, p, e))
			}
		}
	}
	return out
}

// generateEmitTwice is the files gen writes for e of p, keyed by their module path, failing when the two runs differ.
func generateEmitTwice(t *testing.T, gen generator, p *ir.Package, e *ir.Emit) map[string][]byte {
	t.Helper()
	first, err := gen(p, e)
	if err != nil {
		t.Fatalf("%s: %v", p.Name, err)
	}
	again, err := gen(p, e)
	if err != nil {
		t.Fatalf("%s: %v", p.Name, err)
	}
	out := map[string][]byte{}
	dir := strings.TrimPrefix(e.GoImport, dataModule+"/")
	for i, f := range first {
		if !bytes.Equal(f.Content, again[i].Content) {
			t.Errorf("%s: %s differs between two runs", p.Name, f.Path)
		}
		out[dir+"/"+f.Path] = f.Content
	}
	return out
}

// mergeInto adds the files of from to into.
func mergeInto(into, from map[string][]byte) {
	for p, b := range from { //canon:unordered each file alone
		into[p] = b
	}
}

// replaceGo is files with every file under the prefixes replaced by the generated ones.
func replaceGo(files, generated map[string][]byte, prefixes ...string) map[string][]byte {
	out := map[string][]byte{}
	for p, b := range files { //canon:unordered each file alone
		if !slices.ContainsFunc(prefixes, func(x string) bool { return strings.HasPrefix(p, x) }) {
			out[p] = b
		}
	}
	return mergeData(out, generated)
}
