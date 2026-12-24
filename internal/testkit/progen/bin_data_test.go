package progen_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"testing"
)

// TestBinData is IMPLEMENTATION-PLAN.md §7.7 item 6 (ADR-0028 §9.10, A7 (a)): canon decode of each file is emit json's.
func TestBinData(t *testing.T) {
	from, to := cases(shortBinData)
	if *flagN > 0 { // a nightly run, which has the process to itself
		defer debug.SetGCPercent(debug.SetGCPercent(suiteGC))
	}
	seen := map[string]int{}
	for i := from; i < to; i++ {
		seed := caseSeed(suiteBinData, i)
		announce(suiteBinData, testBinData, i, seed)
		p := genBinProgram(seed, i)
		for c, k := range binDataCase(t, p) { //canon:unordered sums
			seen[c] += k
		}
	}
	judgeBinRows(t, seen, to-from, nil)
}

// binDataCase builds program p alone and checks each of its files; it returns the constructs of the files written.
func binDataCase(t *testing.T, p *bprog) map[string]int {
	t.Helper()
	dir, err := writeBinProgs([]*bprog{p})
	defer os.RemoveAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildBin(dir, nil, nil)
	if err != nil {
		t.Errorf("%s case %d seed %d: the program does not build: %v\n%s", suiteBinData, p.i, p.seed, err, p.files[p.name+"/"+p.name+canonExt])
		return nil
	}
	got := map[string]int{}
	for _, f := range b.files {
		if err := decodeEqualsJSON(b, f); err != nil {
			t.Errorf("%s case %d seed %d: %s: %v", suiteBinData, p.i, p.seed, f.path, err)
			continue
		}
		for _, c := range p.tags[f.p.Name+"."+f.v.Name] {
			got[c]++
		}
	}
	return got
}

// decodeEqualsJSON writes f where emit bin would and decodes it with `canon decode` over the project: its document
// must be emit json's file.
func decodeEqualsJSON(b *bbuilt, f bfile) error {
	want, ok := b.jsonTwin(f)
	if !ok {
		return errBinNoTwin
	}
	name := filepath.Join(b.dir, filepath.FromSlash(f.path))
	if err := writeTypedFile(name, f.data); err != nil {
		return err
	}
	res, err := b.open.Decode(context.Background(), filepath.ToSlash(name), nil)
	if err != nil {
		return err
	}
	if res.Check.Summary.Errors > 0 || res.Document == nil {
		return fmt.Errorf("%w: %s", errBinUndecoded, errorFindings(res.Check.List))
	}
	if !bytes.Equal(res.Document, want) {
		return fmt.Errorf("%w:\n%s\nemit json:\n%s", errBinDocument, clip(string(res.Document)), clip(string(want)))
	}
	return nil
}

// judgeBinRows fails a run of n cases whose files miss a coverage row, but those except names, once n holds a case
// per production: each row at least once per nightly seed.
func judgeBinRows(t *testing.T, seen map[string]int, n int, except []string) {
	t.Helper()
	if n < len(binProds) {
		return
	}
	for _, c := range missingRows(seen, except) {
		t.Errorf("coverage: no file of this run's %d cases holds %s", n, c)
	}
}

// missingRows are the coverage rows seen does not count, but those except names.
func missingRows(seen map[string]int, except []string) []string {
	var out []string
	for _, c := range binRows() {
		if seen[c] == 0 && !slices.Contains(except, c) {
			out = append(out, c)
		}
	}
	return out
}
