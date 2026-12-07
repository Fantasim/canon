package build

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
)

// BINARY.md §7: a limit no variant names is an internal error, never a finding.
func TestUnknownLimitIsInternal(t *testing.T) {
	if _, err := limitFinding(source.Span{}, "v", &binwire.LimitError{What: binwire.LimitSchema + 1}); !errors.Is(err, ErrInternal) {
		t.Errorf("an unknown limit: %v", err)
	}
}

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
		b, err := limitFinding(span, "v", &binwire.LimitError{What: c.what, N: n, Max: limit, Path: "v.f"})
		if err != nil {
			t.Fatal(err)
		}
		b.Report(got)
		c.want.Report(want)
		if !reflect.DeepEqual(got.Findings(), want.Findings()) {
			t.Errorf("%v: %v, want %v", c.what, got.Findings(), want.Findings())
		}
	}
}

// BINARY.md §7, CODEGEN.md §2.1: the file-size limit is reported once per value, at the span of its first copy, however many copies write it.
func TestFileSizeOncePerValueAtFirstCopy(t *testing.T) {
	src := "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: [\"@out/\", \"@out/two/\"] }\n"
	fsys := roFS{"p/project.canon": srcFile(binFileSizeSource), "p/a/a.canon": srcFile(src)}
	old := generators[ir.TargetBin]
	t.Cleanup(func() { generators[ir.TargetBin] = old })
	generators[ir.TargetBin] = func(*ir.Package, *ir.Emit) ([]ir.File, error) {
		return nil, fmt.Errorf("wrapped: %w", &binwire.LimitError{What: binwire.LimitFile, N: binwire.MaxFileBytes + 1, Max: binwire.MaxFileBytes, Path: "v"})
	}
	r := analyzedRun(t, fsys)
	if _, err := r.emit(context.Background(), BuildOptions{}, false); err != nil {
		t.Fatal(err)
	}
	var found []diag.Finding
	for _, f := range r.bags["a"].Findings() {
		if f.Code == diag.E8155.Def().Code {
			found = append(found, f)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d fileSize findings for two copies, want 1", len(found))
	}
	if want := r.emitSpan(r.ir[0], r.ir[0].Emits[0]); want == (source.Span{}) || found[0].Span != want {
		t.Errorf("span %v, want the first copy's %v", found[0].Span, want)
	}
}
