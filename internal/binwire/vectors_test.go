package binwire_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/types"
)

const vectorsDir = "testdata/vectors"

// vector is one file of BINARY.md §11: its value, its length and its SHA-256, and for Vectors 8-10 its canon-fp v2 text.
type vector struct {
	pkg, name string
	size      int
	sha       string
	fp        string
}

var vectors = []vector{
	{"vec", "scalars", 104, "155a3296b3c8025deb9b9ef2f4c61a0506951ead160a523ec0b4edddb579ae26", ""},
	{"vec", "opts", 80, "a855311240d3833dcc0162318ae4a099afac435f6e3e6fd814bb4815dfe02bea", ""},
	{"vec", "drop", 80, "7ccbd269dcf4791a35dea1c97a0ee397d75841f64151f737046fc75eb9a69637", ""},
	{"vec", "statuses", 176, "76ba13968c56601137f6903c24ccdb395d0145898789b5643ca4e08447b4c8ef", ""},
	{"vec", "cells", 6016, "3f90dfa16f10865e68dedf02936e17358e2bb9984f928992a7b46748de924313", ""},
	{"vec", "misc", 96, "bcd66996cd5aa8a4a3ae861a143abce372744e35848fe0b4ee0e51baf5885fb1", ""},
	{"flow", "statuses", 216, "5d4277ecaf8976c9febce56954d17af651b1ffdaad97c99372052cadd052c162", ""},
	{"coded", "badges", 176, "fc33f7aea2db21077ceccf819a9ea9ab9d84b026b3236337068cf609851b866f", fpBadges},
	{"coded", "streams", 112, "740f5a45cb27416c30639cc062e47a140e76d35c7496bfc40cdbfaf15e45732b", fpStreams},
	{"coded", "rewards", 88, "2453059abeaafcf0ef7111bb5c3db7d12e1881d1df09915c87f410ca2262dce5", fpRewards},
}

// extraVectors are values added beside BINARY.md §11's ten, so that the vectors' hostile set reaches every tie the order closes with a value a driver reads (ADR-0028 §9.6), and a key field and a code field of a chunk past the first: their sizes and digests are the goldens', not the specification's.
var extraVectors = []vector{
	{"vec", "probe", 104, "7ca670d86e67520ced6eba1a0951038e68a86595fd14311ce9f8cf1c3d1df806", ""},
	{"coded", "awards", 104, "c53abe42a0a154df47e9b72114a32c74c32cfe0c3f29e1cb41f66dcd4d813b67", ""},
	{"vec", "squares", 5976, "f364980ce5bff2f11bac4c063324a28ed4a9e3d86dc86f69ca4e25a369a0c6c9", ""},
	{"vec", "marks", 5952, "5bf420b8fbe5079e9cd678279a736521a1b6a4e637ec2c27e2d4fd36f8077b93", ""},
}

const fpBadges = `canon-fp v2
root table(@0,@1)
type @0 record params=0
  field ["code"] UInt16 opt=0 none=- unit=- enc=-
  field ["label"] String opt=0 none=- unit=- enc=-
type @1 id codes=UInt16
  member "founder" code=1
  member "veteran" code=2
  member "legacy" code=3
  member "champion" code=7
`

const fpStreams = `canon-fp v2
root table(@0,@1)
type @0 record params=0
  field ["index"] Int32 opt=0 none=- unit=- enc=-
type @1 id codes=Int32
  member "main" code=0
  member "side" code=5
`

const fpRewards = `canon-fp v2
root list(@0)
type @0 record params=0
  field ["badge"] ref(@1) opt=0 none=- unit=- enc=-
  field ["extra"] list(ref(@1)) opt=0 none=- unit=- enc=-
  field ["stream"] ref(@2) opt=1 none=null unit=- enc=-
type @1 id codes=UInt16
  member "founder" code=1
  member "veteran" code=2
  member "legacy" code=3
  member "champion" code=7
type @2 id codes=Int32
  member "main" code=0
  member "side" code=5
`

// BINARY.md §11 (BIN-03..BIN-23): stage E over the §11 source, then each of the ten values encoded; Vectors 8-10's canon-fp v2 texts are checked against ir.Fingerprint first, then each file's length and SHA-256, then its bytes against its golden testdata/vectors/<pkg>.<value>.cbin, written by -update.
func TestVectors(t *testing.T) {
	pkgs := analyze(t, vectorsDir, nil)
	for _, vc := range slices.Concat(vectors, extraVectors) {
		p, v := valueIn(t, pkgs, vc.pkg, vc.name)
		if vc.fp != "" {
			text, err := ir.Fingerprint(&v.Type, carriedFns(p, v))
			if err != nil || string(text) != vc.fp {
				t.Errorf("%s.%s: canon-fp v2 text (%v):\n%s\nwant (BINARY.md §11):\n%s", vc.pkg, vc.name, err, text, vc.fp)
				continue
			}
		}
		got, err := binwire.Encode(inputOf(t, p, v))
		if err != nil {
			t.Errorf("%s.%s: %v", vc.pkg, vc.name, err)
			continue
		}
		sum := sha256.Sum256(got)
		if len(got) != vc.size || hex.EncodeToString(sum[:]) != vc.sha {
			t.Errorf("%s.%s: %d bytes, SHA-256 %x; want %d bytes, %s (BINARY.md §11)", vc.pkg, vc.name, len(got), sum, vc.size, vc.sha)
		}
		compareGolden(t, filepath.Join(vectorsDir, vc.pkg+"."+vc.name+types.BinaryDataExt), got)
	}
}

// compareGolden compares got with the golden at name, or rewrites it under -update.
func compareGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	if golden.Updating() {
		if err := os.WriteFile(name, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(name)
	if err != nil {
		t.Errorf("%s: %v (run with -update)", name, err)
		return
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s: the bytes differ from the golden:\n%x\nwant:\n%x", name, got, want)
	}
}

// analyze runs the pipeline's analysis (stage E included) over a copy of the project in dir (fixture.Project), with roots redirected, and fails
// on any error finding.
func analyze(t testing.TB, dir string, roots map[string]string) []*ir.Package {
	t.Helper()
	p, err := build.Open(project.OS(), fixture.Project(t, dir), build.Options{Roots: roots})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res := a.Result(); res.Summary.Errors > 0 && roots == nil {
		var b strings.Builder
		_ = diag.Render(&b, res.Files, res.List, diag.RenderOptions{})
		t.Fatalf("%s does not check:\n%s", dir, b.String())
	}
	return a.IR()
}

// valueIn is package pkg of pkgs and its value name.
func valueIn(t *testing.T, pkgs []*ir.Package, pkg, name string) (*ir.Package, *ir.Value) {
	t.Helper()
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == pkg })
	if i < 0 {
		t.Fatalf("no package %s", pkg)
	}
	j := slices.IndexFunc(pkgs[i].Values, func(v *ir.Value) bool { return v.Name == name })
	if j < 0 {
		t.Fatalf("no value %s.%s", pkg, name)
	}
	return pkgs[i], pkgs[i].Values[j]
}

// carriedFns are the package fns v's identifier covers: p's when v is its `$fns` carrier, else none.
func carriedFns(p *ir.Package, v *ir.Value) []*ir.ExportFn {
	if v.Name == p.FnsValue {
		return p.Fns
	}
	return nil
}

// inputOf is Encode's input for v as gen/bin builds it: ir.DataMethods, and ir.PackageFns for the carrier only.
func inputOf(t testing.TB, p *ir.Package, v *ir.Value) *binwire.Input {
	t.Helper()
	methods, _ := ir.DataMethods(p)
	in := &binwire.Input{Pkg: p, Value: v, Methods: methods}
	if v.Name == p.FnsValue {
		fns, err := ir.PackageFns(p.Fns)
		if err != nil {
			t.Fatal(err)
		}
		in.Fns = fns
	}
	return in
}
