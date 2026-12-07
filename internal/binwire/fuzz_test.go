package binwire_test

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
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
)

// hostileDir is where GOLDEN-BINVERDICT writes its hostile set; the targets read it when it exists.
const hostileDir = "testdata/vectors/hostile"

// The structure-aware mutations of FuzzBinMutate (ADR-0028 §3 BIN-FUZZ): each leaves both checksums recomputed.
const (
	opSetByte = iota
	opSetWord
	opFlipBit
	opDelete
	opInsert
	opSetBody
	opCut
	opCount
)

// fuzzSet is the samples of the vectors and the fixtures, by name and in name order, as the targets index them.
type fuzzSet struct {
	names []string
	by    map[string]sample
}

// fuzzSamples loads the samples once; the targets need them before any *testing.T exists, so it reads the projects
// itself (analyze and samples take a *testing.T).
var fuzzSamples = sync.OnceValues(loadFuzzSet)

// loadFuzzSet analyzes the vectors and fixtures projects and encodes each value (as samples does).
func loadFuzzSet() (*fuzzSet, error) {
	set := &fuzzSet{by: map[string]sample{}}
	for _, dir := range []string{vectorsDir, fixturesProject} {
		if err := set.addDir(dir); err != nil {
			return nil, err
		}
	}
	for n := range set.by { //canon:unordered sorted below
		set.names = append(set.names, n)
	}
	slices.Sort(set.names)
	return set, nil
}

// addDir adds the samples of the project in dir.
func (s *fuzzSet) addDir(dir string) error {
	pkgs, err := analyzeDir(dir)
	if err != nil {
		return err
	}
	for _, p := range pkgs {
		for _, v := range p.Values {
			x, err := sampleOf(p, v)
			if err != nil {
				return err
			}
			s.by[p.Name+"."+v.Name] = x
		}
	}
	return nil
}

// analyzeDir is analyze without a *testing.T.
func analyzeDir(dir string) ([]*ir.Package, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	p, err := build.Open(project.OS(), filepath.ToSlash(abs), build.Options{})
	if err != nil {
		return nil, err
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	if n := a.Result().Summary.Errors; n > 0 {
		return nil, fmt.Errorf("%s does not check: %d errors", dir, n)
	}
	return a.IR(), nil
}

// sampleOf is inputOf and Encode without a *testing.T.
func sampleOf(p *ir.Package, v *ir.Value) (sample, error) {
	methods, _ := ir.DataMethods(p)
	in := &binwire.Input{Pkg: p, Value: v, Methods: methods}
	if v.Name == p.FnsValue {
		fns, err := ir.PackageFns(p.Fns)
		if err != nil {
			return sample{}, err
		}
		in.Fns = fns
	}
	b, err := binwire.Encode(in)
	if err != nil {
		return sample{}, fmt.Errorf("%s.%s: %w", p.Name, v.Name, err)
	}
	return sample{p: p, v: v, file: b}, nil
}

// seedOf is a sample's index in names.
func (s *fuzzSet) seedOf(name string) int { return slices.Index(s.names, name) }

// pick is the sample the fuzzed index i selects.
func (s *fuzzSet) pick(i uint8) sample { return s.by[s.names[int(i)%len(s.names)]] }

// addFiles seeds f with every sample's file, every TestRefusals mutant that is a byte edit, and the hostile
// directory's files (named by their sample as a prefix); recompute both checksums after each mutation, or the CRC
// refuses everything and the fuzzer tests nothing (the mutants of refusalCases reseal themselves).
func (s *fuzzSet) addFiles(f *testing.F) {
	for i, n := range s.names {
		f.Add(uint8(i), slices.Clone(s.by[n].file))
	}
	for _, c := range refusalCases {
		if c.mutate == nil {
			continue
		}
		name := c.sample
		if c.against != "" {
			name = c.against
		}
		f.Add(uint8(s.seedOf(name)), c.mutate(slices.Clone(s.by[c.sample].file)))
	}
	ents, _ := os.ReadDir(hostileDir)
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(hostileDir, e.Name()))
		if err != nil {
			continue
		}
		for i, n := range s.names {
			if strings.HasPrefix(e.Name(), n+".") || strings.HasPrefix(e.Name(), n+"_") {
				f.Add(uint8(i), b)
			}
		}
	}
}

// sealed is b with its checksums recomputed (BINARY.md §5.4, §5.8), a file too short for a head as it is.
func sealed(b []byte) []byte {
	if len(b) < 32 {
		return b
	}
	return reseal(b)
}

// mutant is a seed file under the mutation op at at with x and n, resealed.
func mutant(file []byte, op uint8, at uint32, x, n byte) []byte {
	b := slices.Clone(file)
	i := int(at) % len(b)
	switch op % opCount {
	case opSetByte:
		b[i] = x
	case opSetWord:
		if i+4 <= len(b) {
			put32(b, i, int(at)^int(x))
		}
	case opFlipBit:
		b[i] ^= 1 << (x % 8)
	case opDelete:
		b = slices.Delete(b, i, min(i+int(n%16)+1, len(b)))
	case opInsert:
		b = slices.Insert(b, i, bytes.Repeat([]byte{x}, int(n%16)+1)...)
	case opSetBody:
		if h := headSize(b); h >= 0 && h < len(b) {
			b[h+int(at)%(len(b)-h)] = x
		}
	case opCut:
		b = b[:i]
	}
	return sealed(b)
}

// checkDecode is FuzzBinDecode's property: a value or a *RefusalError, and an accepted file re-encodes to its bytes.
func checkDecode(t *testing.T, s sample, file []byte) *binwire.Doc {
	doc, err := throughVerdict(file, s.p, s.v, nil)
	var r *binwire.RefusalError
	if err != nil {
		if !errors.As(err, &r) {
			t.Fatalf("%s: %v, want a value or a refusal", s.v.Name, err)
		}
		return nil
	}
	again, err := binwire.Reencode(doc)
	if err != nil || !bytes.Equal(again, file) {
		t.Fatalf("%s: re-encode (%v):\n%x\nwant:\n%x", s.v.Name, err, again, file)
	}
	return doc
}

// fuzzSetOf is the loaded samples, a failure to load ending the target.
func fuzzSetOf(f *testing.F) *fuzzSet {
	s, err := fuzzSamples()
	if err != nil {
		f.Fatal(err)
	}
	return s
}

// BINARY.md §8 (BIN-26; ADR-0028 §3 BIN-FUZZ): arbitrary bytes against a sample's value give a value or a refusal, never a panic, and an accepted file re-encodes to its bytes.
func FuzzBinDecode(f *testing.F) {
	set := fuzzSetOf(f)
	set.addFiles(f)
	f.Fuzz(func(t *testing.T, i uint8, file []byte) { checkDecode(t, set.pick(i), file) })
}

// BINARY.md §8 (BIN-26; ADR-0028 §3 BIN-FUZZ): the property of FuzzBinDecode over structure-aware mutants of the seeds, both checksums recomputed.
func FuzzBinMutate(f *testing.F) {
	set := fuzzSetOf(f)
	for i := range set.names {
		for op := range uint8(opCount) {
			f.Add(uint8(i), op, uint32(i)*7+uint32(op), byte(i)+op, op+1)
		}
	}
	f.Fuzz(func(t *testing.T, i, op uint8, at uint32, x, n byte) {
		s := set.pick(i)
		checkDecode(t, s, mutant(s.file, op, at, x, n))
	})
}

// BINARY.md §2 (BIN-01; ADR-0028 adjudication A7, §3 BIN-FUZZ): an accepted file's Doc.Document succeeds, is deterministic and is valid JSON whose $schema is the value's.
func FuzzBinRoundTrip(f *testing.F) {
	set := fuzzSetOf(f)
	set.addFiles(f)
	f.Fuzz(func(t *testing.T, i uint8, file []byte) {
		s := set.pick(i)
		doc := checkDecode(t, s, file)
		if doc == nil {
			return
		}
		first, err := doc.Document()
		if err != nil {
			t.Fatalf("%s: Document: %v", s.v.Name, err)
		}
		second, err := doc.Document()
		if err != nil || !bytes.Equal(first, second) {
			t.Fatalf("%s: Document not deterministic (%v):\n%s\n%s", s.v.Name, err, first, second)
		}
		var head struct {
			Schema string `json:"$schema"`
		}
		if err := json.Unmarshal(first, &head); err != nil || head.Schema != s.v.Schema {
			t.Fatalf("%s: Document $schema %q (%v), want %q:\n%s", s.v.Name, head.Schema, err, s.v.Schema, first)
		}
	})
}
