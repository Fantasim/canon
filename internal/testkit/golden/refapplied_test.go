package golden

import (
	"context"
	"path"
	"path/filepath"
	"slices"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	refAppliedProject  = "testdata/refapplied/project.txtar"
	refAppliedExpected = "testdata/refapplied/expected"

	refAppliedCppRunner = `#include <cstdio>
#include "demo.gen.h"

static const char* B(bool v) { return v ? "true" : "false"; }

int main() {
    for (size_t i = 0; i < demo::GetPicks().Len(); i++) {
        const demo::Pick& p = demo::GetPicks().At(i);
        const std::string_view id = demo::ToWire(p.GetId());
        std::printf("pick %.*s %s %lld %s %lld\n", static_cast<int>(id.size()), id.data(), p.GetSKey().c_str(),
                    static_cast<long long>(p.GetNKey()), p.GetDKey().c_str(), static_cast<long long>(p.Weight()));
    }
    std::printf("keys");
    for (const std::string& k : demo::GetKeysKeys()) {
        std::printf(" %s", k.c_str());
    }
    const std::string_view label = demo::SecondLabel();
    std::printf(" chosen %s\nfn secondLabel %.*s\nfn secondIsChosen %s\nfn thingCount %lld\n", demo::GetChosenKey().c_str(),
                static_cast<int>(label.size()), label.data(), B(demo::SecondIsChosen()), static_cast<long long>(demo::ThingCount()));
    const std::string_view first = demo::FirstLabel();
    std::printf("fn nestedWeight %lld\nfn chosenWeight %lld\nfn firstLabel %.*s\nfn chosenMapWeight %lld\n",
                static_cast<long long>(demo::NestedWeight()), static_cast<long long>(demo::ChosenWeight()), static_cast<int>(first.size()),
                first.data(), static_cast<long long>(demo::ChosenMapWeight()));
    return 0;
}
`

	refAppliedTSRunner = `import { picks, keys, chosen, secondLabel, secondIsChosen, thingCount, nestedWeight, chosenWeight, firstLabel, chosenMapWeight } from "./demo.js";

const lines: string[] = [];
picks.all.forEach((p) => lines.push("pick " + p.id + " " + p.s + " " + p.n + " " + p.d + " " + p.weight));
lines.push("keys " + keys.join(" ") + " chosen " + chosen, "fn secondLabel " + secondLabel(), "fn secondIsChosen " + secondIsChosen(),
  "fn thingCount " + thingCount(), "fn nestedWeight " + nestedWeight(), "fn chosenWeight " + chosenWeight(), "fn firstLabel " + firstLabel(),
  "fn chosenMapWeight " + chosenMapWeight());
console.log(lines.join("\n"));
`
)

// refAppliedTargets are the targets the refapplied project is built for; unit GO-LETPATHREF adds Go, its emit and its runner.
var refAppliedTargets = []canon.Target{canon.TargetCpp, canon.TargetTS}

// cppRuntimeFiles are the C++ runtime copies the generator writes beside a package's files, which internal/gen/cpp's goldens freeze.
var cppRuntimeFiles = []string{"canon_runtime.h", "canon_runtime_json.h"}

// DECISIONS 567 (D-REFAPPLIED), 201: the project whose refs read let paths through applied record fields builds for C++ and TypeScript, and every file it writes but the C++ runtime copy equals its golden under expected/ (-update rewrites them and MANIFEST).
func TestRefAppliedGoldens(t *testing.T) {
	dir, p := openProject(t, refAppliedProject)
	res, err := p.Build(t.Context(), canon.BuildOptions{Targets: refAppliedTargets})
	if err != nil || res.Check.Summary.Errors > 0 {
		t.Fatalf("build: %v, %+v", err, res.Check.Findings)
	}
	own := *res
	own.Outputs = nil
	for _, o := range res.Outputs {
		if !slices.Contains(cppRuntimeFiles, path.Base(o.Path)) {
			own.Outputs = append(own.Outputs, o)
		}
	}
	roots := map[string]string{genDir: filepath.Join(dir, genDir)}
	listed := compareManifest(t, refAppliedExpected, dir, roots, &own)
	checkNothingUnlisted(t, &own, listed)
	checkNothingUnwritten(t, &own, listed)
}

// DECISIONS 567 (D-REFAPPLIED): the evaluator's own `test` of the project passes, so the answers the generated code is compared with are the evaluator's.
func TestRefAppliedEvaluatorIsTheOracle(t *testing.T) {
	_, p := openProject(t, refAppliedProject)
	res, err := p.Test(context.Background(), canon.TestOptions{})
	if err != nil || res.Check.Summary.Errors > 0 {
		t.Fatalf("test: %v, %+v", err, res.Check.Findings)
	}
	if res.Failed > 0 || res.Passed == 0 {
		t.Fatalf("evaluator tests: %d passed, %d failed: %+v", res.Passed, res.Failed, res.Tests)
	}
}

// DECISIONS 567 (D-REFAPPLIED): the generated C++ compiles with every compiler and mode, and prints the evaluator's lines.
func TestRefAppliedCppRuns(t *testing.T) {
	t.Parallel()
	dir, p := openProject(t, refAppliedProject)
	want := evaluatorLines(t, p)
	gen := filepath.Join(buildProject(t, p, dir, canon.TargetCpp), "cpp")
	writeTestFile(t, filepath.Join(gen, cppMain), []byte(refAppliedCppRunner))
	for _, got := range buildAndRun(t, gen, []string{cppSources, cppMain}) {
		if got != want {
			t.Errorf("c++ prints\n%s\nwant\n%s", got, want)
		}
	}
}

// DECISIONS 567 (D-REFAPPLIED): the generated TypeScript compiles under both compilers, and prints the evaluator's lines.
func TestRefAppliedTypeScriptRuns(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	dir, p := openProject(t, refAppliedProject)
	want := evaluatorLines(t, p)
	gen := filepath.Join(buildProject(t, p, dir, canon.TargetTS), "ts")
	writeTestFile(t, filepath.Join(gen, tsMain), []byte(refAppliedTSRunner))
	for _, c := range tc.Compilers {
		out := t.TempDir()
		args := append([]string{c.Script, "--outDir", out, "--rootDir", gen},
			tsc.Args(tc.Typings, filepath.Join(gen, "demo.ts"), filepath.Join(gen, tsMain))...)
		run(t, gen, tc.Node, args...)
		writeTestFile(t, filepath.Join(out, tsModuleType), []byte(tsModuleText))
		if got := run(t, out, nodeCommand, tsMainJS); got != want {
			t.Errorf("%s: typescript prints\n%s\nwant\n%s", c.Name, got, want)
		}
	}
}
