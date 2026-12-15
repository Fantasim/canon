package binwire_test

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	tieMark      = ".tie."
	tieFileFmt   = "%s.%s.%s.cbin"
	tieFilePerm  = 0o644
	tieDirPerm   = 0o755
	tieSamplePfx = "tie."
)

// binwireAlone are the vectors' values no generated reader reads: flow.statuses holds package functions (E8013) and coded.rewards is a plain list (E8015). A tie file from one would be read by binwire alone, so none is taken from them.
var binwireAlone = []string{"flow.statuses", "coded.rewards"}

// neverTies are the pairs whose first fault needs a Never? field, which no vector holds (DECISIONS 690): TestHostileTies builds them from fix.nev, and each reader's TestBinDriverNeverArea drives their order on value m.
var neverTies = []bindiff.Tie{{First: "bitSet", Second: "neverPresent"}, {First: "absentBit", Second: "neverPresent"}}

// vectorPackages are the packages of BINARY.md §11's vectors.
var vectorPackages = []string{"vec", "coded", "flow"}

// tieFile is one tie file, kept for the pair it closes: the smallest of the vectors' values that has one, then the first by name.
type tieFile struct {
	name string
	file []byte
}

// tieFiles are the files of the order's ties (ADR-0028 §9.6, bindiff.Ties) that the vectors' values have room for, by file name `<package>.<value>.tie.<first>.<second>.cbin`: one per pair, each refused with its first and, the first's checks removed, with its second (Hostile checks it). A file that needs a held set is left out: the vectors' verdicts assume none.
func tieFiles(t *testing.T) map[string][]byte {
	t.Helper()
	all := samples(t)
	best := map[string]tieFile{}
	for _, name := range sortedNames(all) {
		s := all[name]
		if !slices.Contains(vectorPackages, s.p.Name) || slices.Contains(binwireAlone, name) {
			continue
		}
		cases, err := bindiff.Hostile(s.file, s.p, s.v, binwire.RemoveCheck)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, c := range cases {
			if cur, ok := best[c.Name]; strings.HasPrefix(c.Name, tieSamplePfx) && c.Held == nil && (!ok || len(c.File) < len(cur.file)) {
				best[c.Name] = tieFile{fmt.Sprintf(tieFileFmt, s.p.Name, s.v.Name, c.Name), c.File}
			}
		}
	}
	out := map[string][]byte{}
	for _, f := range best { //canon:unordered keyed by name
		out[f.name] = f.file
	}
	return out
}

// tiesOnDisk are the tie files of the vectors' hostile/ directory.
func tiesOnDisk(t *testing.T) map[string][]byte {
	t.Helper()
	dir := filepath.Join(vectorsDir, hostileDir)
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, e := range entries {
		if !strings.Contains(e.Name(), tieMark) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = b
	}
	return out
}

// ADR-0028 §9.6 (D-BINDIFF: one hostile file per tie the order closes, the pairs of TestFirstErrorOrder), §9.8: the vectors' hostile/ directory holds the tie files bindiff.Hostile builds from the vectors' values with binwire's RemoveCheck, which only this package reaches; `-update` writes them (golden's TestBinaryHostileGenerated lists them in verdicts.txt), and without it they are compared. It fails when a tie file is missing, changed or stale.
func TestVectorTieFiles(t *testing.T) {
	want := tieFiles(t)
	if n := len(bindiff.Ties()) - len(noTieFile) - len(neverTies); len(want) != n {
		t.Fatalf("%d tie files, want one for each of the %d pairs a vector can tie (noTieFile and neverTies name the others, with their reasons): %v", len(want), n, slices.Sorted(maps.Keys(want)))
	}
	if golden.Updating() {
		dir := filepath.Join(vectorsDir, hostileDir)
		if err := os.MkdirAll(dir, tieDirPerm); err != nil {
			t.Fatal(err)
		}
		for name := range tiesOnDisk(t) { //canon:unordered each file alone
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		for name, b := range want { //canon:unordered each file alone
			if err := os.WriteFile(filepath.Join(dir, name), b, tieFilePerm); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	got := tiesOnDisk(t)
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if b, ok := got[name]; !ok || !bytes.Equal(b, want[name]) {
			t.Errorf("%s is missing or differs from the file bindiff.Hostile builds (run -update, read the diff)", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is no tie file bindiff.Hostile builds", name)
		}
	}
}
