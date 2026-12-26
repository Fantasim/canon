package cgen_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// driverMutants is how many seeded mutants of each good file a data driver reads (ADR-0031 §5.2).
const driverMutants = 64

// damaged are goods, the directed hostile set of each and its mutants; of shapeName, whose file is in several chunks of a hundred fields, the mutants alone.
func damaged(t *testing.T, name string, goods []asked) []asked {
	t.Helper()
	if name != shapeName {
		return slices.Concat(goods, hostile(t, goods, driverMutants))
	}
	out := slices.Clone(goods)
	for _, g := range goods {
		for i, m := range bindiff.Mutants(g.bytes, driverMutants) {
			out = append(out, asked{fmt.Sprintf("%s mutant %d", g.name, i), g.p, g.v, m.File})
		}
	}
	return out
}

// agree fails each file of sets on which the driver of its package, built any way of ds, does not print what binwire says, and logs how many it read.
func agree(t *testing.T, ds []driven, sets []corpus) {
	t.Helper()
	for _, d := range ds {
		each.Row(t, sets, func(c corpus) string { return d.name + " " + c.name }, func(t *testing.T, _ int, c corpus) {
			bad := c.disagreements(t, d.progs[c.name])
			for _, name := range slices.Sorted(maps.Keys(bad)) {
				t.Errorf("%s:\n%s", name, bad[name])
			}
		})
	}
	files, accepted := 0, 0
	for _, c := range sets {
		files += len(c.want)
		for _, r := range c.want {
			if r.OK {
				accepted++
			}
		}
	}
	t.Logf("%d files, %d of them accepted, by %d programs of each package", files, accepted, len(ds))
}

// CODEGEN.md §8a.12 CBS-01-CBS-10, BINARY.md §6, CONFORMANCE.md §9.2, DECISIONS 634, 638 (ADR-0031 §5.1, §5.2): the driver DriverSource writes for each data fixture, built by gcc and clang at -O2 and under -fsanitize=address,undefined, prints for the file canon build wrote of each value, its directed hostile set and driverMutants mutants of it what binwire.Verdict says in strict mode, holding what the C reader holds; DriverSource is deterministic.
func TestCBinDriver(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	sets := make([]corpus, len(readNames))
	for i, name := range readNames {
		sets[i] = b.corpus(t, name, damaged(t, name, b.good(t, name)))
	}
	agree(t, dataDrivers(t), sets)
}

// levelTaken is the statement a driver takes a level of a recursive value with, at an element of a collection.
const levelTaken = "if (checking && %t) nesting++;"

// CODEGEN.md §8a.12 CBR-07 (ADR-0031 §5.2): an element of a collection is a level of the driver's depth only when it is of a recursive class: one of bags, whose records are on no cycle, is none, and some of trees are.
func TestCBinDriverLevelsRecursive(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for name, recursive := range map[string]bool{"bags": false, "trees": true} { //canon:unordered each package alone
		p := b.pkg(t, name)
		made, err := cgen.DriverSource(p, cEmit(p))
		if err != nil || len(made) != 1 {
			t.Fatalf("%s: DriverSource wrote %d files: %v", name, len(made), err)
		}
		source := string(made[0].Content)
		if !strings.Contains(source, fmt.Sprintf(levelTaken, false)) || strings.Contains(source, fmt.Sprintf(levelTaken, true)) != recursive {
			t.Errorf("%s: levels of elements of recursive classes, want %t", name, recursive)
		}
	}
}

// The packages of BINARY.md §11's vectors a data emit c reads, with the values it selects, and the vectors it reads no file of: rewards is a plain list (E8015), and flow holds a package function (E8013).
var (
	vectorValues = map[string]string{"coded": ", values: [badges, streams, awards]", "vec": ""}
	unreadable   = []string{"coded.rewards", "flow.statuses"}
)

var vectorsBuilt memo.Memo[*dataBuild]

// vectorsProject is the project of the vectors, whose fields hold no doc comment, with a data emit c in each package of vectorValues.
func vectorsProject(t *testing.T) *dataBuild {
	t.Helper()
	return vectorsBuilt.Get(t, "the vectors' build", func() *dataBuild {
		dir := fixture.Project(t, vectorsDir)
		files := map[string][]byte{"project.canon": fmt.Appendf(nil, oneProject, "vectors")}
		for _, name := range slices.Sorted(maps.Keys(vectorValues)) {
			src := name + "/" + name + ".canon"
			text, err := os.ReadFile(filepath.Join(dir, src))
			if err != nil {
				t.Fatal(err)
			}
			head, _, _ := strings.Cut(string(text), "\nemit ")
			files[src] = fmt.Appendf(nil, "%[1]s\nemit c { out: \"@out/c/%[2]s\", mode: data%[3]s }\nemit bin { out: \"@out/bin/%[2]s\" }\n", head, name, vectorValues[name])
		}
		writeInto(t, dir, files)
		return built(t, dir, diag.W1002.Def().Code)
	})
}

// BINARY.md §11, §6 (ADR-0031 §5.2): the drivers of the vectors' packages print for each vector, each hostile file kept beside them and its directed hostile set, three values of two chunks among them, what binwire.Verdict says in strict mode; the files of no vector are left out but those of unreadable.
func TestCBinDriverVectors(t *testing.T) {
	t.Parallel()
	b := vectorsProject(t)
	names := slices.Sorted(maps.Keys(vectorValues))
	sets, left := vectorSets(t, b, names)
	if got := slices.Sorted(maps.Keys(left)); !slices.Equal(got, unreadable) {
		t.Errorf("no file read of %v, want none of %v alone", got, unreadable)
	}
	agree(t, b.vectorDrivers(t, names), sets)
}

// vectorSets are what the drivers of names read, each vector, hostile file beside it and directed hostile file of the values the emit selects, and the vectors none of them reads.
func vectorSets(t *testing.T, b *dataBuild, names []string) (sets []corpus, left map[string]bool) {
	t.Helper()
	left = map[string]bool{}
	for _, dir := range []string{"", "hostile"} {
		files, err := filepath.Glob(filepath.Join(vectorsDir, dir, "*"+binExt))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			left[strings.Join(strings.Split(filepath.Base(f), ".")[:2], ".")] = true
		}
	}
	sets = make([]corpus, len(names))
	for i, name := range names {
		var asks []asked
		for _, g := range b.good(t, name) {
			if values := cEmit(g.p).Values; values != nil && !slices.Contains(values, g.v.Name) {
				continue
			}
			asks = slices.Concat(asks, []asked{g}, codedVectors(t, g), hostile(t, []asked{g}, 0))
			delete(left, g.name)
		}
		sets[i] = b.corpus(t, name, asks)
	}
	return sets, left
}

// vectorDrivers are the drivers of the vectors, built once per run.
func (b *dataBuild) vectorDrivers(t *testing.T, names []string) []driven {
	t.Helper()
	return vectorsDriven.Get(t, "the vectors' drivers", func() []driven {
		return b.drivers(t, names, "vectors", compiled{sanitized, filepath.Join(kept, "vectors-sanitized")})
	})
}
