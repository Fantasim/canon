//go:build linux

package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/types"
)

// cxxOfC is the C++ compiler a C compiler's rows are compared with.
var cxxOfC = map[string]string{cGCC: "g++", cClang: "clang++"}

// allocators are what a C reader object may not leave undefined (ADR-0031 §0, the bug bar).
var allocators = [...]string{"malloc", "calloc", "realloc", "free", "aligned_alloc"}

// scanFields are the fields C-scan reads of the bench table: an Int, an enum and a String, as P5 §4.1's price, kind and name.
func scanFields() []string {
	return []string{fmt.Sprintf(intFieldFmt, 0), fmt.Sprintf(keyFieldFmt, 0), fmt.Sprintf(stringFmt, 0)}
}

// cRow is one C compiler's programs: its driver (ADR-0031 §5.2), the bench's harness over the same reader, and the reader's own objects, whose symbols B4 reads.
type cRow struct {
	name, driver, harness string
	objects               []string
}

// cSource is a C data emit's driver.
type cSource struct {
	file    string
	content []byte
}

// cDriverOf is the driver of p's C data emit, nil for a package without one.
func cDriverOf(t *testing.T, p *ir.Package) *cSource {
	t.Helper()
	e := emitOf(p, ir.TargetC, ir.ModeData)
	if e == nil {
		return nil
	}
	f, err := cgen.DriverSource(p, e)
	if err != nil || len(f) != 1 {
		t.Fatalf("the C driver of %s: %d files, %v", p.Name, len(f), err)
	}
	return &cSource{file: f[0].Path, content: f[0].Content}
}

// hasCData reports whether value name of p is read by a C data emit.
func hasCData(p *ir.Package, name string) bool {
	e := emitOf(p, ir.TargetC, ir.ModeData)
	return e != nil && (e.Values == nil || slices.Contains(e.Values, name))
}

// cRows are the C99 rows of gcc and clang (testkit/cc), the compilers the bench measures at -O2.
func cRows(t *testing.T) []cc.Row {
	t.Helper()
	rows := slices.DeleteFunc(cc.StandardRows(t), func(r cc.Row) bool { return !strings.HasSuffix(r.Name, cc.Standards[0]) })
	if len(rows) != len(cxxOfC) {
		t.Fatalf("the C bench needs gcc and clang at %s: rows %v", cc.Standards[0], rows)
	}
	return rows
}

// cName is the compiler a row's name starts with.
func cName(r cc.Row) string {
	name, _, _ := strings.Cut(r.Name, cc.Standards[0])
	return name
}

// cFiles writes under dir the headers and sources of emit e of p and of the same-mode emits of its imports, at their paths in the project; the sources that are the reader's own, a runtime that two directories hold once.
func (s *subject) cFiles(t *testing.T, dir string, e *ir.Emit) []string {
	t.Helper()
	var sources []string
	seen := map[string]bool{}
	for _, x := range s.closure(s.data, e) {
		from := filepath.Join(s.dir, filepath.FromSlash(x.e.Dir))
		entries, err := os.ReadDir(from)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range entries {
			ext := filepath.Ext(f.Name())
			if ext != filepath.Ext(cxxHeaderExt) && ext != cSourceExt {
				continue
			}
			body, err := os.ReadFile(filepath.Join(from, f.Name()))
			if err != nil {
				t.Fatal(err)
			}
			write(t, dir, path.Join(x.e.Dir, f.Name()), body)
			if ext == cSourceExt && !seen[string(body)] {
				seen[string(body)] = true
				sources = append(sources, path.Join(x.e.Dir, f.Name()))
			}
		}
	}
	return sources
}

// buildC builds, for gcc and clang at -O2, the driver and the harness of the subject's C data emit; nil when it has none.
func (s *subject) buildC(t *testing.T, work string, src *cSource) []cRow {
	t.Helper()
	if src == nil {
		return nil
	}
	e := need(t, emitOf(s.data, ir.TargetC, ir.ModeData), s.data, "c data emit")
	harness := s.cHarness(t, e, src.file)
	var out []cRow
	for _, row := range cRows(t) {
		name := cName(row)
		dir := filepath.Join(work, cDirPrefix+name)
		reader := s.cFiles(t, dir, e)
		driverAt, harnessAt := path.Join(e.Dir, src.file), path.Join(e.Dir, cHarnessFile)
		write(t, dir, driverAt, src.content)
		write(t, dir, harnessAt, []byte(harness))
		object := func(source string) string { return cc.Object(t, dir, row, filepath.FromSlash(source), cOpt) }
		c := cRow{name: name, driver: filepath.Join(dir, cDriverExe), harness: filepath.Join(dir, cHarnessExe)}
		for _, source := range reader {
			c.objects = append(c.objects, object(source))
		}
		for exe, main := range map[string]string{c.driver: driverAt, c.harness: harnessAt} { //canon:unordered each program alone
			args := append(slices.Clone(c.objects), object(main))
			runIn(t, dir, nil, row.Compiler, append(args, cLinkFlag, exe)...)
		}
		out = append(out, c)
	}
	return out
}

// cTokens are the harness's C expressions for the value: its container, its open, its row lookup and read, its row count.
func (s *subject) cTokens(e *ir.Emit) []string {
	pl, v := ir.PlanCNames(s.data, e), s.value
	pos := pl.RootPosition(v)
	open := fmt.Sprintf(cOpenFmt, pl.Accessor(pos, cruntime.COpen))
	if pl.TakesScratch(v) {
		open = fmt.Sprintf(cOpenSizedFmt, v.Name)
	}
	rows, row := cOne, cNoRow
	if s.shape.hasRows {
		rows = fmt.Sprintf(cLenFmt, pl.Accessor(pos, cruntime.CLen))
	}
	if s.shape.hasRows && s.shape.key != "" {
		rec, ok := v.Type.Elem.Named.(*ir.Record)
		if ok {
			key := cStringKey
			if s.shape.intKey {
				key = s.shape.key
			}
			row = fmt.Sprintf(cRowFmt, pl.Row(pos), pl.ViewName(rec), pl.Accessor(pos, cruntime.CFind), key, pl.Accessor(pos, cruntime.CRead))
		}
	}
	scratch := cNoScratch
	if pl.TakesScratch(v) {
		scratch = cOne
	}
	return []string{tokContainer, pl.Container(v), tokCOpen, open, tokCRow, row, tokRows, rows, tokCName, v.Name, tokScratch, scratch}
}

// cHarness is the harness text of the subject over driver file, its tokens replaced.
func (s *subject) cHarness(t *testing.T, e *ir.Emit, driver string) string {
	t.Helper()
	return replaced(text(t, textCHarness), append([]string{tokDriver, driver}, s.cTokens(e)...)...)
}

// cxxScanOf is the C++ data harness's loop reading fields of every row of the value's record, "" for none.
func (s *subject) cxxScanOf(e *ir.Emit) string {
	if len(s.scan) == 0 || !s.shape.hasRows {
		return ""
	}
	rec, ok := s.value.Type.Elem.Named.(*ir.Record)
	if !ok {
		return ""
	}
	pl := ir.PlanCppNames(s.data, e)
	var terms []string
	for _, name := range s.scan {
		i := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == name })
		if i < 0 {
			return ""
		}
		getter, _ := pl.FieldGetter(rec.Fields[i])
		format := cxxScanNumber
		if rec.Fields[i].Type.Kind == types.String {
			format = cxxScanString
		}
		terms = append(terms, fmt.Sprintf(format, getter))
	}
	return fmt.Sprintf(cxxScanLoop, strings.Join(terms, cxxPlus))
}
