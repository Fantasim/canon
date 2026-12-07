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
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// hostileDir and verdictsFile are where GOLDEN-BINVERDICT writes its hostile set and the list of its files.
const (
	hostileDir   = "hostile"
	verdictsFile = "expected/verdicts.txt"
	verdictMark  = "== "
	heldPrefix   = "held="
	maxSamples   = 256
	maxFaults    = 3
	seedsPerFile = 4
)

// fuzzSeeds are the samples' names, the targets' index into them, and their files.
type fuzzSeeds struct {
	all   map[string]sample
	names []string
}

// seedsOf loads the samples; the index of a fuzzed value is a uint8, so more than 256 of them end the target.
func seedsOf(f *testing.F) fuzzSeeds {
	all := samples(f)
	names := sortedNames(all)
	if len(names) > maxSamples {
		f.Fatalf("%d samples, the targets index at most %d", len(names), maxSamples)
	}
	return fuzzSeeds{all, names}
}

// pick is the sample the fuzzed index i selects.
func (s fuzzSeeds) pick(i uint8) sample { return s.all[s.names[int(i)%len(s.names)]] }

// indexOf is a sample's index; a name with none ends the target.
func (s fuzzSeeds) indexOf(f *testing.F, name string) uint8 {
	i := slices.Index(s.names, name)
	if i < 0 {
		f.Fatalf("no sample %s", name)
	}
	return uint8(i)
}

// addFiles seeds f with every sample's file, every TestRefusals file (resealed) and the hostile files verdicts.txt lists.
func (s fuzzSeeds) addFiles(f *testing.F) {
	for i, n := range s.names {
		f.Add(uint8(i), slices.Clone(s.all[n].file))
	}
	for _, c := range refusalCases {
		file, v := c.fileOf(f, s.all)
		f.Add(s.indexOf(f, v.p.Name+"."+v.v.Name), file)
	}
	s.addHostile(f)
}

// addHostile seeds f from `== <path> <value> held=<tables>` lines of verdicts.txt, a path relative to the vectors
// directory. A hostile file without a line, a line naming an unknown value or a missing path fails; only an absent
// verdicts.txt means the set is not there yet.
func (s fuzzSeeds) addHostile(f *testing.F) {
	text, err := os.ReadFile(filepath.Join(vectorsDir, verdictsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		f.Fatal(err)
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(text), "\n") {
		fields := strings.Fields(line)
		if !strings.HasPrefix(line, verdictMark) || len(fields) < 3 {
			continue
		}
		b, err := os.ReadFile(filepath.Join(vectorsDir, filepath.FromSlash(fields[1])))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(s.indexOf(f, fields[2]), b)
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
}

// checkDecode is FuzzBinDecode's property: a value or a *RefusalError, Decode and Verdict agreeing, and an accepted file re-encodes to its bytes.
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

// BINARY.md §8 (BIN-26; ADR-0028 §3 BIN-FUZZ, §9.6): the property of FuzzBinDecode over bindiff.Mutate's mutants of the seeds, 1 to 3 faults, both checksums recomputed.
func FuzzBinMutate(f *testing.F) {
	set := seedsOf(f)
	for i := range set.names {
		for n := range uint64(seedsPerFile) {
			f.Add(uint8(i), n, uint8(n))
		}
	}
	f.Fuzz(func(t *testing.T, i uint8, seed uint64, k uint8) {
		s := set.pick(i)
		checkDecode(t, s, bindiff.Mutate(s.file, seed, 1+int(k)%maxFaults).File)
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
