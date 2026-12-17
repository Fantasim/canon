package golden

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// What TestBinaryVerdicts reads and reports.
const (
	verdictMutants = 64
	reportedFiles  = 3
	clipAt         = 400
	nameFmt        = "%s %s %s"
)

// driven is a file a driver reads: its name, the value it is a file of, its bytes and the verdict the reader must give it.
type driven struct {
	name  string
	value string
	data  []byte
	want  bindiff.Result
}

// recordsOf reads b's verdicts.txt, which the tests of the harness keep equal to what binwire.Verdict gives.
func (b *binBuilt) recordsOf(t *testing.T) []verdictRec {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(b.dir, filepath.FromSlash(verdictsPath)))
	if err != nil {
		t.Fatal(err)
	}
	return parseVerdicts(t, string(text))
}

// wanted is the verdict a reader of mode must give the file of r: the strict verdict, or the TypeScript-mode one.
func wanted(r verdictRec, mode binwire.Mode) bindiff.Result {
	if mode == binwire.TypeScript {
		return r.ts
	}
	return r.strict
}

// bytesOf is the file r lists: a hostile file under the project's directory, a good file its value's bytes.
func (b *binBuilt) bytesOf(t *testing.T, r verdictRec, bv binValue) []byte {
	t.Helper()
	if !strings.HasPrefix(r.path, hostileDir+"/") {
		return bv.file
	}
	body, err := os.ReadFile(filepath.Join(b.dir, filepath.FromSlash(r.path)))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// corpus is the files x reads (ADR-0028 §9.6 Decision 2): each file verdicts.txt lists of a value x's emit selects, its verdict there in x's mode (and equal to binwire.Verdict's), and, unless x is a sanitized build, verdictMutants seeded mutants of each good file, their verdicts binwire.Verdict's alone.
func (b *binBuilt) corpus(t *testing.T, x *binExe, recs []verdictRec) []driven {
	t.Helper()
	var out []driven
	for _, v := range x.values(t) {
		bv, ok := b.valueOf(x.p.Name, v.Name)
		if !ok && b.dir != "" {
			t.Fatalf("%s.%s: the emit selects it and no emit bin writes it", x.p.Name, v.Name)
		}
		if !ok {
			continue
		}
		name := fmt.Sprintf(valueFmt, x.p.Name, v.Name)
		if b.dir == "" {
			out = append(out, b.goodOf(t, x, bv))
		}
		for _, r := range recs {
			if r.value != name {
				continue
			}
			file := b.bytesOf(t, r, bv)
			ref, err := bindiff.Reference(x.p, v, file, x.mode, x.held)
			if err != nil {
				t.Fatal(err)
			}
			if !bindiff.Agree(wanted(r, x.mode), ref) || !slices.Equal(r.held, heldNames(x.held)) {
				t.Errorf("%s: verdicts.txt (held %v) differs from binwire.Verdict (held %v) in %s mode:\n%s\n%s", r.path, r.held, heldNames(x.held), modeNames[x.mode], clip(wanted(r, x.mode).Text()), clip(ref.Text()))
			}
			out = append(out, driven{r.path, v.Name, file, ref})
		}
		if !x.sanitized {
			out = append(out, b.mutantsOf(t, x, bv, verdictMutants)...)
		}
	}
	return out
}

// goodOf is bv's good file with the verdict binwire.Verdict gives it in x's mode, for a project that has no verdicts.txt.
func (b *binBuilt) goodOf(t *testing.T, x *binExe, bv binValue) driven {
	t.Helper()
	ref, err := bindiff.Reference(x.p, bv.v, bv.file, x.mode, x.held)
	if err != nil {
		t.Fatal(err)
	}
	return driven{fmt.Sprintf("%s.%s good", x.p.Name, bv.v.Name), bv.v.Name, bv.file, ref}
}

// mutantsOf are the seeded mutants of bv's good file with the verdict binwire.Verdict gives each in x's mode, n of them.
func (b *binBuilt) mutantsOf(t *testing.T, x *binExe, bv binValue, n int) []driven {
	t.Helper()
	var out []driven
	for i, m := range bindiff.Mutants(bv.file, n) {
		ref, err := bindiff.Reference(x.p, bv.v, m.File, x.mode, x.held)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, driven{fmt.Sprintf("%s.%s mutant %d %v", x.p.Name, bv.v.Name, i, m.Ops), bv.v.Name, m.File, ref})
	}
	return out
}

// clip is the head of a verdict text, for a failure message.
func clip(s string) string {
	if len(s) > clipAt {
		return s[:clipAt] + "..."
	}
	return s
}

// check runs x on files and fails t for each whose verdict is not the one wanted, in full text.
func (x *binExe) check(t *testing.T, files []driven) {
	t.Helper()
	dir := t.TempDir()
	datas, values := make([][]byte, len(files)), make([]string, len(files))
	for i, f := range files {
		datas[i], values[i] = f.data, f.value
	}
	reqs := requests(t, dir, values, datas)
	got, err := x.drive(reqs)
	if err != nil {
		t.Fatalf("%s: %v", x.name, err)
	}
	want := make([]bindiff.Result, len(files))
	for i, f := range files {
		want[i] = f.want
		want[i].Path = reqs[i].Path
	}
	bad, err := bindiff.Compare(got, want)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range bad[:min(len(bad), reportedFiles)] {
		at := slices.IndexFunc(reqs, func(r bindiff.Request) bool { return r.Path == d.Path })
		t.Errorf("%s: %s\n driver:  %s\n binwire: %s", x.name, files[at].name, clip(d.Got), clip(d.Want))
	}
	if len(bad) > 0 {
		t.Errorf("%s %s: %d of %d files differ", x.name, x.p.Name, len(bad), len(files))
	}
}

// modeNames are the names of the modes a verdict is judged in.
var modeNames = map[binwire.Mode]string{binwire.Strict: "strict", binwire.TypeScript: "typescript"}

// The reasons a target does not read a value of verdicts.txt (ADR-0028 §9.8's reviewed constant).
const (
	noDataEmit  = "package functions: a data emit refuses them, and its package has no code emit; binwire alone reads it"
	notSelected = "a list: a data emit selects only tables, keyed lists and records; binwire alone reads it"
	tsBeyond    = "a UInt64 past 2^53, which a TypeScript module refuses to hold"
)

// undriven are, by project and target, the values verdicts.txt lists that no driver of that target reads, each with its reason: ADR-0028 §9.8's "reviewed constant". TestBinaryVerdicts fails when the values a target does not drive are not these. coded.rewards, a plain list (Vector 10), is among them for every target.
var undriven = map[string]map[ir.Target]map[string]string{
	acceptancePkgs: {
		ir.TargetGo:  {"features.binary.fns.carrier": noDataEmit, "features.binary.fns.steps": noDataEmit},
		ir.TargetCpp: {"features.binary.fns.carrier": noDataEmit, "features.binary.fns.steps": noDataEmit},
		ir.TargetTS:  {"features.binary.fns.carrier": noDataEmit, "features.binary.fns.steps": noDataEmit},
	},
	vectorsName: {
		ir.TargetGo:  {"flow.statuses": noDataEmit, "coded.rewards": notSelected},
		ir.TargetCpp: {"flow.statuses": noDataEmit, "coded.rewards": notSelected},
		ir.TargetTS:  {"flow.statuses": noDataEmit, "coded.rewards": notSelected, "vec.scalars": tsBeyond},
	},
}

// checkUndriven fails t for each target whose undriven values of verdicts.txt (recs) are not the constant's.
func (b *binBuilt) checkUndriven(t *testing.T, recs []verdictRec) {
	t.Helper()
	listed := map[string]bool{}
	for _, r := range recs {
		listed[r.value] = true
	}
	for _, target := range readerTargets {
		driven := map[string]bool{}
		for _, x := range b.readers(t) {
			if x.target != target || x.sanitized {
				continue
			}
			for _, v := range x.values(t) {
				driven[fmt.Sprintf(valueFmt, x.p.Name, v.Name)] = true
			}
		}
		var got []string
		for v := range listed { //canon:unordered sorted next
			if !driven[v] {
				got = append(got, v)
			}
		}
		slices.Sort(got)
		if want := slices.Sorted(maps.Keys(undriven[b.name][target])); !slices.Equal(got, want) {
			t.Errorf("%s: the values of verdicts.txt that the %v drivers do not read are %v, the constant says %v", b.name, target, got, want)
		}
	}
}

// CONFORMANCE.md §9.1, §9.3, §9.4 (ADR-0028 §9.1, §9.6, §9.8; DECISIONS 689): the Go, C++ (g++ and clang++ at -O2, and the files of verdicts.txt again under the sanitizers) and TypeScript drivers read the vectors' and the acceptance package's binary files, both hostile sets (the tie files among them) and 64 seeded mutants of each good file, and give each the verdict verdicts.txt lists (its `TS:` line for TypeScript) and binwire.Verdict gives in the driver's mode with its held-id set, in full text, offsets included. The values a target does not read are the reviewed constant `undriven`, each with its reason (a package with functions, the plain list coded.rewards, the TypeScript copy of vec.scalars), and the test fails when the driven set differs from it. A @reload value is not read by the Go and C++ drivers (no public Open, CODEGEN.md §5.9), whose snapshot loaders gen/go's TestBinSnapshotRefs and TestBinReadUnsetSnapshot and gen/cpp's TestBinReadSnapshotOrder, TestBinReadIDSnapshot and TestBinReadUnsetSnapshot read in binary; TypeScript reads it with open<V>.
func TestBinaryVerdicts(t *testing.T) {
	driversRun := 0
	subjects := append([]*binBuilt{acceptance(t), vectors(t)}, otherExamples(t)...)
	for _, b := range subjects {
		var recs []verdictRec
		if b.dir != "" {
			recs = b.recordsOf(t)
			b.checkUndriven(t, recs)
		}
		for _, x := range b.readers(t) {
			t.Run(fmt.Sprintf(nameFmt, b.name, x.name, x.p.Name), func(t *testing.T) {
				files := b.corpus(t, x, recs)
				if len(files) == 0 && b.dir != "" {
					t.Fatalf("%s drives no file", x.p.Name)
				}
				if len(files) == 0 {
					t.Logf("%s holds only @reload values, which Go and C++ have no public Open for", x.p.Name)
					return
				}
				x.check(t, files)
				t.Logf("%d files", len(files))
			})
			driversRun++
		}
	}
	if driversRun == 0 {
		t.Fatal("no driver ran")
	}
}
