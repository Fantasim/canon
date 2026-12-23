package ir_test

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

const (
	cFixtures   = "../gen/c/testdata" // the C generator's fixture projects
	cStaticMark = "_d_"               // the static and the stamped names of a .gen.c, which are none of the scope's (DECISIONS 781 (6))
)

// cWrittenDirs are the fixtures whose plans are compared with what gen/c writes: those that hold every construct of a mode.
var cWrittenDirs = []string{"baked", "data", "declared", "foreign", "keys", "lookups", "optrec", "selection", "trees", "types", "viewless"}

var (
	cWordPattern = regexp.MustCompile("[A-Za-z_][A-Za-z0-9_]*")
	cAside       = regexp.MustCompile("(?s)/\\*.*?\\*/|//[^\\n]*|\"(\\\\.|[^\"\\\\])*\"") // a comment or a string
)

// cFixture is stage E over the fixture project dir.
func cFixture(t *testing.T, dir string) []*ir.Package {
	t.Helper()
	proj, err := build.Open(build.OS(), fixture.Project(t, filepath.Join(cFixtures, dir)), build.Options{Roots: map[string]string{"out": t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := proj.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return a.IR()
}

// cWords are the identifiers of the files gen/c writes for p's emit e, its comments and strings aside.
func cWords(t *testing.T, p *ir.Package, e *ir.Emit) map[string]bool {
	t.Helper()
	files, err := cgen.Generate(p, e)
	if err != nil {
		t.Fatalf("%s: %v", p.Name, err)
	}
	words := map[string]bool{}
	for _, f := range files {
		if strings.Contains(f.Path, ".gen.") {
			for _, w := range cWordPattern.FindAllString(cAside.ReplaceAllString(string(f.Content), " "), -1) {
				words[w] = true
			}
		}
	}
	return words
}

// cWritten is a package's plan in one mode and the words its emit writes.
type cWritten struct {
	pl    *ir.CNamePlan
	words map[string]bool
	what  string
}

// cModes are p's c emits, each in its own mode and a baked one in types mode too.
func cModes(p *ir.Package) []*ir.Emit {
	var out []*ir.Emit
	for _, e := range p.Emits {
		if e.Target != ir.TargetC {
			continue
		}
		out = append(out, e)
		if e.Mode == ir.ModeBaked {
			types := *e
			types.Mode = ir.ModeTypes
			out = append(out, &types)
		}
	}
	return out
}

// CODEGEN.md §3.5 CN-08, §8a.5, §8a.6 CS-20 to CS-23, §8a.12 CBR-04 (DECISIONS 780): in each mode the C plan of a package names what its emit writes and nothing else: every name of its scopes is a word of the generated files, a method's prototype being written by any package that reads its record, and every word beginning with the package's prefix, the static and stamped ones aside, is one the plan holds.
func TestCPlanNamesWritten(t *testing.T) {
	t.Parallel()
	for _, dir := range cWrittenDirs {
		var modes []cWritten
		all := map[string]bool{}
		for _, p := range cFixture(t, dir) {
			for _, e := range cModes(p) {
				words := cWords(t, p, e)
				maps.Copy(all, words)
				modes = append(modes, cWritten{ir.PlanCNames(p, e), words, fmt.Sprintf("%s/%s, mode %v", dir, p.Name, e.Mode)})
			}
		}
		if len(modes) == 0 {
			t.Errorf("%s has no c emit", dir)
		}
		for _, m := range modes {
			m.check(t, all)
		}
	}
}

// check reports the names m's plan holds that no file writes, a prototype's sought in all, and the words written that it does not hold.
func (m cWritten) check(t *testing.T, all map[string]bool) {
	t.Helper()
	var unwritten, unheld []string
	for _, line := range cDeclaredLines(m.pl) {
		scope, name, _ := strings.Cut(line, " ")
		prototype := strings.Contains(scope, ".") && !strings.HasSuffix(scope, "."+cruntime.CMemberAs)
		if !m.words[name] && !(prototype && all[name]) {
			unwritten = append(unwritten, line)
		}
	}
	prefix := m.pl.Prefix()
	for w := range m.words { //canon:unordered sorted below
		if strings.HasPrefix(w, prefix+"_") && !strings.HasPrefix(w, prefix+cStaticMark) && !m.pl.Holds(w) {
			unheld = append(unheld, w)
		}
	}
	slices.Sort(unheld)
	if len(unwritten) > 0 || len(unheld) > 0 {
		t.Errorf("%s:\nnamed and not written: %q\nwritten and not named: %q", m.what, unwritten, unheld)
	}
}
