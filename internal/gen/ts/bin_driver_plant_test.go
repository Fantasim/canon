package tsgen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// plantedVectors names the vectors among the projects a fault is planted over.
const plantedVectors = "vectors"

// plantedForms are the forms of the verdict dump (ADR-0028 §9.2) and a fault in the driver's dump of each: its text changed once, over the project whose values hold the form; the comparison with binwire.Verdict must then fail.
var plantedForms = []struct {
	form string
	over string
	driverPlant
}{
	{"Bool", plantedVectors, driverPlant{`(x ? "T" : "F")`, `(x ? "F" : "T")`}},
	{"integer", plantedVectors, driverPlant{`(x) => String(x);`, `(x) => String(x) + " ";`}},
	{"Duration", plantedVectors, driverPlant{`String(x) + "ms"`, `String(x) + "s"`}},
	{"String", plantedVectors, driverPlant{`"s" + hex(utf8`, `"t" + hex(utf8`}},
	{"Float", plantedVectors, driverPlant{`return "f" + hex(`, `return "g" + hex(`}},
	{"enum", plantedVectors, driverPlant{`"#" + members.indexOf(x)`, `"#" + (members.indexOf(x) + 1)`}},
	{"bits", plantedVectors, driverPlant{`"B" + Array.from`, `"b" + Array.from`}},
	{"optional", plantedVectors, driverPlant{`"?" + d(x)`, `"!" + d(x)`}},
	{"ref", plantedVectors, driverPlant{`"@" + d(x)`, `"$" + d(x)`}},
	{"list", plantedVectors, driverPlant{`dList = (d: D): D => (x) => "["`, `dList = (d: D): D => (x) => "("`}},
	{"map", plantedVectors, driverPlant{`"M[" +`, `"m[" +`}},
	{"nested table", plantedVectors, driverPlant{`(r.retired ? "!" : "")`, `(r.retired ? "" : "!")`}},
	{"literal union", plantedVectors, driverPlant{`"L" + (lits.indexOf(x) + 1)`, `"L" + lits.indexOf(x)`}},
	{"variant", plantedVectors, driverPlant{`return "<" + i + ">"`, `return "<" + (i + 1) + ">"`}},
	{"stored function", plantedVectors, driverPlant{`"|" + stored.map`, `"!" + stored.map`}},
	{"lookup", plantedVectors, driverPlant{`"F[" + doms.map`, `"G[" + doms.map`}},
	{"address", plantedVectors, driverPlant{`(r)) !== r) return i;`, `(r)) === r) return i;`}},
	{"coded address", plantedVectors, driverPlant{`(r[v.code[1]]) !== r`, `(r[v.code[1]]) === r`}},
	{"keys", plantedVectors, driverPlant{`+ "K:\n"`, `+ "k:\n"`}},
	{"retired rows", plantedVectors, driverPlant{`"R:" + rows.map`, `"r:" + rows.map`}},
	{"dependent value", "fixtures", driverPlant{`return "D" + i + `, `return "E" + i + `}},
}

// TestBinDriverPlanted is ADR-0028 §9.6 Decision 1's guard on the driver itself: a fault planted in its dump of any one form makes the comparison with binwire.Verdict fail, so a driver that is wrong in that form cannot pass; the unplanted driver agrees on the same files (TestBinDriverVectors, TestBinDriverExamples).
func TestBinDriverPlanted(t *testing.T) {
	tc := tsc.Find(t)
	for _, f := range plantedForms {
		t.Run(f.form, func(t *testing.T) {
			subs := plantedSubjects(t, tc, f.over, f.driverPlant)
			differ := 0
			for _, s := range subs {
				_, bad := s.check(t)
				differ += len(bad)
			}
			if differ == 0 {
				t.Fatalf("the planted fault %q changed no verdict: no file holds the form", f.old)
			}
		})
	}
}

// plantedSubjects build the drivers of the vectors, or of binwire's fixtures, with fault planted.
func plantedSubjects(t *testing.T, tc tsc.Toolchain, over string, plant driverPlant) []*driverSubject {
	t.Helper()
	if over == plantedVectors {
		return dirSubjects(t, tc, binVectorsDir, vectorFiles(t), plant)
	}
	return dirSubjects(t, tc, driverDirs[0], func(p *ir.Package) map[string][]byte { return genFiles(t, p) }, plant)
}
