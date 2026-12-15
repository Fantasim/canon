package build

import (
	"context"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
)

// API.md B5, F7 (DECISIONS 651): canon test's static block merges what each run kept, then cuts once
// more at MaxFindings; the findings kept are the first in F2 order of that merge, while its counts
// stay exact: 700 errors and 700 warnings keep 1,000 and count 700 + 700.
func TestStaticMergedCutCountsExactly(t *testing.T) {
	base := layersAnalysis(t)
	r := base.r
	errs, wbag := diag.NewBag(base.Files(), "a"), diag.NewBag(base.Files(), "a")
	for i := range 700 {
		diag.E5001.At(source.Span{}, strconv.Itoa(i)).Report(errs)
		diag.W5001.At(source.Span{}, strconv.Itoa(i)).Report(wbag)
	}
	warns := warningsOf(&Result{Findings: Findings{Files: base.Files(), List: wbag.Findings(), Summary: wbag.Summary()}}, "a")
	part := Findings{Files: base.Files()}
	part.addErrors(errs)
	got := r.static(map[*diag.Bag]Findings{r.s.bag("a"): part}, map[string]Findings{"a": warns})
	if len(got.List) != 1000 {
		t.Errorf("kept %d findings, want 1000", len(got.List))
	}
	if got.Summary.Errors != 700 || got.Summary.Warnings != 700 {
		t.Errorf("summary %d errors + %d warnings, want 700 + 700", got.Summary.Errors, got.Summary.Warnings)
	}
	kept := 0
	for _, f := range got.List {
		if f.Severity == diag.Error {
			kept++
		}
	}
	if kept != 700 {
		t.Errorf("kept %d errors, want all 700 (with equal spans, F2's code key puts the errors first)", kept)
	}
	want := []diag.Truncation{{Package: "a", Warnings: 400}}
	if len(got.Summary.Truncated) != 1 || got.Summary.Truncated[0] != want[0] {
		t.Errorf("truncated %+v, want %+v", got.Summary.Truncated, want)
	}
}

// API.md B5, F7 (DECISIONS 651): through Project.Test with MaxFindings 3, package a's 3 errors and 2
// W1003 warnings keep 3, count 3 errors + 2 warnings, and report one truncation of what the cut dropped.
func TestTestStaticTruncationCounts(t *testing.T) {
	fsys := roFS{
		"law/project.canon": srcFile("project acme {\n  canon: \"0.2\"\n}\n"),
		"law/a/a.canon":     srcFile("/// A.\npackage a\n\n/// P.\nconst low = 1\n\n/// X.\nlet x: Int(1..) = 0\n\n/// Y.\nlet y: Int(1..) = 0\n\n/// Z.\nlet z: Int(1..) = 0\n\n/// Q.\nconst high = 2\n"),
	}
	p, err := Open(fsys, "/law", Options{MaxFindings: 3})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Test(context.Background(), []string{"a"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sum := res.Static.Summary
	want := diag.Truncation{Package: "a", Errors: 1, Warnings: 1}
	if len(res.Static.List) != 3 || sum.Errors != 3 || sum.Warnings != 2 || len(sum.Truncated) != 1 || sum.Truncated[0] != want {
		t.Errorf("kept %d, summary %+v: want 3 kept, 3 errors + 2 warnings, truncated %+v", len(res.Static.List), sum, want)
	}
}

// API.md B5, F7 (DECISIONS 651; owed 20): through Project.Test with MaxFindings 3, package a's 5 phase-2 errors keep 3, count 5, and report one truncation of the 2 errors the cut dropped, which addErrors adds back from the bag's own summary.
func TestTestStaticErrorsTruncationCounts(t *testing.T) {
	fsys := roFS{
		"law/project.canon": srcFile("project acme {\n  canon: \"0.2\"\n}\n"),
		"law/a/a.canon":     srcFile("/// A.\npackage a\n\n/// A.\nlet a: Int = \"a\"\n\n/// B.\nlet b: Int = \"b\"\n\n/// C.\nlet c: Int = \"c\"\n\n/// D.\nlet d: Int = \"d\"\n\n/// E.\nlet e: Int = \"e\"\n"),
	}
	p, err := Open(fsys, "/law", Options{MaxFindings: 3})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Test(context.Background(), []string{"a"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sum := res.Static.Summary
	want := diag.Truncation{Package: "a", Errors: 2}
	if len(res.Static.List) != 3 || sum.Errors != 5 || len(sum.Truncated) != 1 || sum.Truncated[0] != want {
		t.Errorf("kept %d, summary %+v: want 3 kept, 5 errors, truncated %+v", len(res.Static.List), sum, want)
	}
}
