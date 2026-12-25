//go:build linux

package cmem

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// readerObject is one object CM-07 measures: its source in the generated directory, and the sources whose external names
// it may leave undefined beside CBR-13's set.
type readerObject struct {
	name, source string
	calls        []string
}

// readerObjects are the C binary runtime and the bench table's data-mode reader of dir, in cm07Objects' order; the
// reader calls the runtime's stamped names.
func readerObjects(t *testing.T, dir string) []readerObject {
	t.Helper()
	runtime := runtimeSource(t, dir)
	return []readerObject{
		{name: cm07Runtime, source: runtime},
		{name: cm07Reader, source: cmemDataSource, calls: []string{runtime}},
	}
}

// runtimeSource is the file of dir holding the C binary runtime's embedded source.
func runtimeSource(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		text, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if string(text) == cruntime.BinSource {
			return e.Name()
		}
	}
	t.Fatalf("CM-07: the data emit wrote no C binary runtime into %s", cmemProject)
	return ""
}

// measureReader is CM-07 (1×: code does not scale with rows): the runtime and the reader on both targets.
func measureReader(t *testing.T) {
	t.Helper()
	p, e := cmemFixture(t, cmemDataEmit)
	dir := writeGenerated(t, p, e)
	rowsChangeNothing(t, p, e, dir)
	got := map[string]uint64{}
	objects := readerObjects(t, dir)
	for _, target := range cmemTargets(t) {
		for _, o := range objects {
			sizes, problems, unwind := readerProblems(t, dir, target, o)
			t.Logf(cm07UnwindFmt, objectID(o.name, target.name), unwind)
			for _, problem := range problems {
				t.Errorf("CM-07 %s: %s", objectID(o.name, target.name), problem)
			}
			for i, section := range cm07Sections {
				id := figureID(o.name, target.name, section)
				got[id] = sizes[i]
				first := cm07Recorded[id]
				t.Logf(cm07Fmt, id, sizes[i], float64(first)*cm07Bound, first, float64(sizes[i])/float64(first), cm07Bound)
			}
		}
	}
	for _, problem := range sizeProblems(got) {
		t.Errorf("CM-07 %s", problem)
	}
}

// rowsChangeNothing shows the figures hold at every scale: with twice the rows, every generated file is the same bytes.
func rowsChangeNothing(t *testing.T, p *ir.Package, e *ir.Emit, dir string) {
	t.Helper()
	files, err := cgen.Generate(cmemScaled(t, p, cm07Rows), e)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		once, err := os.ReadFile(filepath.Join(dir, f.Path))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(once, f.Content) {
			t.Errorf("CM-07: %s differs at %d times the rows", f.Path, cm07Rows)
		}
	}
	t.Logf("CM-07: %d generated files are the same bytes at %d times the rows", len(files), cm07Rows)
}

// objectID names one object on one target.
func objectID(object, target string) string { return object + " " + target }

// figureID names one section kind's bytes of one object on one target.
func figureID(object, target, section string) string {
	return objectID(object, target) + " " + section
}

// readerProblems builds o on target at -Os: the bytes of each of cm07Sections, and what breaks CM-07's zeros and CBR-13:
// a .data, .bss or .init_array byte, a relocation against data in its position-independent build, or an undefined symbol
// outside CBR-13's set; then the bytes of its unwind tables.
func readerProblems(t *testing.T, dir string, target cmemTarget, o readerObject) ([]uint64, []string, uint64) {
	t.Helper()
	var defined []string
	for _, src := range o.calls {
		defined = append(defined, cc.DefinedSymbols(t, target.object(t, dir, "calls", src, optSize))...)
	}
	obj := target.object(t, dir, "size", o.source, optSize)
	pic := target.object(t, dir, "pic", o.source, optSize, picFlag, dataSectionsFlag)
	var out []string
	for _, built := range []string{obj, pic} {
		if data := cc.DataSections(cc.Size(t, built)); len(data) > 0 {
			out = append(out, fmt.Sprintf("data sections %v", data))
		}
	}
	if relocs := cc.Relocs(t, pic); len(relocs) > 0 {
		out = append(out, fmt.Sprintf("relocations against data %v", relocs))
	}
	undefined := slices.DeleteFunc(target.row.Unexpected(cc.UndefinedSymbols(t, obj)), func(s string) bool {
		return slices.Contains(defined, s)
	})
	if len(undefined) > 0 {
		out = append(out, fmt.Sprintf("undefined %s", strings.Join(undefined, " ")))
	}
	sizes := make([]uint64, len(cm07Sections))
	for i, section := range cm07Sections {
		sizes[i] = sectionBytes(t, obj, section)
	}
	return sizes, out, sectionBytes(t, obj, cm07Unwind...)
}

// sizeProblems is CM-07's bound over every section kind of every object on every target: a figure that is missing or zero, one with no
// recorded figure to hold it to, or one past cm07Bound times the recorded.
func sizeProblems(got map[string]uint64) []string {
	var out []string
	for _, object := range cm07Objects {
		for _, target := range cmemTargetNames {
			for _, section := range cm07Sections {
				out = append(out, figureProblems(figureID(object, target, section), got)...)
			}
		}
	}
	return out
}

// figureProblems is what is wrong with the figure id of got: none, or one problem.
func figureProblems(id string, got map[string]uint64) []string {
	n, first := got[id], cm07Recorded[id]
	switch {
	case n == 0:
		return []string{id + ": not measured"}
	case first == 0:
		return []string{id + ": no recorded figure"}
	case float64(n) > float64(first)*cm07Bound:
		return []string{fmt.Sprintf("%s: %d bytes are past %g times %d", id, n, cm07Bound, first)}
	}
	return nil
}
