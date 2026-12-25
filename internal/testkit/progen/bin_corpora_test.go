package progen_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

// The corpora make fuzz-binary replays: the kept corpora of fuzz-bin-reader and fuzz-c-reader, and FuzzOpenBinary's
// directories, each list separated by the OS's list separator.
var (
	flagBinCorpus  = flag.String("progen.bincorpus", "", "the kept corpus directories of make fuzz-bin-reader and fuzz-c-reader, replayed by TestBinCorpora")
	flagOpenCorpus = flag.String("progen.opencorpus", "", "FuzzOpenBinary's corpus directories, replayed by TestBinCorpora")
)

// TestBinCorpora is ADR-0028 §9.10 phase B's replay of the fuzzers' corpora through the acceptance package's readers.
func TestBinCorpora(t *testing.T) {
	if *flagBinCorpus == "" && *flagOpenCorpus == "" {
		t.Skip("no corpus directory given (-progen.bincorpus, -progen.opencorpus): make fuzz-binary runs it")
	}
	b, err := buildBin(fixture.Project(t, examplesDir), exampleRoots(), binAcceptance)
	if err != nil {
		t.Fatal(err)
	}
	names := b.valueNames(binAcceptance[0])
	inputs := corpusInputs(t, names)
	if len(inputs) == 0 {
		t.Fatalf("the corpora %q and %q hold no input: a replay of nothing is not a pass", *flagBinCorpus, *flagOpenCorpus)
	}
	work := t.TempDir()
	drivers, errs := b.drivers(t, filepath.Join(work, binWorkDir), cBuildsAll(t))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if missing := missingTargets(drivers); len(missing) > 0 {
		t.Fatalf("no driver of %v was built", missing)
	}
	d := diffAll(drivers, work, func(d *bdriver) ([]bcase, error) { return corpusCases(d, inputs) })
	for _, f := range d.failures {
		t.Errorf("%s", f)
	}
	met, _ := d.firstMet()
	t.Logf("TestBinCorpora: %d inputs, %d drivers, %d files read, each compared with binwire.Verdict; %d skipped (%s); first refusals: %s",
		len(inputs), len(drivers), d.read, d.skipped, binNeverBit, met)
}

// valueNames are the sorted names of the values of package pkg emit bin wrote a file of.
func (b *bbuilt) valueNames(pkg string) []string {
	var names []string
	for _, f := range b.files {
		if f.p != nil && f.v != nil && f.p.Name == pkg {
			names = append(names, f.v.Name)
		}
	}
	slices.Sort(names)
	return names
}

// binInput is a corpus file read as one value: its name, its bytes, and the corpus file it came from.
type binInput struct {
	value, label string
	data         []byte
}

// corpusInputs are the inputs of every corpus directory given, each as it is and resealed: a libFuzzer input is the value
// byte 0 picks among names and the file after it (the binfuzz contract of internal/gen/cpp and internal/gen/c); a FuzzOpenBinary input, every value.
func corpusInputs(t *testing.T, names []string) []binInput {
	t.Helper()
	var out []binInput
	for _, dir := range filepath.SplitList(*flagBinCorpus) {
		for _, p := range namedCorpus(t, dir) {
			in, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if len(in) > 0 {
				out = append(out, both(names[int(in[0])%len(names)], p, in[1:])...)
			}
		}
	}
	for _, dir := range filepath.SplitList(*flagOpenCorpus) {
		for _, p := range corpusFiles(t, dir) {
			data, err := goCorpusBytes(p)
			if err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			for _, name := range names {
				out = append(out, both(name, p, data)...)
			}
		}
	}
	return out
}

// both are file read as value name as it is and resealed.
func both(name, label string, file []byte) []binInput {
	return []binInput{{name, label, file}, {name, label + binResealed, bindiff.Reseal(bytes.Clone(file))}}
}

// namedCorpus are the files of a corpus directory named by -progen.bincorpus, its count logged: one that is missing or holds no file fails.
func namedCorpus(t *testing.T, dir string) []string {
	t.Helper()
	out := corpusFiles(t, dir)
	if len(out) == 0 {
		t.Fatalf("the corpus %s is missing or holds no file", dir)
	}
	t.Logf("corpus %s: %d files", dir, len(out))
	return out
}

// corpusFiles are the files under dir in path order; a directory that does not exist holds none.
func corpusFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	if dir == "" {
		return nil
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// goCorpusBytes is the one []byte argument of a Go fuzz corpus file (`go test fuzz v1`, then `[]byte("…")`).
func goCorpusBytes(p string) ([]byte, error) {
	text, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	if len(lines) != halvesOf || lines[0] != goCorpusHead {
		return nil, errBinCorpus
	}
	quoted, ok := strings.CutPrefix(lines[1], goCorpusBytesOpen)
	quoted, ok2 := strings.CutSuffix(quoted, ")")
	s, err := strconv.Unquote(quoted)
	if !ok || !ok2 || err != nil {
		return nil, fmt.Errorf("%w: %v", errBinCorpus, err)
	}
	return []byte(s), nil
}

// corpusCases are the inputs of a value d opens, as cases of d's package.
func corpusCases(d *bdriver, inputs []binInput) ([]bcase, error) {
	vs, err := readerValues(d)
	if err != nil {
		return nil, err
	}
	var out []bcase
	for _, in := range inputs {
		if i := slices.IndexFunc(vs, func(v *ir.Value) bool { return v.Name == in.value }); i >= 0 {
			out = append(out, bcase{vs[i], in.data, in.value + " " + in.label})
		}
	}
	return out, nil
}
