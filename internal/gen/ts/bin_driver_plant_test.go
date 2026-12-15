package tsgen_test

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// The projects a fault is planted over: the vectors, binwire's fixtures, and the case whose lookups take a ref into another package's table.
const (
	plantedVectors  = "vectors"
	plantedFixtures = "fixtures"
	plantedLookups  = "testdata/ts/ref_lookup_data.txtar"
	plantedGolden   = "testdata/bindriver/forms.txtar"
)

// plantedParallel is how many planted drivers are built and run at once.
const plantedParallel = 4

// planted is a fault in the driver's text (or, with module, in its module's) and the project whose files hold the form it breaks; the comparison with binwire.Verdict, or the driver itself, must then fail.
type planted struct {
	form, over string
	driverPlant
}

// plantedForms are the forms of the verdict dump (ADR-0028 §9.2), each with a fault in the driver's dump of it, and the checks of the driver's own: the address rule, a lookup's keys.
var plantedForms = []planted{
	{"Bool", plantedVectors, driverPlant{old: `this.parts.push(x ? "T" : "F");`, new: `this.parts.push(x ? "F" : "T");`}},
	{"integer", plantedVectors, driverPlant{old: `this.parts.push(String(x));`, new: `this.parts.push(String(x) + " ");`}},
	{"Duration", plantedVectors, driverPlant{old: `String(x) + "ms"`, new: `String(x) + "s"`}},
	{"String", plantedVectors, driverPlant{old: `"s" + hex(utf8.encode(x as string))`, new: `"t" + hex(utf8.encode(x as string))`}},
	{"Float", plantedVectors, driverPlant{old: `this.parts.push("f" + hex(`, new: `this.parts.push("g" + hex(`}},
	{"Float32", plantedVectors, driverPlant{old: `bits.setFloat32(0, count(x));`, new: `bits.setFloat32(0, count(x) + 1);`}},
	{"enum", plantedVectors, driverPlant{old: `o.ord(at.get(x) ?? -1);`, new: `o.ord((at.get(x) ?? -1) + 1);`}},
	{"bits", plantedVectors, driverPlant{old: `o.t("B");`, new: `o.t("b");`}},
	{"optional", plantedVectors, driverPlant{old: `o.t("?");`, new: `o.t("!");`}},
	{"none element", plantedVectors, driverPlant{old: `if (x === null) o.t("~");`, new: `if (x === null) o.t("-");`}},
	{"none field", plantedVectors, driverPlant{old: `if (f === null) o.t("~");`, new: `if (f === null) o.t("-");`, all: true}},
	{"none lookup cell", plantedLookups, driverPlant{old: `if (v === null) o.t("~");`, new: `if (v === null) o.t("-");`}},
	{"none cell left undefined", plantedLookups, driverPlant{old: `out[i] = binBit(c, a, i) ? binOne(c, read, zero) : null;`, new: `out[i] = binBit(c, a, i) ? binOne(c, read, zero) : (undefined as unknown as null);`, module: true}},
	{"ref", plantedVectors, driverPlant{old: `o.t("@");`, new: `o.t("$");`}},
	{"list", plantedVectors, driverPlant{old: `o.t("[");`, new: `o.t("(");`}},
	{"map", plantedVectors, driverPlant{old: `o.t("M[");`, new: `o.t("m[");`}},
	{"nested table", plantedVectors, driverPlant{old: `if (retired(r.retired)) o.t("!");`, new: `if (!retired(r.retired)) o.t("!");`}},
	{"literal union", plantedVectors, driverPlant{old: `o.ord(lits.indexOf(x) + 1);`, new: `o.ord(lits.indexOf(x));`}},
	{"union base", plantedGolden, driverPlant{old: `o.t("U");`, new: `o.t("V");`}},
	{"variant", plantedVectors, driverPlant{old: `o.t("<");`, new: `o.t("[");`}},
	{"stored function", plantedVectors, driverPlant{old: `o.t("|");`, new: `o.t("!");`, all: true}},
	{"lookup", plantedVectors, driverPlant{old: `o.t("F[");`, new: `o.t("G[");`}},
	{"lookup count", plantedVectors, driverPlant{old: `text: String(keys.length)`, new: `text: String(keys.length + 1)`}},
	{"lookup ref keys", plantedLookups, driverPlant{old: `file.map((k) => "s" + hex(utf8.encode(k)) + ",")`, new: `file.map((k) => "t" + hex(utf8.encode(k)) + ",")`}},
	{"lookup keys in file order", plantedLookups, driverPlant{old: `keys: entryOrder(entry), order: file`, new: `keys: entryOrder(file), order: file`}},
	{"keys", plantedVectors, driverPlant{old: `o.t("K:\n");`, new: `o.t("k:\n");`}},
	{"retired rows", plantedVectors, driverPlant{old: `o.t("R:");`, new: `o.t("r:");`}},
	{"dependent value", plantedFixtures, driverPlant{old: `o.t("D");`, new: `o.t("E");`}},
	{"address of find", plantedVectors, driverPlant{old: `(v.keyOf as (r: any) => unknown)(r)) !== r) return i;`, new: `(v.keyOf as (r: any) => unknown)(r)) === r) return i;`}},
	{"coded address", plantedVectors, driverPlant{old: `(r[v.code[1]]) !== r`, new: `(r[v.code[1]]) === r`}},
	{"address of length", plantedVectors, driverPlant{old: `if (t.length !== t.all.length)`, new: `if (t.length === t.all.length)`}},
	{"at is all", plantedVectors, driverPlant{old: `return Math.floor(i / binChunkRows);`, new: `return 0;`, module: true}},
}

// TestBinDriverPlanted is ADR-0028 §9.6 Decision 1's guard on the driver itself: a fault planted in its dump of any one form, or in its address checks, or a reader that breaks the address rule, makes the comparison with binwire.Verdict fail or the driver stop, a file on which a listed reader gap alone differs not counting, so a driver that is wrong in that form cannot pass; the unplanted driver agrees on the same files (TestBinDriverVectors, TestBinDriverExamples).
func TestBinDriverPlanted(t *testing.T) {
	tc := tsc.Find(t)
	slots := make(chan struct{}, plantedParallel)
	for _, f := range plantedForms {
		t.Run(f.form, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			detected := false
			for _, s := range plantedSubjects(t, tc, f.over, f.driverPlant) {
				detected = detected || s.detects(t)
			}
			if !detected {
				t.Fatalf("the planted fault %q changed no verdict: no file holds the form", f.old)
			}
		})
	}
}

// plantedSubjects build the drivers of the project over, with fault planted.
func plantedSubjects(t *testing.T, tc tsc.Toolchain, over string, plant driverPlant) []*driverSubject {
	t.Helper()
	switch over {
	case plantedVectors:
		return dirSubjects(t, tc, binVectorsDir, vectorFiles(t), plant)
	case plantedFixtures:
		return dirSubjects(t, tc, driverDirs[0], func(p *ir.Package) map[string][]byte { return genFiles(t, p) }, plant)
	}
	loaded, err := golden.Load(over, golden.Expected(generatedTS))
	if err != nil {
		t.Fatal(err)
	}
	subs, _ := worldSubjects(t, tc, []namedWorld{{filepath.Base(over), buildWorld(t, append([]txtar.File(nil), loaded[0].Archive.Files...))}}, plant)
	return subs
}
