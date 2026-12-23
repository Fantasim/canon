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

// reader is a data emit's binary reader being written (CODEGEN.md §8a.12): the file-scope names taken, the texts and refusals its functions name, the literals they compare, its static functions, each after those it calls, the stack each class's checks take (data_stack.go), and the values' own definitions.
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
	fns, defs writer
}

// fnKey is a static function's identity: what it does, the class or type it reads, the value whose keys its refs find ("" for none), and what else tells two apart: the slot whose first byte it gives back, a path.
type fnKey struct {
	word       string
	of         any
	self, also string
}

// newReader is the reader of g's data emit, every word its header and source hold so far taken, and every name another plan holds.
func newReader(g *gen) *reader {
	r := &reader{g: g, taken: map[string]bool{}, statics: map[string]string{}, uses: map[string]bool{}, textAt: map[string]int{}, made: map[fnKey]string{}, frames: map[string]int{}}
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

// dataValues writes each selected value of a data emit: its container, its open and its accessors (CODEGEN.md §8a.12), then the source they need before them.
func (g *gen) dataValues() error {
	r := newReader(g)
	for _, v := range g.p.Values {
		if g.e.Values != nil && !slices.Contains(g.e.Values, v.Name) {
			continue
		}
		if err := r.value(v); err != nil {
			return fmt.Errorf(fmtWrap, err, v.Name)
		}
	}
	if g.err != nil {
		return g.err
	}
	g.c.write(r.helpers())
	g.c.write(r.fns.String())
	g.c.write(r.defs.String())
	return nil
}

// unbuilt is what a value holds that this generator does not write yet, nil for a value it writes: an @reload value, and any row that holds a collection, a finite method's cells or a recursive class (ADR-0031 §9, GEN-C-BINCOLL, GEN-C-BINSNAP).
func (r *reader) unbuilt(v *ir.Value) error {
	if v.Reload {
		return ErrDataReload
	}
	t := &v.Type
	if ir.IsContainer(v) {
		t = v.Type.Elem
	}
	return r.unbuiltType(t, map[ir.Type]bool{})
}

// unbuiltType is unbuilt for a type a row holds, the classes met so far left out.
func (r *reader) unbuiltType(t *ir.TypeRef, met map[ir.Type]bool) error {
	if err, ok := unbuiltKinds[t.Kind]; ok {
		return fmt.Errorf(fmtKindOf, err, t.Kind)
	}
	if t.Kind == types.LitUnion {
		return r.unbuiltType(t.Elem, met)
	}
	if t.Named == nil || met[t.Named] {
		return nil
	}
	met[t.Named] = true
	if c := classOf(t); c != nil && (&walker{g: r.g}).recursive(c) {
		return ErrDataRecursive
	}
	for _, part := range partsOf(t.Named) {
		if err := r.unbuiltType(part, met); err != nil {
			return err
		}
	}
	for _, fn := range methodsOf(t.Named) {
		if fn.Kind != ir.FnTranslated && len(fn.Params) > 0 {
			return ErrDataCells
		}
	}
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

// classParts are the types a record's or a case's values hold: its fields' and its stored results', a finite method's cells aside.
func classParts(fields []*ir.Field, fns []*ir.ExportFn) []*ir.TypeRef {
	var out []*ir.TypeRef
	for _, f := range fields {
		if f.Input == nil && f.Type.Kind != types.Never {
			out = append(out, &f.Type)
		}
	}
	for _, fn := range fns {
		if t := bare(&fn.Result); fn.Kind != ir.FnTranslated && t.Kind != types.Never && len(fn.Params) == 0 {
			out = append(out, t)
		}
	}
	return out
}

// methodsOf are the methods of a record or of a variant's cases.
func methodsOf(t ir.Type) []*ir.ExportFn {
	var all []*ir.ExportFn
	switch x := t.(type) {
	case *ir.Record:
		all = x.Methods
	case *ir.Variant:
		for _, c := range x.Cases {
			all = append(all, c.Methods...)
		}
	}
	return all
}
