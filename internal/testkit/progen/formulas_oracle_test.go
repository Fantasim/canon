package progen_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	cxxconfig "github.com/fantasim/canonlang/internal/testkit/cxx/config"
	"github.com/fantasim/canonlang/internal/testkit/progen"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// ftarget is one toolchain that runs every conformance file of a build (DECISIONS 546
// (D-FUZZFORMULAS)): Go under a GOAMD64 level, a C++ compiler with a flag set, or tsc and node.
type ftarget struct {
	name   string
	family string
	goamd  string
	cc     string
	set    []string
	ts     tsc.Toolchain
}

// fverdict is a target's verdict and the key of each of its failures: its kind, the target and
// one shape of what fails. Shrinking keeps one key; a batch's failures are shrunk key by key.
type fverdict struct {
	verdict
	target string
	keys   []string
}

// failedOn is the verdict of kind on target, one key per shape (each once, sorted).
func failedOn(kind, target string, shapes []string, text, detail string) fverdict {
	slices.Sort(shapes)
	v := fverdict{target: target}
	for _, s := range slices.Compact(shapes) {
		v.keys = append(v.keys, strings.TrimSpace(kind+" "+target+" "+s))
	}
	v.verdict = verdict{Kind: kind, Sig: v.keys[0], Text: text, Detail: detail}
	return v
}

// has tells a failure of v with key.
func (v fverdict) has(key string) bool { return slices.Contains(v.keys, key) }

// formulaTargets are every target of this host, or the test is gated (skipped, or failed under
// CANON_REQUIRE_CXX and CANON_REQUIRE_TS, which also need both g++ and clang++): Go at v1 and,
// on a v3 CPU, v3; g++ and clang++ with cxx.RunSets; tsc 5.0 and node.
func formulaTargets(t *testing.T) []ftarget {
	t.Helper()
	targets := []ftarget{{name: goTargetName + goV1, family: familyGo, goamd: goV1}}
	if cxx.V3Host() {
		targets = append(targets, ftarget{name: goTargetName + goV3, family: familyGo, goamd: goV3})
	} else {
		t.Log("this CPU lacks GOAMD64=v3: the Go v3 target is skipped")
	}
	found := map[string]bool{}
	for _, cc := range cxx.Compilers(t) {
		if base := compilerName(cc); base == gxx || base == clangxx {
			found[base] = true
			for _, set := range cxx.RunSets(cc) {
				targets = append(targets, ftarget{name: base + " " + strings.Join(set, " "), family: familyCpp, cc: cc, set: set})
			}
		}
	}
	for _, cc := range []string{gxx, clangxx} {
		if !found[cc] && cxxconfig.RequireCxx() {
			t.Fatalf("CANON_REQUIRE_CXX: no %s on PATH, which the formulas suite runs", cc)
		}
		if !found[cc] {
			t.Logf("no %s on PATH: its targets are skipped", cc)
		}
	}
	return append(targets, ftarget{name: nodeTargetName, family: familyTS, ts: tsc.Find(t)})
}

// compilerName is the base name of the compiler cc without its .exe suffix (g++.exe is g++).
func compilerName(cc string) string { return strings.TrimSuffix(filepath.Base(cc), exeSuffix) }

// targetNamed is the target of targets a signature names (the longest name it holds, since one
// name may begin another), or every target.
func targetNamed(targets []ftarget, sig string) []ftarget {
	var best []ftarget
	for _, tg := range targets {
		if strings.Contains(sigKey(sig)+" ", " "+tg.name+" ") && (best == nil || len(tg.name) > len(best[0].name)) {
			best = []ftarget{tg}
		}
	}
	if best == nil {
		return targets
	}
	return best
}

// formulaFiles is the project of pkgs, each written as only and keep say (nil only: all fns).
func formulaFiles(pkgs []*fpkg, only map[int]bool, keep []bool) *progen.Project {
	files := progen.NewProject()
	files.Set(projectFile, []byte(formulaProjectSrc))
	for _, p := range pkgs {
		k := keep
		if k == nil {
			k = p.all()
		}
		files.Set(p.name+"/"+p.name+canonExt, p.source(only, k))
	}
	return files
}

// judgeFormulas is judgeAll's first failure, in target order; Kind "" when none fails.
func judgeFormulas(files *progen.Project, targets []ftarget, plant func(path string, b []byte) []byte) fverdict {
	if vs := judgeAll(files, targets, plant); len(vs) > 0 {
		return vs[0]
	}
	return fverdict{}
}

// judgeAll builds files for every code target and runs each target's conformance files on the
// build's vectors: every target that fails gives its verdict, so that one cannot hide another.
// plant rewrites an output before it is run (TestFormulasCatchesPlantedBug).
func judgeAll(files *progen.Project, targets []ftarget, plant func(path string, b []byte) []byte) (vs []fverdict) {
	var crash verdict
	defer func() {
		if crash.Kind != "" {
			vs = []fverdict{{verdict: crash, target: canonTarget, keys: []string{crash.Sig}}}
		}
	}()
	defer recoverVerdict(&crash)
	built := progen.Run(context.Background(), files, progen.RunOptions{Build: true, Targets: codeTargets})
	if bad, ok := broken(built); ok {
		return []fverdict{{verdict: bad, target: canonTarget, keys: []string{bad.Sig}}}
	}
	if built.Err != nil || len(built.Findings) > 0 {
		text := fmt.Sprintf("build: %v, findings %v", built.Err, built.Findings)
		return []fverdict{failedOn(kindFormulaFindings, canonTarget, []string{shapes(built.Findings)}, text, "")}
	}
	if len(targets) == 0 {
		return nil
	}
	dir, err := os.MkdirTemp("", formulaTempPattern)
	if err != nil {
		return []fverdict{harnessOn(canonTarget, err)}
	}
	defer os.RemoveAll(dir)
	if err := writeFormulaOutputs(dir, built.Outputs, plant); err != nil {
		return []fverdict{harnessOn(canonTarget, err)}
	}
	if missing := missingConformance(files, built.Outputs); len(missing) > 0 {
		families := make([]string, len(missing))
		for i, m := range missing {
			families[i], _, _ = strings.Cut(m, " ")
		}
		return []fverdict{failedOn(kindFormulaMissing, canonTarget, families, "no conformance file for "+strings.Join(missing, ", "), "")}
	}
	return runTargets(dir, targets)
}

// missingConformance names each package of files without a conformance file, or without an
// entry point, in a target it emits: a run that tests nothing must not pass.
func missingConformance(files *progen.Project, outs []build.Output) []string {
	var missing []string
	for _, name := range files.Names() {
		pkg, _, ok := strings.Cut(name, "/")
		if !ok || !strings.HasSuffix(name, canonExt) {
			continue
		}
		want := map[string]string{
			familyGo:  "go/" + pkg + "/" + pkg + goConformSuffix,
			familyCpp: "cpp/" + pkg + "/" + pkg + cppConformSuffix,
			familyTS:  "ts/" + pkg + tsConformSuffix,
		}
		src, _ := files.Get(name)
		for _, family := range []string{familyGo, familyCpp, familyTS} {
			if family == familyCpp && !bytes.Contains(src, []byte(emitCppWord)) {
				continue
			}
			if !slices.ContainsFunc(outs, func(o build.Output) bool {
				rel := strings.TrimPrefix(o.Path, formulaOutPrefix)
				return rel == want[family] && (family != familyCpp || len(cppEntries(rel, o.Content)) > 0)
			}) {
				missing = append(missing, family+" "+pkg)
			}
		}
	}
	return missing
}

// writeFormulaOutputs writes the build's outputs under dir, by their path below the out root,
// with the Go module's go.mod and the C++ main that calls every Run<P>Conformance.
func writeFormulaOutputs(dir string, outs []build.Output, plant func(string, []byte) []byte) error {
	var mains []string
	for _, o := range outs {
		rel, ok := strings.CutPrefix(o.Path, formulaOutPrefix)
		if !ok {
			continue
		}
		content := o.Content
		if plant != nil {
			content = plant(rel, content)
		}
		if err := writeTypedFile(filepath.Join(dir, filepath.FromSlash(rel)), content); err != nil {
			return err
		}
		mains = append(mains, cppEntries(rel, content)...)
	}
	mod := goModText(formulaModule)
	if err := writeTypedFile(filepath.Join(dir, goModFile), []byte(mod)); err != nil {
		return err
	}
	return writeTypedFile(filepath.Join(dir, cppMain), []byte(cppMainText(mains)))
}

// runTargets runs every target at once, each in a cxx slot, and returns their failures in
// target order.
func runTargets(dir string, targets []ftarget) []fverdict {
	got := make([]fverdict, len(targets))
	var wg sync.WaitGroup
	for i, tg := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer recoverVerdict(&got[i].verdict)
			got[i] = runTarget(dir, i, tg)
			fmt.Fprintf(os.Stderr, "progen: formulas target %s done\n", tg.name)
		}()
	}
	wg.Wait()
	var failed []fverdict
	for i, v := range got {
		if v.Kind != "" && len(v.keys) == 0 {
			v.target, v.keys = targets[i].name, []string{v.Sig}
		}
		if v.Kind != "" {
			failed = append(failed, v)
		}
	}
	return failed
}

func runTarget(dir string, i int, tg ftarget) fverdict {
	switch tg.family {
	case familyGo:
		return runGoTarget(dir, tg)
	case familyCpp:
		return runCppTarget(dir, i, tg)
	}
	return runTSTarget(dir, tg)
}
