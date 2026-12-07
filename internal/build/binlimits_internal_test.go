package build

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
)

const binFileSizeSource = "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n}\n"

// BINARY.md §7, ADR-0028 §4 BUILD-BINOWN: the generator's wrapped file-size LimitError (a 2^30-byte file is too large to build in a test) is E8155 fileSize at the emit, nothing written for it; a check, which never encodes, reports none.
func TestFileSizeLimitIsFound(t *testing.T) {
	fsys := roFS{"p/project.canon": srcFile(binFileSizeSource), "p/a/a.canon": srcFile("/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n")}
	old := generators[ir.TargetBin]
	t.Cleanup(func() { generators[ir.TargetBin] = old })
	generators[ir.TargetBin] = func(*ir.Package, *ir.Emit) ([]ir.File, error) {
		return nil, fmt.Errorf("wrapped: %w", &binwire.LimitError{What: binwire.LimitFile, N: binwire.MaxFileBytes + 1, Max: binwire.MaxFileBytes, Path: "v"})
	}
	r := analyzedRun(t, fsys)
	if got := codeCounts(r)[diag.E8155.Def().Code]; got != 0 {
		t.Errorf("a check found %d findings of the code", got)
	}
	out, err := r.emit(context.Background(), BuildOptions{}, false)
	if err != nil || len(out) != 0 {
		t.Fatalf("emit: %d outputs, %v", len(out), err)
	}
	if got := codeCounts(r)[diag.E8155.Def().Code]; got != 1 {
		t.Errorf("fileSize: %d findings", got)
	}
}

// BINARY.md §7: each limit is its E8155 variant (a list of 16,777,216 elements is too large for the corpora tests that run every findings case several times).
func TestLimitFindingVariants(t *testing.T) {
	const n, limit = 9, 7
	span := source.Span{}
	for _, c := range []struct {
		what binwire.Limit
		want *diag.Builder
	}{
		{binwire.LimitFile, diag.E8155.AtFileSize(span, "v", n, limit)},
		{binwire.LimitCount, diag.E8155.AtCount(span, "v", "v.f", n, limit)},
		{binwire.LimitDepth, diag.E8155.AtDepth(span, "v", "v.f", limit)},
		{binwire.LimitSchema, diag.E8155.AtSchema(span, "v", n, limit)},
	} {
		got, want := diag.NewBag(&source.FileSet{}, "a"), diag.NewBag(&source.FileSet{}, "a")
		limitFinding(span, "v", &binwire.LimitError{What: c.what, N: n, Max: limit, Path: "v.f"}).Report(got)
		c.want.Report(want)
		if !reflect.DeepEqual(got.Findings(), want.Findings()) {
			t.Errorf("%v: %v, want %v", c.what, got.Findings(), want.Findings())
		}
	}
}
