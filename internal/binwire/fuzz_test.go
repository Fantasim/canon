package binwire_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/types"
)

// hostileDir and verdictsFile are where GOLDEN-BINVERDICT writes its hostile set and the list of its files.
const (
	hostileDir    = "hostile"
	verdictsFile  = "expected/verdicts.txt"
	verdictMark   = "== "
	minLineFields = 3
	maxSamples    = 256
	maxFaults     = 3
	seedsPerFile  = 4
)

// base is one seed file and the name of the sample it is read against.
type base struct {
	name string
	file []byte
}

// fuzzSeeds are the samples, their names (the index FuzzBinDecode and FuzzBinRoundTrip fuzz) and the seed files: the
// samples' files, then every TestRefusals file, then the hostile files (the index FuzzBinMutate fuzzes).
type fuzzSeeds struct {
	all   map[string]sample
	names []string
	bases []base
}

// seedsOf loads the samples and the seed files; an index is a uint8, so more than 256 of either end the target.
func seedsOf(f *testing.F) fuzzSeeds {
	all := samples(f)
	s := fuzzSeeds{all: all, names: sortedNames(all)}
	for _, n := range s.names {
		s.bases = append(s.bases, base{n, all[n].file})
	}
	for _, c := range refusalCases {
		file, v := c.fileOf(f, all)
		s.bases = append(s.bases, base{v.p.Name + "." + v.v.Name, file})
	}
	s.bases = append(s.bases, s.hostile(f)...)
	if len(s.names) > maxSamples || len(s.bases) > maxSamples {
		f.Fatalf("%d samples and %d seed files, the targets index at most %d", len(s.names), len(s.bases), maxSamples)
	}
	return s
}

// pick is the sample the fuzzed index i selects.
func (s fuzzSeeds) pick(i uint8) sample { return s.all[s.names[int(i)%len(s.names)]] }

// pickBase is the seed file the fuzzed index i selects and its sample.
func (s fuzzSeeds) pickBase(i uint8) (sample, []byte) {
	b := s.bases[int(i)%len(s.bases)]
	return s.all[b.name], b.file
}

// indexOf is a sample's index; a name with none ends the target.
func (s fuzzSeeds) indexOf(f *testing.F, name string) uint8 {
	i := slices.Index(s.names, name)
	if i < 0 {
		f.Fatalf("no sample %s", name)
	}
	return uint8(i)
}

// addFiles seeds f with every seed file.
func (s fuzzSeeds) addFiles(f *testing.F) {
	for _, b := range s.bases {
		f.Add(s.indexOf(f, b.name), slices.Clone(b.file))
	}
}

// hostile reads the hostile files from `== <path> <value> held=<tables>` lines of verdicts.txt, a path relative to
// the vectors directory. A line of fewer than three fields, a line naming an unknown value, a missing path and a
// hostile file without a line fail; only an absent verdicts.txt or hostile directory means the set is not there yet.
func (s fuzzSeeds) hostile(f *testing.F) []base {
	text, err := os.ReadFile(filepath.Join(vectorsDir, verdictsFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.Fatal(err)
	}
	var out []base
	listed := map[string]bool{}
	for _, line := range strings.Split(string(text), "\n") {
		if !strings.HasPrefix(line, verdictMark) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < minLineFields {
			f.Fatalf("%s: line %q has fewer than %d fields", verdictsFile, line, minLineFields)
		}
		b, err := os.ReadFile(filepath.Join(vectorsDir, filepath.FromSlash(fields[1])))
		if err != nil {
			f.Fatal(err)
		}
		s.indexOf(f, fields[2])
		out = append(out, base{fields[2], b})
		listed[fields[1]] = true
	}
	err = filepath.WalkDir(filepath.Join(vectorsDir, hostileDir), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(vectorsDir, p)
		if rel = filepath.ToSlash(rel); err == nil && !listed[rel] {
			f.Errorf("hostile file %s has no line in %s", rel, verdictsFile)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.Fatal(err)
	}
	return out
}

// checkDecode is FuzzBinDecode's property: a value or a *RefusalError whose arguments fit its E8154 variant (the finding renders), Decode and Verdict agreeing, and an accepted file re-encodes to its bytes.
func checkDecode(t *testing.T, s sample, file []byte) *binwire.Doc {
	doc, err := throughVerdict(file, s.p, s.v, nil)
	var r *binwire.RefusalError
	if errors.Is(err, errDisagree) {
		t.Fatalf("%s: Decode and Verdict disagree: %v", s.v.Name, err)
	}
	if err != nil {
		if !errors.As(err, &r) {
			t.Fatalf("%s: %v, want a value or a refusal", s.v.Name, err)
		}
		if _, err := diag.E8154.AtVariant(r.Variant, append([]any{s.v.Name + types.BinaryDataExt}, r.Args...)...); err != nil {
			t.Fatalf("%s: %s: %v", s.v.Name, r.Variant, err)
		}
		return nil
	}
	again, err := binwire.Reencode(doc)
	if err != nil || !bytes.Equal(again, file) {
		t.Fatalf("%s: re-encode (%v):\n%x\nwant:\n%x", s.v.Name, err, again, file)
	}
	return doc
}

// BINARY.md §8 (BIN-26; ADR-0028 §3 BIN-FUZZ): arbitrary bytes against a sample's value give a value or a refusal, never a panic, and an accepted file re-encodes to its bytes.
func FuzzBinDecode(f *testing.F) {
	set := seedsOf(f)
	set.addFiles(f)
	f.Fuzz(func(t *testing.T, i uint8, file []byte) { checkDecode(t, set.pick(i), file) })
}

// BINARY.md §8 (BIN-26; ADR-0028 §3 BIN-FUZZ, §9.6): the property of FuzzBinDecode over bindiff.Mutate's mutants of the seed files (samples, TestRefusals files, hostile files), 1 to 3 faults, checksums recomputed except in 1 mutant in 20, left stale.
func FuzzBinMutate(f *testing.F) {
	set := seedsOf(f)
	for i := range set.bases {
		for n := range uint64(seedsPerFile) {
			f.Add(uint8(i), n, uint8(n))
		}
	}
	f.Fuzz(func(t *testing.T, i uint8, seed uint64, k uint8) {
		s, file := set.pickBase(i)
		checkDecode(t, s, bindiff.Mutate(file, seed, 1+int(k)%maxFaults).File)
	})
}

// BINARY.md §2 (BIN-01; ADR-0028 adjudication A7, §3 BIN-FUZZ): an accepted file's Doc.Document succeeds, is deterministic and is valid JSON whose $schema is the value's.
func FuzzBinRoundTrip(f *testing.F) {
	set := seedsOf(f)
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
