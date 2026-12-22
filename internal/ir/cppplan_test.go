package ir_test

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	headerSuffix     = ".gen.h"
	cppSourceSuffix  = ".cpp"
	cppRuntimePrefix = "canon_runtime"
)

// TestCppNamePlanMatchesGeneratedCpp is decision 37 (CODEGEN.md §3.3–§3.5; log-2026-09-24 "ir plans review"): the C++ name plan of every data-mode cpp emit has no problem where gen/cpp generates the package, and holds exactly the names its header, .gen.cpp and conformance file declare, scope by scope; the plan's scopes and problems are the golden.
func TestCppNamePlanMatchesGeneratedCpp(t *testing.T) {
	golden.Run(t, "testdata/cppplan/*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		w := newWorld(t)
		for _, f := range c.Archive.Files {
			if f.Name != planFile {
				w.add(t, f.Name, f.Data)
			}
		}
		w.calls = w.fixtureCalls
		var b strings.Builder
		for _, p := range w.build(t) {
			for _, e := range p.Emits {
				if e.Target == ir.TargetCpp {
					fakeVectors(p)
					pl := ir.PlanCppNames(p, e)
					b.WriteString(dumpScopes(ir.CppScopeNames(pl), pl.Problems()))
					compareCpp(t, p, e, pl)
				}
			}
		}
		b.WriteString(w.findings(t))
		return []byte(b.String())
	}, golden.Expected(planFile))
}

// TestCppDataPlanMatchesGeneratedCpp is decision 37 and CODEGEN.md §7.6, §7.9 over every case of the package's testdata that builds clean: the plan of a data-mode emit holds exactly the names its binary readers declare in detail, its access struct, its read states and its containers: the head slots, the helpers, the read states, the row bounds, Open<V>, Load<V> and Read<T>.
func TestCppDataPlanMatchesGeneratedCpp(t *testing.T) {
	t.Parallel()
	n := 0
	eachCppEmit(t, func(t *testing.T, _ golden.Case, p *ir.Package, e *ir.Emit, files []ir.File) {
		t.Helper()
		if e.Mode != ir.ModeData {
			return
		}
		n++
		pl := ir.PlanCppNames(p, e)
		got, want := scanCpp(e, files).names, cppPlanned(p, pl)
		want = optReadUnwritten(want, got)
		want[optReadDetail] = withoutNames(want[optReadDetail], unscannedDetail(p, pl, want[optReadDetail]))
		scopes := []string{optReadDetail, pl.AccessName()}
		for sc := range want { //canon:unordered sorted below
			if strings.HasSuffix(sc, ir.CppReadState) {
				scopes = append(scopes, sc)
			}
		}
		for _, v := range p.Values {
			if ir.IsContainer(v) {
				scopes = append(scopes, pl.ContainerName(v))
			}
		}
		for _, sc := range slices.Sorted(slices.Values(scopes)) {
			sameNames(t, p.Name+" "+sc, got[sc], want[sc])
		}
	})
	if n == 0 {
		t.Error("no case writes a data-mode emit")
	}
}

// unscannedDetail are the names of detail, among planned, no scan of a case's files meets: the input namespace, which the scan takes for a scope, and, in a case that gives its load.defines tables no value, the tables and their lookup.
func unscannedDetail(p *ir.Package, pl *ir.CppNamePlan, planned map[string]bool) []string {
	out := []string{pl.Inputs().Namespace}
	for n := range planned { //canon:unordered a set
		if len(p.Defines) == 0 && (n == "DefineAt" || strings.HasSuffix(n, "Defines")) {
			out = append(out, n)
		}
	}
	return out
}

// scanCpp are the names the header, source and conformance files of e declare, by scope.
func scanCpp(e *ir.Emit, files []ir.File) *cppScan {
	scan := newCppScan(e.Namespace)
	for _, f := range files {
		if strings.HasSuffix(f.Path, cppSourceSuffix) || strings.HasSuffix(f.Path, headerSuffix) && !strings.HasPrefix(path.Base(f.Path), cppRuntimePrefix) {
			scan.file(string(f.Content))
		}
	}
	return scan
}

// compareCpp checks that gen/cpp generates the package and that its files declare, scope by scope (the namespace, detail, conformance, each class, struct and enum), exactly the plan's names.
func compareCpp(t *testing.T, p *ir.Package, e *ir.Emit, pl *ir.CppNamePlan) {
	t.Helper()
	files, err := cppgen.Generate(p, e)
	if err != nil || len(pl.Problems()) > 0 {
		t.Fatalf("%s: gen/cpp says %v, the plan %+v", p.Name, err, pl.Problems())
	}
	scan := scanCpp(e, files)
	want := optReadUnwritten(cppPlanned(p, pl), scan.names)
	for _, class := range cppOpenClasses(p, e, pl) {
		want[class] = withoutNames(want[class], []string{class})
	}
	for class, names := range cppBoundNames(p, pl) { //canon:unordered each class alone
		scan.names[class] = withoutNames(scan.names[class], names)
	}
	scan.names[pl.AccessName()] = withoutNames(scan.names[pl.AccessName()], cppParts(scan.names[pl.AccessName()]))
	scopes := maps.Clone(scan.names)
	maps.Copy(scopes, want)
	for _, sc := range slices.Sorted(maps.Keys(scopes)) {
		sameNames(t, p.Name+" "+sc, scan.names[sc], want[sc])
	}
}

// cppParts are the Decode<N> and Build<N> parts among names: how many a file has follows its data's size, so the plan reserves the families (CODEGEN.md §2.11, §3.5) and lists none.
func cppParts(names map[string]bool) []string {
	var parts []string
	for n := range len(names) {
		for _, part := range []string{ir.CppDecodePart(n), ir.CppBuildPart(n)} {
			if names[part] {
				parts = append(parts, part)
			}
		}
	}
	return parts
}

// dumpScopes prints a plan's scopes, each with its names sorted, then its problems.
func dumpScopes(scopes map[string]map[string]bool, problems []ir.GoNameProblem) string {
	var b strings.Builder
	for _, sc := range slices.Sorted(maps.Keys(scopes)) {
		fmt.Fprintf(&b, "%s: %s\n", sc, strings.Join(slices.Sorted(maps.Keys(scopes[sc])), " "))
	}
	for _, pr := range problems {
		fmt.Fprintf(&b, "problem %d %s %s: %s, %s\n", pr.Kind, pr.Scope, pr.Name, pr.First, pr.Origin)
	}
	return b.String()
}

// TestSharedNamespaceUnselected is CODEGEN.md §3.5 (log-2026-09-24 "ir plans review"): a C++ namespace holds every package the build loads into it, an imported package that is not selected included, so `check b` reports at b the class Tone that b and its import a both declare in namespace sov::gen.
func TestSharedNamespaceUnselected(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte("package a\n\n/// A tone.\nenum Tone { soft, loud }\n\n/// A rank.\nenum Rank { low, high }\n\nemit cpp { out: \"@features/a\", namespace: \"sov::gen\", mode: data }\n"))
	w.add(t, "b/b.canon", []byte("package b\n\nimport a { Rank }\n\n/// A tone.\nrecord Tone {\n  /// Its rank.\n  rank: Rank\n}\n\nemit cpp { out: \"@features/b\", namespace: \"sov::gen\", mode: data }\n"))
	w.calls = w.fixtureCalls
	w.build(t, "b")
	out := w.findings(t)
	code := "[" + string(diag.E8005.Def().Code) + "]"
	if !strings.Contains(out, code+"  b/b.canon") || !strings.Contains(out, "a.Tone and b.Tone") {
		t.Errorf("want %s at b for a.Tone and b.Tone:\n%s", code, out)
	}
}

// cppOpenClasses are the classes of the opened enums and opened coded ids of e: each plans its own name in its scope, what its enumerators meet, while the scan, as C++ does, takes the name in a class's scope for its constructor, no member (CODEGEN.md §5.2, §5.3; DECISIONS 362, 619).
func cppOpenClasses(p *ir.Package, e *ir.Emit, pl *ir.CppNamePlan) []string {
	var out []string
	for _, en := range pl.OpenEnums() {
		out = append(out, pl.TypeName(en))
	}
	for _, v := range p.Values {
		if rec, ok := tableElem(v); ok && ir.OpenID(e, v) {
			out = append(out, pl.IDName(rec))
		}
	}
	return out
}
