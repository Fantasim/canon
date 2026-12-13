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

// binSelfCodeds are BINARY.md §6.3's "A ref" for a ref into the file's own value whose chain ends at a coded table, one per position: a code a member holds and no row keys is `noEntry` in a plain ref, an optional, a list's element, an optional one, a map's key and value, a literal union's base, a dependent arm, a case field, a lookup cell, a chain of three steps, another package's coded table, a signed code, and a code past 2^53 - 1 of a bigint or at it of a number; before it, at the same byte, `intRange`, `tsUnsafe`, then `unknownValue`. others' ref into peers names a key peers lacks and others has no head for: accepted, variant "".
var binSelfCodeds = []binDirected{
	selfCoded("peers", "peers[0].plain", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].maybe", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].list[1]", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].gaps[1]", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].byPeer{key}", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].toPeer[0]", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].either: @s6f6e65", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].arm: @s6f6e65", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].gift.peer", "noEntry", 0xc9, 1),
	selfCoded("peers", "peers[0].$pick[1]", "noEntry", 0xc9, 1),
	selfCoded("tags", "tags[0].next", "noEntry", 0xca, 1),
	selfCoded("pins", "pins[0].next", "noEntry", 2),
	selfCoded("steps", "steps[0].next", "noEntry", 4),
	selfCoded("hops", "hops[0].next", "noEntry", 0xfe),
	selfCoded("leaps", "leaps[0].next", "noEntry", 0x80),
	selfCoded("peers", "peers[0].plain", "intRange", 0xac, 2),
	selfCoded("peers", "peers[0].plain", "unknownValue", 0xcb, 1),
	selfCoded("hops", "hops[0].next", "tsUnsafe", 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x1f),
	selfCoded("leaps", "leaps[0].next", "unknownValue", 0x82),
	selfCoded("others", "others[0].peer", "", 0xc9, 1),
}

// selfCoded is a mutation of testdata/ts/selfcoded_data.txtar: code written over the first item labelled label of value.
func selfCoded(value, label, variant string, code ...byte) binDirected {
	return binDirected{"selfcoded_data", "a", value, label, variant, 0, code}
}

// binPinHeld fails unless binwire.Verdict, in TypeScript mode with r's held set, refuses r's file with variant, or accepts it for "".
func binPinHeld(t *testing.T, name string, r binRead, variant string) {
	t.Helper()
	_, err := binwire.Verdict(r.p, r.v, r.file, binwire.Reader{Label: r.v.Name + types.BinaryDataExt, Mode: binwire.TypeScript, Held: r.held})
	if variant == "" && err == nil {
		return
	}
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

// TestBinarySelfCoded is BINARY.md §6.3 (binvariants.test.js): each mutation of binSelfCodeds is refused, or accepted, with the text binwire.Verdict gives in TypeScript mode, the id's wire named (§6.5).
func TestBinarySelfCoded(t *testing.T) { runDirected(t, binSelfCodeds) }

// TestBinaryDirected is BINARY.md §6.3 (binvariants.test.js): the file the build wrote with bytes written at one item, resealed, as binorder does, is refused with the variant binwire.Verdict gives it in TypeScript mode, its text equal: unknownValue for a ref in a field, a map key, a lookup cell and a let-path field, codeField, arm, bitsMask, case and bitSet at the retired bits.
func TestBinaryDirected(t *testing.T) { runDirected(t, binDirecteds) }

// runDirected writes each mutation and runs binvariants.test.js over them.
func runDirected(t *testing.T, directeds []binDirected) {
	t.Helper()
	tc := tsc.Find(t)
	src := t.TempDir()
	cases := &binCases{}
	built := map[string]bool{}
	for _, d := range directeds {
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
