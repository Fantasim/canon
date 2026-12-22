package ir_test

import (
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// decimalDigits are the digits a family's number is written with; textExt ends a case's file no world reads.
const decimalDigits, textExt = "0123456789", ".txt"

// The C++ gen/cpp writes, generated here from the cases of fixedCorpus, which must build clean, and of every other case of the package's testdata that does, or pinned as goldens: the examples' and gen/cpp's own.
var (
	fixedCorpus  = []string{"testdata/cppfixed/*.txtar", "testdata/cppplan/*.txtar"}
	wideCorpus   = "testdata/*/*.txtar"
	fixedGoldens = []string{"../../examples", "../gen/cpp/testdata/golden"}
)

// TestFixedLocalsMatchGeneratedCpp is CODEGEN.md §7.9 (TIDY fixed locals): every identifier gen/cpp writes that the fixed-local tables list, alone or in a numbered family, is declared by the plan of the emit that wrote it, so a #define spelled so by a package the emit does not read is judged.
func TestFixedLocalsMatchGeneratedCpp(t *testing.T) {
	t.Parallel()
	eachCppEmit(t, func(t *testing.T, _ golden.Case, p *ir.Package, e *ir.Emit, files []ir.File) {
		t.Helper()
		pl := ir.PlanCppNames(p, e)
		for _, id := range generatedIdents(files) {
			if ir.CppFixedLocal(id) && !ir.CppLocalDeclared(pl, id) {
				t.Errorf("%s writes the fixed local %s, which its plan does not declare", p.Name, id)
			}
		}
	})
}

// TestFixedLocalsWritten is CODEGEN.md §7.9 (TIDY fixed locals): every local the tables list, and a name of every family, is in the C++ gen/cpp writes, the corpus's or a golden's, so the tables hold no name the generator has stopped writing.
func TestFixedLocalsWritten(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	eachCppEmit(t, func(t *testing.T, _ golden.Case, _ *ir.Package, _ *ir.Emit, files []ir.File) {
		t.Helper()
		for _, id := range generatedIdents(files) {
			seen[id] = true
		}
	})
	eachGolden(t, func(_, code string) {
		cppruntime.Scan(code, func(w string) { seen[w] = true })
	})
	ids := slices.Sorted(maps.Keys(seen))
	names, families := ir.CppFixedListed()
	for _, n := range names {
		if !seen[n] {
			t.Errorf("%s: listed, but no C++ gen/cpp writes declares it", n)
		}
	}
	for _, first := range families {
		prefix := strings.TrimRight(first, decimalDigits)
		if !slices.ContainsFunc(ids, func(id string) bool { return inFamily(id, prefix) }) {
			t.Errorf("%s: listed, but no C++ gen/cpp writes holds a name of the family", first)
		}
	}
}

// eachCppEmit calls check with the files gen/cpp writes for each baked, data or types cpp emit of every case of fixedCorpus, then of the other cases of wideCorpus that build clean: values from the case's JSON files, fns' vectors faked so that each conformance file is written.
func eachCppEmit(t *testing.T, check func(t *testing.T, c golden.Case, p *ir.Package, e *ir.Emit, files []ir.File)) {
	t.Helper()
	var strict []string
	for _, glob := range fixedCorpus {
		strict = append(strict, loadCases(t, glob)...)
	}
	all := loadCases(t, wideCorpus)
	for _, path := range all {
		casesAt(t, path, slices.Contains(strict, path), check)
	}
}

// loadCases are the paths of the cases glob matches.
func loadCases(t *testing.T, glob string) []string {
	t.Helper()
	paths, err := filepath.Glob(glob)
	if err != nil || len(paths) == 0 {
		t.Fatalf("%s: %v", glob, err)
	}
	return paths
}

// casesAt runs check over the cpp emits of the case at path; a case that does not build clean fails when strict, else is skipped.
func casesAt(t *testing.T, path string, strict bool, check func(t *testing.T, c golden.Case, p *ir.Package, e *ir.Emit, files []ir.File)) {
	t.Helper()
	cases, err := golden.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	c := cases[0]
	t.Run(path, func(t *testing.T) {
		pkgs, clean := buildCase(t, c)
		if !clean && strict {
			t.Fatal("findings in a case of the corpus")
		}
		if !clean {
			return
		}
		for _, p := range pkgs {
			for _, e := range p.Emits {
				if e.Target != ir.TargetCpp || e.Mode == ir.ModeDefines {
					continue
				}
				files, err := cppgen.Generate(p, e)
				if err != nil && strict {
					t.Fatalf("%s: %v", p.Name, err)
				}
				if err == nil {
					check(t, c, p, e, files)
				}
			}
		}
	})
}

// buildCase builds every package of c, its project file and marks applied, and reports whether it has no finding.
func buildCase(t *testing.T, c golden.Case) ([]*ir.Package, bool) {
	t.Helper()
	w := newWorld(t)
	for _, f := range c.Archive.Files {
		switch {
		case f.Name == projectFile:
			w.useProject(t, f.Data)
		case f.Name == marksFile:
			w.markLines(string(f.Data))
		case path.Ext(f.Name) != textExt:
			w.add(t, f.Name, f.Data)
		}
	}
	w.calls = w.fixtureCalls
	pkgs := w.build(t)
	if !strings.HasPrefix(w.findings(t), noFindings) {
		return nil, false
	}
	for _, p := range pkgs {
		fakeVectors(p)
	}
	return pkgs, true
}

// generatedIdents are the identifiers of the header, source and conformance files, sorted, outside comments and literals.
func generatedIdents(files []ir.File) []string {
	seen := map[string]bool{}
	for _, f := range files {
		if !strings.HasPrefix(filepath.Base(f.Path), cppRuntimePrefix) {
			cppruntime.Scan(string(f.Content), func(w string) { seen[w] = true })
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// inFamily reports id spelled prefix and a decimal number.
func inFamily(id, prefix string) bool {
	n, ok := strings.CutPrefix(id, prefix)
	return ok && n != "" && strings.Trim(n, decimalDigits) == ""
}
