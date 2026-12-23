package progen_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// The planted bug, in each runtime: Go's and C++'s AddInt, SubInt and MulInt lose their overflow
// check (E4101) to the raw operator, TypeScript's canonInt its safe-range check (E8303).
const (
	plantGoFile  = "/rt/rt.go"
	plantGoHead  = "func %sInt(a, b int64) int64 {\n"
	plantGoRaw   = "\treturn a %s b\n}\n\nfunc %sChecked(a, b int64) int64 {\n"
	plantCppFile = "/canon_runtime.h"
	plantCppHead = "inline int64_t %sInt(int64_t a, int64_t b) {\n"
	plantCppRaw  = "    return static_cast<int64_t>(static_cast<uint64_t>(a) %s static_cast<uint64_t>(b));\n"
	plantTSFile  = ".generated.ts"
	plantTSHead  = "function canonInt(x: number): number {\n"
	plantTSRaw   = "  return x;\n"
	plantCases   = 12 // cases tried for one that every target catches
	plantTries   = 60 // shrink tries: enough to cut most units, within make check's budget
	exportFn     = "export fn "
)

// plantKinds are the targets the plant is caught on, one of each: a family, and for C++ the
// compiler, so that a compiler's run that never runs its binary is caught.
var plantKinds = []struct{ family, cc string }{{familyGo, ""}, {familyCpp, gxx}, {familyCpp, clangxx}, {familyTS, ""}}

// plantedOps are the integer helpers the plant swaps, and the operator each becomes.
var plantedOps = []struct{ helper, op string }{{"Add", "+"}, {"Sub", "-"}, {"Mul", "*"}}

// plantRuntime is the planted bug in the runtime file rel of any target; counts records each.
func plantRuntime(counts map[string]int) func(rel string, b []byte) []byte {
	return func(rel string, b []byte) []byte {
		swap := func(family, head, raw string) {
			if bytes.Contains(b, []byte(head)) {
				counts[family]++
				b = bytes.Replace(b, []byte(head), []byte(head+raw), 1)
			}
		}
		for _, p := range plantedOps {
			switch {
			case strings.HasSuffix(rel, plantGoFile):
				swap(familyGo, fmt.Sprintf(plantGoHead, p.helper), fmt.Sprintf(plantGoRaw, p.op, strings.ToLower(p.helper)))
			case strings.HasSuffix(rel, plantCppFile):
				swap(familyCpp, fmt.Sprintf(plantCppHead, p.helper), fmt.Sprintf(plantCppRaw, p.op))
			}
		}
		if strings.HasSuffix(rel, plantTSFile) {
			swap(familyTS, plantTSHead, plantTSRaw)
		}
		return b
	}
}

// plantTargets are Go v1, the first g++ and the first clang++ target, and node.
func plantTargets(t *testing.T) []ftarget {
	t.Helper()
	all := formulaTargets(t)
	var out []ftarget
	for _, k := range plantKinds {
		if i := slices.IndexFunc(all, func(tg ftarget) bool {
			return tg.family == k.family && (k.cc == "" || compilerName(tg.cc) == k.cc)
		}); i >= 0 {
			out = append(out, all[i])
		}
	}
	if len(out) < len(plantKinds) {
		t.Fatalf("the plant needs Go, g++, clang++ and TypeScript targets; found %d", len(out))
	}
	return out
}

// TestFormulasCatchesPlantedBug is DECISIONS 546 (D-FUZZFORMULAS)'s self-test (DECISIONS 261's judge).
// With each runtime's checked integer helpers swapped for raw operators, Go, g++, clang++, node must each
// report a code mismatch the unplanted build lacks; the Go one is shrunk and replayed.
func TestFormulasCatchesPlantedBug(t *testing.T) {
	t.Parallel()
	tg := plantTargets(t)
	counts := map[string]int{}
	plant := plantRuntime(counts)
	for i := range plantCases {
		p := genFormulaPkg(caseSeed(suiteFormulas, i), i)
		c := fcase{pkgs: []*fpkg{p}, tg: tg[:1], plant: plant, tries: plantTries}
		if !caughtByEach(judgeAll(c.files(), tg, plant), tg) {
			continue
		}
		for _, v := range judgeAll(c.files(), tg, nil) {
			if len(v.keys) > 0 {
				t.Fatalf("case %d fails without the planted bug: %v\n%s", i, v.keys, clip(v.Detail))
			}
		}
		checkShrunk(t, c, plantKey(tg[0].name))
		return
	}
	t.Fatalf("none of the first %d cases is caught by every target (runtimes planted: %v)", plantCases, counts)
}

// plantKey is the failure the plant gives on target: a code where a value was computed.
func plantKey(target string) string { return kindFormulaConform + " " + target + " " + shapeCode }

// caughtByEach tells verdicts holding the plant's key for every target.
func caughtByEach(vs []fverdict, targets []ftarget) bool {
	for _, tg := range targets {
		if !slices.ContainsFunc(vs, func(v fverdict) bool { return v.has(plantKey(tg.name)) }) {
			return false
		}
	}
	return true
}

// checkShrunk shrinks c for key and checks the result: smaller, still failing, signed with its
// target and its operations, and replayed from its archive alone.
func checkShrunk(t *testing.T, c fcase, key string) {
	t.Helper()
	small := shrinkFormula(c, key)
	v := finalVerdict(small, key)
	if v.Kind == "" {
		t.Fatalf("the shrunk case no longer fails with %q:\n%s", key, small.files().Names())
	}
	before, _ := c.files().Get(c.pkgs[0].name + "/" + c.pkgs[0].name + canonExt)
	after, _ := small.files().Get(c.pkgs[0].name + "/" + c.pkgs[0].name + canonExt)
	if bytes.Count(after, []byte(exportFn)) >= bytes.Count(before, []byte(exportFn)) || len(after) >= len(before) {
		t.Errorf("shrinking kept %d of %d bytes and %d of %d fns:\n%s", len(after), len(before), bytes.Count(after, []byte(exportFn)), bytes.Count(before, []byte(exportFn)), after)
	}
	t.Logf("shrunk from %d to %d bytes, signed %q:\n%s", len(before), len(after), v.Sig, after)
	if !strings.HasPrefix(v.Sig, key+" "+sigOps+" ") || !slices.ContainsFunc(plantedOps, func(p struct{ helper, op string }) bool { return slices.Contains(strings.Fields(v.Sig), p.op) }) {
		t.Errorf("signature %q: want %q, then the operations, a planted one among them", v.Sig, key)
	}
	name := filepath.Join(t.TempDir(), "planted.txtar")
	if err := os.WriteFile(name, formulaArchive(small, v).Format(), 0o644); err != nil {
		t.Fatal(err)
	}
	back, err := progen.ReadCounterexample(name)
	if err != nil {
		t.Fatal(err)
	}
	trial := fcase{pkgs: small.pkgs, only: small.only, keep: small.keep, tg: c.tg, plant: c.plant}
	if again := finalVerdict(trial, key); sigKey(again.Sig) != sigKey(back.Sig) {
		t.Errorf("replayed signature %q, archived %q", again.Sig, back.Sig)
	}
}

// TestMismatchShapes pins how a failed run of each target is read (DECISIONS 546): Go's and
// C++'s "[got], canon says … [want]" lines, TypeScript's assertion messages, C++'s float canary.
func TestMismatchShapes(t *testing.T) {
	code := string(diag.E4101.Def().Code)
	tests := []struct {
		family, out string
		want        []string
	}{
		{familyGo, "    c0_conformance_test.go:9: fn1(a=9) = 3 [], canon says 0 [" + code + "]\n--- FAIL", []string{shapeCode}},
		{familyGo, "fn1(a=1) = 3 [], canon says 4 []\n", []string{shapeValue}},
		{familyCpp, "c0: fn1(a=1) = 3 [], canon says 4 []\nc0: fn2(b=2) = 0 [" + code + "], canon says 2 []\n", []string{shapeCode, shapeValue}},
		{familyCpp, "c0: " + floatEnvironment + ": flush to zero\n", []string{shapeFault}},
		{familyTS, assertionError + " [ERR_ASSERTION]: fn1(a=1) = 3, " + canonSays + " 4\n", []string{shapeValue}},
		{familyTS, assertionError + " [ERR_ASSERTION]: fn1(a=1)\n+ actual - expected\n", []string{shapeCode}},
		{familyTS, "SyntaxError: Invalid left-hand side expression in prefix operation\n", []string{shapeFail}},
	}
	for _, tt := range tests {
		got := mismatchShapes(tt.family, tt.out)
		slices.Sort(got)
		if !slices.Equal(slices.Compact(got), tt.want) {
			t.Errorf("%s %q: shapes %v, want %v", tt.family, tt.out, got, tt.want)
		}
	}
}

// TestFormulaCasesReplay pins that a case is its seed (DECISIONS 546: seeds from caseSeed):
// the same seed writes the same package, every fn of it with its test calls, and its seed and
// number travel in its archive.
func TestFormulaCasesReplay(t *testing.T) {
	for i := range shortFormulas {
		seed := caseSeed(suiteFormulas, i)
		a, b := genFormulaPkg(seed, i), genFormulaPkg(seed, i)
		src := a.source(nil, a.all())
		if !bytes.Equal(src, b.source(nil, b.all())) {
			t.Fatalf("case %d: two packages from seed %d differ", i, seed)
		}
		if got, want := bytes.Count(src, []byte(exportFn)), len(a.fns)+len(a.pre); got != want || len(a.calls) != formulaCalls*len(a.fns) {
			t.Errorf("case %d: %d fns written of %d, %d test calls", i, got, want, len(a.calls))
		}
		arch := formulaArchive(fcase{pkgs: []*fpkg{a}}, fverdict{})
		if arch.Seed != seed || arch.Case != i || !slices.Equal(arch.Packages, []string{a.name}) {
			t.Errorf("case %d: archive of case %d, seed %d, packages %v", i, arch.Case, arch.Seed, arch.Packages)
		}
	}
}

// TestFailingPkg pins how a batch failure names its package's seed (DECISIONS 546): the first
// package of the batch an output names, by Go path, C++ prefix or TypeScript file, else the first.
func TestFailingPkg(t *testing.T) {
	pkgs := []*fpkg{{name: "c8", seed: 8}, {name: "c10", seed: 10}, {name: "c1", seed: 1}}
	tests := []struct {
		out  string
		want uint64
	}{
		{"FAIL\texample.com/fz/go/c10 [build failed]\nFAIL\texample.com/fz/go/c1", 10},
		{"c1: fn2(a=3) = 4 [], canon says 5 []\n", 1},
		{"ts/c10.generated.ts(3,4): error TS2365\nts/c8.generated.ts(1,1): error TS2365", 10},
		{"test at c8.conformance.test.js:12:1", 8},
		{"0xc1: no package here", 8},
		{"ok  \texample.com/fz/go/c8\t0.01s\n?   \texample.com/fz/go/c8/rt\t[no test files]\n--- FAIL: TestFn1Conformance\nFAIL\texample.com/fz/go/c1\t0.02s", 1},
		{"c8: started\nc10: fn1(a=1) = 2 [], canon says 3 []", 10},
	}
	for _, tt := range tests {
		if got := failingPkg(pkgs, tt.out).seed; got != tt.want {
			t.Errorf("%q: seed %d, want %d", tt.out, got, tt.want)
		}
	}
}
