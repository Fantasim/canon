package golden

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/types"
)

// What TestRealBinaryVerdicts reads (ADR-0028 §10.5 step 6, IMPLEMENTATION-PLAN.md §7.6 "Real binary data").
const (
	realTreeEnv  = "CANON_REALDATA_BIN"
	realBinRoot  = "rdbin/bin"
	realMutants  = 100
	realOutside  = "../"
	realCountFmt = "real %s %s: %d good, %d mutants (%d accepted, %d refused)"
	realSkipMsg  = "guarded by CANON_REALDATA_BIN: the project directory (Resource/Config) of a tree `make realdata-binary` built"
)

// realPackages are the packages whose binary files lie under dir's data root rdbin/bin, one directory per package (its name with `.` for `/`).
func realPackages(t *testing.T, dir string) []string {
	t.Helper()
	root := filepath.Join(dir, filepath.FromSlash(realBinRoot))
	seen := map[string]bool{}
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(p) == types.BinaryDataExt {
			seen[strings.ReplaceAll(path.Dir(p), "/", ".")] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for name := range seen { //canon:unordered sorted next
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// realReached is names and every package their emits reach, to a fixpoint: the IR of a selection holds the selected packages alone.
func realReached(t *testing.T, p *build.Project, names []string) []string {
	t.Helper()
	selected := slices.Clone(names)
	for grown := true; grown; {
		a, err := p.Analyze(context.Background(), selected)
		if err != nil {
			t.Fatal(err)
		}
		before := len(selected)
		for _, q := range a.IR() {
			selected = withImports(selected, q)
		}
		grown = len(selected) > before
	}
	return selected
}

// withImports is selected with the packages q imports that it lacks.
func withImports(selected []string, q *ir.Package) []string {
	for _, imp := range q.Imports {
		if !slices.Contains(selected, imp.Name) {
			selected = append(selected, imp.Name)
		}
	}
	return selected
}

// realBuilt is the real project at dir built for the readers' targets, the packages of its binary files and everything they reach selected; the outputs outside the project (a service's copy, which the harness would write above its directory) are dropped.
func realBuilt(t *testing.T, dir string) *binBuilt {
	t.Helper()
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	selected := realReached(t, p, realPackages(t, dir))
	b := buildBinary(t, p, dir, selected)
	for name := range b.out { //canon:unordered each key alone
		if strings.HasPrefix(name, realOutside) {
			delete(b.out, name)
		}
	}
	return b
}

// realCorpus is the files x reads: the good file of each value its emit selects and realMutants seeded mutants of it, each with the verdict binwire.Verdict gives in x's mode with x's held set; the counts of good files, mutants accepted and mutants refused, by value. A value the emit selects that no emit bin wrote is fatal: its file is not on disk.
func (b *binBuilt) realCorpus(t *testing.T, x *binExe) (files []driven, counts map[string][3]int) {
	t.Helper()
	counts = map[string][3]int{}
	for _, v := range x.values(t) {
		bv, ok := b.valueOf(x.p.Name, v.Name)
		if !ok {
			t.Fatalf("%s.%s: the emit selects it and no emit bin wrote its file", x.p.Name, v.Name)
		}
		files = append(files, b.scratchOf(t, x, bv)...)
		c := [3]int{1, 0, 0}
		for _, m := range b.mutantsOf(t, x, bv, realMutants) {
			files = append(files, m)
			if m.want.OK {
				c[1]++
			} else {
				c[2]++
			}
		}
		counts[fmt.Sprintf(valueFmt, x.p.Name, v.Name)] = c
	}
	return files, counts
}

// realUndriven are, by target, the values of the real project's binary files that no driver of that target reads, each with its reason (CODEGEN.md §5.9: a @reload value has no public Open in Go and C++; a UInt64 past 2^53 has no TypeScript form): the reviewed constant, as TestBinaryVerdicts' undriven. The real project has none; a value added here needs its reason.
var realUndriven = map[ir.Target]map[string]string{}

// checkRealDriven fails t for each target whose driven values are not the values of the binary files on disk less realUndriven's: a file no reader reads is a file nothing checked. C is checked once the project has a c data emit.
func (b *binBuilt) checkRealDriven(t *testing.T) {
	t.Helper()
	disk := map[string]bool{}
	for _, bv := range b.values {
		disk[fmt.Sprintf(valueFmt, bv.p.Name, bv.v.Name)] = true
	}
	for _, target := range b.targets() {
		if target == ir.TargetC && len(b.emitted(target)) == 0 {
			continue // the real project has no c data emit yet (REALDATA-CBIN adds it)
		}
		driven := map[string]bool{}
		for _, x := range b.readers(t) {
			if x.target != target {
				continue
			}
			for _, v := range x.values(t) {
				driven[fmt.Sprintf(valueFmt, x.p.Name, v.Name)] = true
			}
		}
		want := maps.Clone(disk)
		for v := range realUndriven[target] { //canon:unordered each key alone
			delete(want, v)
		}
		if got, wanted := slices.Sorted(maps.Keys(driven)), slices.Sorted(maps.Keys(want)); !slices.Equal(got, wanted) {
			t.Errorf("the %s drivers read %v, the binary files on disk less the reviewed constant are %v", readerNames[target], got, wanted)
		}
	}
}

// ADR-0028 §10.5 step 6, §9.6 Decision 5 (D-REALBIN): on the real project `make realdata-binary` built (CANON_REALDATA_BIN names its Resource/Config), the Go, C++ (g++ and clang++ at -O2) and TypeScript readers of every moved package read each binary file of it and realMutants seeded mutants of it, and give each the verdict binwire.Verdict gives in the driver's mode with its held set, dump and offsets included. A disagreement is reported with its file, value and mutant, never adapted to.
func TestRealBinaryVerdicts(t *testing.T) {
	dir := os.Getenv(realTreeEnv)
	if dir == "" {
		t.Skip(realSkipMsg)
	}
	b := realBuilt(t, dir)
	if len(b.values) == 0 {
		t.Fatal("the project writes no binary file")
	}
	b.checkRealDriven(t)
	for _, x := range b.readers(t) {
		t.Run(fmt.Sprintf(nameFmt, "real", x.name, x.p.Name), func(t *testing.T) {
			files, counts := b.realCorpus(t, x)
			if len(files) == 0 {
				t.Fatalf("%s drives no file", x.p.Name)
			}
			x.check(t, files)
			for _, v := range slices.Sorted(maps.Keys(counts)) {
				c := counts[v]
				t.Logf(realCountFmt, x.name, v, c[0], c[1]+c[2], c[1], c[2])
			}
		})
	}
}
