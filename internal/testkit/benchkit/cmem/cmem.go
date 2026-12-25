//go:build linux

package cmem

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/benchkit"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/value"
)

// cmemScale is what one scale measured: the data object's bytes by target, the lower bound, the CPU of a full Read pass.
type cmemScale struct {
	bytes  map[string]uint64
	bound  int
	readNS float64
}

// Run is the C memory bench at these multiples of the bench table's rows: CM-01 to CM-07 of IMPLEMENTATION-PLAN.md §7.6; any miss fails t.
func Run(t *testing.T, scales []int) {
	t.Helper()
	scales = slices.Sorted(slices.Values(scales))
	t.Log(benchkit.Machine())
	cc.Find(t)
	pkg, emit := cmemFixture(t, cmemEmit)
	got := map[int]cmemScale{}
	for _, s := range scales {
		got[s] = measureScale(t, pkg, emit, s)
		runtime.GC()
		debug.FreeOSMemory()
	}
	judgeScale(t, got)
	measureReader(t)
}

// judgeScale is CM-06: 10× costs at most 12 × 1× in bytes and in CPU; checked when both scales ran (DECISIONS 766 (1)).
func judgeScale(t *testing.T, got map[int]cmemScale) {
	t.Helper()
	one, ok1 := got[1]
	top, okTop := got[cmemTopScale]
	if !ok1 || !okTop {
		t.Logf("CM-06 not checked: it needs scales 1 and %d", cmemTopScale)
		return
	}
	for _, target := range cmemTargetNames {
		check(t, "CM-06 bytes "+target, float64(top.bytes[target])/float64(one.bytes[target]), cmemScaleBound)
	}
	check(t, "CM-06 CPU", top.readNS/one.readNS, cmemScaleBound)
}

// check prints got beside its bound and fails past it.
func check(t *testing.T, id string, got, bound float64) {
	t.Helper()
	t.Logf(cmemCheckFmt, id, got, bound)
	if got > bound {
		t.Errorf("%s: %.4f is past %g", id, got, bound)
	}
}

// cmemFixture is CM-01's package: datagen's table, its emits replaced by line: one `emit c` of the table, the data fixture's with an `emit bin` of it beside.
func cmemFixture(t *testing.T, line string) (*ir.Package, *ir.Emit) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), cmemProject)
	goTool, err := exec.LookPath(benchkit.GoTool)
	if err != nil {
		t.Fatal(err)
	}
	// Not exec.Command: gosec G204 reads its variable path as a tainted launch (as cc's harness does).
	cmd := &exec.Cmd{Path: goTool, Args: []string{goTool, "run", datagenPath, "-out", dir, "-variant", cmemVariant}}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("datagen: %v\n%s", err, out)
	}
	rewriteEmits(t, dir, line)
	p, err := build.Open(build.OS(), dir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range a.Result().List {
		if f.Severity == diag.Error {
			t.Fatalf("the fixture has an error finding: %s: %s", f.Code, f.Message)
		}
	}
	for _, pkg := range a.IR() {
		for _, e := range pkg.Emits {
			if e.Target == ir.TargetC {
				return pkg, e
			}
		}
	}
	t.Fatal("no emit c in the fixture")
	return nil, nil
}

// rewriteEmits replaces the fixture's emits with line.
func rewriteEmits(t *testing.T, dir, line string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	text, err := root.ReadFile(cmemSource)
	if err != nil {
		t.Fatal(err)
	}
	text = regexp.MustCompile(emitLinePattern).ReplaceAll(text, nil)
	if err := root.WriteFile(cmemSource, append(text, line...), cmemFilePerm); err != nil {
		t.Fatal(err)
	}
}

// cmemScaled is p with its table k times the rows: block b of row j is row j with the key of row b×n+j (as the binary data bench scales).
func cmemScaled(t *testing.T, p *ir.Package, k int) *ir.Package {
	t.Helper()
	q := *p
	q.Values = slices.Clone(p.Values)
	for i, v := range q.Values {
		table, ok := v.V.(*value.Table)
		if !ok || v.Name != cmemTable {
			continue
		}
		scaled := *v
		scaled.V, scaled.IDs = scaledTable(table, k)
		q.Values[i] = &scaled
		return &q
	}
	t.Fatalf("package %s has no table %s", p.Name, cmemTable)
	return nil
}

// scaledTable is table's rows k times over, with its keys: the first block keeps them, the later ones number on in the same form.
func scaledTable(table *value.Table, k int) (*value.Table, []string) {
	n := len(table.Entries)
	first := table.Entries[0].Ident.Key.S
	prefix := strings.TrimRightFunc(first, unicode.IsDigit)
	entries, keys := make([]*value.Record, 0, n*k), make([]string, 0, n*k)
	for b := range k {
		for j, src := range table.Entries {
			row, id := *src, *src.Ident
			if b > 0 {
				id.Key = value.Key{S: fmt.Sprintf(cmemKeyFmt, prefix, len(first)-len(prefix), b*n+j+1)}
			}
			row.Ident = &id
			entries, keys = append(entries, &row), append(keys, id.Key.S)
		}
	}
	return &value.Table{T: table.T, Entries: entries, P: table.P}, keys
}

// measureScale measures one scale: the bytes of both targets against the bound (CM-03), the zeros (CM-04), the CPU, and at 1× the code (CM-05).
func measureScale(t *testing.T, base *ir.Package, e *ir.Emit, s int) cmemScale {
	t.Helper()
	p := base
	if s > 1 {
		p = cmemScaled(t, base, s)
	}
	bound, err := benchkit.LowerBound(p, e)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf(cmemBoundFmt, s, bound.Bytes)
	runtime.GC()
	debug.FreeOSMemory()
	dir := cmemGenerate(t, p, e)
	t.Logf(cmemGeneratedFmt, s, dirBytes(t, dir))
	out := cmemScale{bytes: map[string]uint64{}, bound: bound.Bytes}
	for _, target := range cmemTargets(t) {
		obj := target.object(t, dir, target.name, cmemDataSource, optSize)
		out.bytes[target.name] = sectionBytes(t, obj, rodataSection)
		t.Logf(cmemBytesFmt, s, target.name, out.bytes[target.name], bound.Bytes)
		ratio, id := float64(out.bytes[target.name])/float64(bound.Bytes), fmt.Sprintf("CM-03 %dx %s", s, target.name)
		if s <= cmemTopScale {
			check(t, id, ratio, cmemRatioBound)
		} else {
			t.Logf(cmemReportFmt, id, ratio)
		}
		zeros(t, obj, target.name)
	}
	if s == 1 {
		columnReport(t, p, e, bound)
		codeSizes(t, p, e)
	}
	out.readNS = runDriver(t, dir, s)
	return out
}

// writeGenerated writes the C files of p's emit into a new directory.
func writeGenerated(t *testing.T, p *ir.Package, e *ir.Emit) string {
	t.Helper()
	files, err := cgen.Generate(p, e)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Content, cmemFilePerm); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// cmemGenerate is writeGenerated with the bench's driver beside the files.
func cmemGenerate(t *testing.T, p *ir.Package, e *ir.Emit) string {
	t.Helper()
	dir := writeGenerated(t, p, e)
	if err := os.WriteFile(filepath.Join(dir, cmemDriver), []byte(driverText), cmemFilePerm); err != nil {
		t.Fatal(err)
	}
	return dir
}

// columnReport prints, per column, the layout's bytes beside the lower bound's (ADR-0030 §3.7: the record is printed, never written).
func columnReport(t *testing.T, p *ir.Package, e *ir.Emit, bound benchkit.Bound) {
	t.Helper()
	lay, err := clayout.LayoutSelected(p, e.Values)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("layout pool: %d bytes", len(lay.Pool.Bytes))
	for _, v := range lay.Values {
		t.Logf("layout record of %s:\n%s", v.Name, v.Record())
		for _, s := range v.Segments {
			for _, c := range s.Columns {
				t.Logf("layout column %s %s %s/%s: %d bytes", s.Position, c.Path, c.Form, c.Coding, columnBytes(c))
			}
		}
	}
	for _, ids := range lay.IDs {
		t.Logf("layout id block:\n%s", ids.Record())
	}
	var enums int
	for _, en := range lay.Enums {
		for _, c := range []*clayout.Column{en.Names, en.Wires, en.Retired, en.Codes} {
			if c != nil {
				enums += columnBytes(c)
			}
		}
	}
	t.Logf("layout enum tables: %d bytes", enums)
	for _, part := range bound.Parts {
		t.Logf("bound part %s: %d bytes", part.Name, part.Bytes)
	}
}

// columnBytes are the bytes of a column's own arrays; a shared one is counted where it is emitted.
func columnBytes(c *clayout.Column) int {
	var n int
	for _, a := range c.Arrays {
		if a.Shares == "" {
			n += len(a.Bytes) + len(a.Words)*a.Width/bitsPerByte
		}
	}
	return n
}

// dirBytes are the bytes of the files of dir.
func dirBytes(t *testing.T, dir string) int64 {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var n int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		n += info.Size()
	}
	return n
}
