package build

import (
	"context"
	"reflect"
	"runtime"
	"testing"
	"weak"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/syntax"
)

const (
	releaseProject = "project acme {\n  canon: \"0.1\"\n}\n"
	releasePackage = `/// A.
package a

/// A const named against its convention.
const version = 7

test "fails" {
  expect version == 8
}

test "passes" {
  expect version == 7
}
`
	releaseFailing   = "fails"
	releaseTestCount = 2
	releaseChecks    = 2 // phase 2 of the test run, then of the warning pass
)

// releasedFields are the run fields the warning pass never reads (ADR-0027 §17.2 (b)).
var releasedFields = []string{
	"ev", "host", "vix", "rix", "assets", "runner", "fold", "folds", "ownReads", "wideReads",
	"prog", "ir", "order", "cps", "texts", "refused", "locks",
}

// keptFields are the run fields the warning pass and the manifest still read.
var keptFields = []string{"p", "s", "selected", "loaded", "bags"}

// held is the names of the run's fields among names that still hold a value.
func held(r *run, names []string) []string {
	var out []string
	for _, name := range names {
		if !reflect.ValueOf(r).Elem().FieldByName(name).IsZero() {
			out = append(out, name)
		}
	}
	return out
}

// releaseRun is canon test over a project with a warning and a failing test, its Checker watching
// what the run still holds when the warning pass's phase 2 starts.
func releaseRun(t *testing.T) (res *TestResult, atWarnings []string, firstFreed bool) {
	t.Helper()
	fsys := roFS{
		"p/project.canon": srcFile(releaseProject),
		"p/a/a.canon":     srcFile(releasePackage),
	}
	var r *run
	var first weak.Pointer[check.Program]
	calls := 0
	checker := func(ctx context.Context, proj *project.Project, files []*syntax.File, bags map[string]*diag.Bag) *check.Program {
		calls++
		prog := check.Check(ctx, proj, files, bags, eval.NewFolder(bags, eval.Options{}))
		if calls == 1 {
			first = weak.Make(prog)
			return prog
		}
		runtime.GC()
		atWarnings, firstFreed = held(r, releasedFields), first.Value() == nil
		return prog
	}
	p, err := Open(newEditFS(fsys), archiveRoot, Options{Checker: checker})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if r, err = p.prepare(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if res, err = r.test(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if calls != releaseChecks {
		t.Fatalf("phase 2 ran %d times, want %d", calls, releaseChecks)
	}
	return res, atWarnings, firstFreed
}

// DECISIONS 553 (D-TESTRELEASE): the warning pass starts with the test run released, and
// the findings, outcomes and manifest are those of holding it (DECISIONS 449).
func TestTestReleasesBeforeWarningPass(t *testing.T) {
	res, atWarnings, firstFreed := releaseRun(t)
	if len(atWarnings) != 0 {
		t.Errorf("the warning pass starts with the test run still holding %v", atWarnings)
	}
	if !firstFreed {
		t.Error("the test run's program is still reachable when the warning pass starts")
	}
	if len(res.Tests) != releaseTestCount || res.Tests[0].Name != releaseFailing || res.Tests[0].Passed || !res.Tests[1].Passed {
		t.Errorf("tests: %+v", res.Tests)
	}
	if len(res.Static.List) != 1 || res.Static.List[0].Code != diag.W1003.Def().Code || res.Static.Summary.Warnings != 1 || res.Static.Summary.Errors != 0 {
		t.Errorf("static: %+v", res.Static.Findings)
	}
	if len(res.Manifest) == 0 {
		t.Error("no manifest")
	}
}

// DECISIONS 553 (D-TESTRELEASE), pin: release clears every field the warnings half never reads
// and keeps every one it does. Without the release the first list is not empty, which is how the
// pin fails.
func TestReleaseKeepsWhatTheWarningsHalfReads(t *testing.T) {
	fsys := roFS{
		"p/project.canon": srcFile(releaseProject),
		"p/a/a.canon":     srcFile(releasePackage),
	}
	p, err := Open(newEditFS(fsys), archiveRoot, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	r, err := p.prepare(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.testHalf(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := held(r, releasedFields); len(got) == 0 {
		t.Fatal("the test half left nothing to release: the pin proves nothing")
	}
	r.release()
	if got := held(r, releasedFields); len(got) != 0 {
		t.Errorf("released fields still held: %v", got)
	}
	if kept := held(r, keptFields); len(kept) != len(keptFields) {
		t.Errorf("kept fields held: %v, want %v", kept, keptFields)
	}
}
