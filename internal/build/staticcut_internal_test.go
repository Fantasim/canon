package build

import (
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
	r.loaded = r.s.units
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
		t.Errorf("kept %d errors, want all 700 (F2 order puts errors first)", kept)
	}
	want := []diag.Truncation{{Package: "a", Warnings: 400}}
	if len(got.Summary.Truncated) != 1 || got.Summary.Truncated[0] != want[0] {
		t.Errorf("truncated %+v, want %+v", got.Summary.Truncated, want)
	}
}
