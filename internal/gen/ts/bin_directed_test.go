package tsgen_test

import (
	"errors"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	binVariantsJS = "binvariants.test.js"
	binBadByte    = 'z'
)

// binDirected is one mutation of a file of a testdata/ts case: the case, the package and value, the item whose bytes it writes (binwire.Listing's label, its first item with that path), the offset into the item, the bytes, and the variant binwire.Verdict must give.
type binDirected struct {
	txtar, pkg, value, label, variant string
	skip                              int
	bytes                             []byte
}

// binDirecteds are the refusals the JSON drivers made at paths and nothing else pins in TypeScript (ADR-0028 §8, TS-BINDRIVERS review): a ref into another package's held table, in a field, a map key, a lookup cell and a let-path field (`unknownValue`, the held table's reading of a key it lacks); a coded table's code field; a dependent value's tag past its arms (`arm`; Bool and presence bytes live in bit areas in these files, so `boolByte` has no site); a bits mask and a case; the spare bit of the retired bits.
var binDirecteds = []binDirected{
	{"shared_data", "game.world", "zones", "zones[0].levels.status", "unknownValue", 1, []byte{binBadByte}},
	{"shared_data", "game.world", "bands", "bands[0].status", "unknownValue", 1, []byte{binBadByte}},
	{"shared_data", "game.world", "bands", "bands[0].weights{key}", "unknownValue", 1, []byte{binBadByte}},
	{"shared_data", "game.world", "bands", "bands[0].$statusFor[0]", "unknownValue", 1, []byte{binBadByte}},
	{"shared_data", "game.world", "bands", "bands: retired bits", "bitSet", 0, []byte{4}},
	{"letpath_reader", "lrd", "rows", "rows[0].p", "unknownValue", 1, []byte{binBadByte}},
	{"letpath_reader", "lrd", "rows", "rows[0].c.p", "unknownValue", 1, []byte{binBadByte}},
	{"coded_data", "a", "badges", "badges[0].code", "codeField", 0, []byte{7}},
	{"data", "a", "skills", "skills[1].goals[0].target", "arm", 0, []byte{2}},
	{"data", "a", "skills", "skills[0].flags", "bitsMask", 0, []byte{0x40}},
	{"data", "a", "skills", "skills[0].kind", "case", 0, []byte{9}},
}

// binPinHeld fails unless binwire.Verdict, in TypeScript mode with r's held set, refuses r's file with variant.
func binPinHeld(t *testing.T, name string, r binRead, variant string) {
	t.Helper()
	_, err := binwire.Verdict(r.p, r.v, r.file, binwire.Reader{Label: r.v.Name + types.BinaryDataExt, Mode: binwire.TypeScript, Held: r.held})
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) || refusal.Variant != variant {
		t.Errorf("%s: %v, want %s", name, err, variant)
	}
}

// binDataModule is the path, from the root of the cases, of the module p's data-mode ts emit writes in the case dir.
func binDataModule(p *ir.Package, dir string) string {
	for _, e := range p.Emits {
		if e.Target == ir.TargetTS && e.Mode == ir.ModeData {
			return "./" + filepath.ToSlash(filepath.Join(filepath.Base(dir), path.Join(e.Dir, jsName(e.FileName))))
		}
	}
	return ""
}

// TestBinaryDirected is BINARY.md §6.3 (binvariants.test.js): the file the build wrote with bytes written at one item, resealed, as binorder does, is refused with the variant binwire.Verdict gives it in TypeScript mode, its text equal: unknownValue for a ref in a field, a map key, a lookup cell and a let-path field, codeField, arm, bitsMask, case and bitSet at the retired bits.
func TestBinaryDirected(t *testing.T) {
	tc := tsc.Find(t)
	src := t.TempDir()
	cases := &binCases{}
	built := map[string]bool{}
	for _, d := range binDirecteds {
		loaded, err := golden.Load("testdata/ts/"+d.txtar+".txtar", golden.Expected(generatedTS))
		if err != nil {
			t.Fatal(err)
		}
		w := buildWorld(t, loaded[0].Archive.Files)
		dir := filepath.Join(src, d.txtar)
		if !built[d.txtar] {
			cases.modules = append(cases.modules, writeOutputs(t, dir, w.generate(t))...)
			built[d.txtar] = true
		}
		p := binPackage(w.pkgs, d.pkg)
		v := binValueOf(p, d.value)
		file := binFiles(t, w, p)[d.value]
		mutant := binSet(slices.Clone(file), binListing(t, file, p, v).at(t, d.label, 0)+d.skip, d.bytes...)
		r := binRead{p: p, v: v, file: mutant, held: binHeld(w, d.pkg)}
		name := d.txtar + " " + d.label + " " + d.variant
		binPinHeld(t, name, r, d.variant)
		cases.add(t, binCase{Name: name, Module: binDataModule(p, dir), Open: binOpenPrefix + ir.UpperCamel(ir.TSEffective(v.TS, v.Name))}, r)
	}
	binRun(t, tc, src, cases, binVariantsJS)
}
