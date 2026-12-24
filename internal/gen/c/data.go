package cgen

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// reader is a data emit's binary reader being written (CODEGEN.md §8a.12): the file-scope names taken, the texts and refusals its functions name, the literals they compare, its static functions, each after those it calls, the stack each class's checks take (data_stack.go), the cycles of its recursive types with the words one level of each takes (data_cycle.go), what each function that steps over a value is passed for it and how the one being written leaves at a value that does not end by the end of its bytes (data_skip.go), the classes a handle's bytes hold (data_fill.go), the key columns the @reload values' refs are looked up in with each one's functions (data_snapshot.go), and the values' own definitions.
type reader struct {
	g         *gen
	taken     map[string]bool
	statics   map[string]string
	uses      map[string]bool
	texts     []string
	textAt    map[string]int
	textBytes int
	refusals  []refusal
	literals  []string
	made      map[fnKey]string
	frames    map[string]int
	cycles    *ir.ClassCycles
	walks     map[fnKey]*cycle
	cycled    map[ir.Type][]*stepClass
	keyed     map[*ir.Field]bool
	steps     *steps // the class of a cycle being stepped over, nil outside one
	levels    map[any]int
	carried   map[string]string
	leave     string
	handed    map[ir.Type]bool
	together  *columns
	files     []*snapshotFile
	fns, defs writer
}

// fnKey is a static function's identity: what it does, the class or type it reads, the key columns its refs are looked up in ("" for none), and what else tells two apart: the slot whose first byte it gives back, a path.
type fnKey struct {
	word       string
	of         any
	refs, also string
}

// newReader is the reader of g's data emit, every word its header and source hold so far taken, and every name another plan holds.
func newReader(g *gen) *reader {
	r := &reader{g: g, taken: map[string]bool{}, statics: map[string]string{}, uses: map[string]bool{}, textAt: map[string]int{}, made: map[fnKey]string{}, frames: map[string]int{}, cycles: ir.NewClassCycles(), walks: map[fnKey]*cycle{}, cycled: map[ir.Type][]*stepClass{}, levels: map[any]int{}, carried: map[string]string{}, handed: map[ir.Type]bool{}, together: &columns{values: g.pl.SnapshotValues(), heads: true}}
	maps.Copy(r.taken, g.held)
	for _, w := range wordPattern.FindAllString(g.h.String()+g.c.String(), -1) {
		r.taken[w] = true
	}
	for _, d := range ir.EmitDefines(g.p, g.e) {
		r.taken[g.pl.DefinesName(d)] = true
	}
	r.text("") // offset 0 is no text
	return r
}

// name takes a file-scope name for stem, pfx_d_<stem>, a number after it when something else has it.
func (r *reader) name(stem string) string {
	base := r.g.pl.Accessor(cruntime.CDetail, strings.ReplaceAll(stem, qnameSep, underscore))
	out := base
	for n := 1; r.taken[out]; n++ {
		out = fmt.Sprintf(numberedFormat, base, n)
	}
	r.taken[out] = true
	r.g.statics = append(r.g.statics, out)
	return out
}

// use is the name of the file's one helper of stem, which the file then defines.
func (r *reader) use(stem string) string {
	if _, ok := r.statics[stem]; !ok {
		r.statics[stem] = r.name(stem)
	}
	r.uses[stem] = true
	return r.statics[stem]
}

// dataValues writes each selected value of a data emit: its container, its open and its accessors, and the snapshot of its @reload values (CODEGEN.md §8a.12), then the source they need before them.
func (g *gen) dataValues() error {
	r := newReader(g)
	values := slices.DeleteFunc(slices.Clone(g.p.Values), func(v *ir.Value) bool { return g.e.Values != nil && !slices.Contains(g.e.Values, v.Name) })
	for _, v := range values {
		r.hand(&v.Type)
	}
	for _, v := range values {
		if err := r.value(v); err != nil {
			return fmt.Errorf(fmtWrap, err, v.Name)
		}
	}
	r.snapshot()
	if g.err != nil {
		return g.err
	}
	g.c.write(r.helpers())
	g.c.write(r.fns.String())
	g.c.write(r.defs.String())
	return nil
}

// partsOf are the types a named type's values hold: its fields', its cases', its branches' and its stored results'.
func partsOf(t ir.Type) []*ir.TypeRef {
	var out []*ir.TypeRef
	switch x := t.(type) {
	case *ir.Record:
		return classParts(x.Fields, x.Methods)
	case *ir.Variant:
		for _, c := range x.Cases {
			out = append(out, classParts(c.Fields, c.Methods)...)
		}
	case *ir.Dependent:
		for _, br := range x.Branches {
			out = append(out, &br.Type)
		}
	}
	return out
}

// classParts are the types a record's or a case's values hold: its fields' and its stored results', a finite method's cells as the list they are.
func classParts(fields []*ir.Field, fns []*ir.ExportFn) []*ir.TypeRef {
	var out []*ir.TypeRef
	for _, s := range writtenOf(fields, fns).order {
		if t := slotType(s); t.Kind != types.Never {
			out = append(out, t)
		}
	}
	return out
}

// cellsType is a finite method's cells as the list they are read as (BINARY.md §4.12).
func cellsType(fn *ir.ExportFn) *ir.TypeRef { return &ir.TypeRef{Kind: types.List, Elem: &fn.Result} }
