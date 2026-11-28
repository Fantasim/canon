package cppgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// walk follows a read's path from its root through getters (CODEGEN.md §5.4, §5.5): each step that may be absent (an optional field, a case) is bound to a local and tested before the next, as an optional read of self is (CONFORMANCE.md §2.3; DECISIONS 524 (D-STRUCTPARAM)).
type walk struct {
	g       *gen
	fn      *ir.ExportFn
	cur     string
	arrow   bool // cur is a pointer or a tested std::optional: members follow ->
	pending bool // cur may be absent and is not tested yet
	self    bool // the next step is a member of self, written directly
	fields  []*ir.Field
	fns     []*ir.ExportFn
	variant *ir.Variant
	leaf    ir.TypeRef
	lines   []string
	none    string // the statement returning when a step is absent
	bound   string // the expression the last local holds, while that local is untested
	n       int
}

// paramRead is the pure argument of a path of a structured parameter, read through its public getters.
func (g *gen) paramRead(fn *ir.ExportFn, r *ir.Read) string {
	i, _ := r.Root()
	if i < 0 || i >= len(fn.Params) || !structured(fn.Params[i].Type) {
		g.fail(fmt.Errorf("%w: read %s of no structured parameter at %s", ErrMalformed, r.Name, g.at))
		return cppInvalid
	}
	p := fn.Params[i]
	w := &walk{g: g, fn: fn, cur: g.fnParam(p.Name), leaf: p.Type}
	if p.Type.Kind == types.Optional {
		w.leaf, w.pending = *p.Type.Elem, true
	}
	w.shape(w.leaf)
	return w.read(r)
}

// selfPresence is the presence of an optional record path of self, through its member then its getters (DECISIONS 525 (D-OPTPARAM)).
func (g *gen) selfPresence(fields []*ir.Field, r *ir.Read) string {
	w := &walk{g: g, fields: fields, self: true}
	return w.read(r)
}

// read walks r's path and returns its value, a lambda when a step may be absent.
func (w *walk) read(r *ir.Read) string {
	w.none = noneReturnFormat
	if r.Presence {
		w.none = "if (!%s) return false;"
	}
	for _, seg := range r.Path {
		w.step(seg)
	}
	var value string
	switch {
	case r.Presence && w.pending && w.bound != "":
		w.lines = w.lines[:len(w.lines)-1] // the last step's own value is the presence: no local
		value = fmt.Sprintf(staticCastFormat, cppBool, w.bound)
	case r.Presence && w.pending:
		value = fmt.Sprintf(staticCastFormat, cppBool, w.cur)
	case r.Presence:
		w.g.fail(fmt.Errorf("%w: presence read %s of a path that is never absent at %s", ErrMalformed, r.Name, w.g.at))
		return cppInvalid
	case w.pending:
		w.test()
		value = readToPure(w.leaf, fmt.Sprintf(derefFormat, w.cur))
	default:
		value = readToPure(w.leaf, w.cur)
	}
	if !r.Presence && r.Optional != (len(w.lines) > 0) {
		w.g.fail(fmt.Errorf("%w: read %s and its optional steps disagree at %s", ErrMalformed, r.Name, w.g.at))
	}
	if len(w.lines) == 0 {
		return value
	}
	return fmt.Sprintf(lambdaFormat, w.g.readType(r), strings.Join(w.lines, space), value)
}

// test returns from the read when the current value is absent; its members then follow ->.
func (w *walk) test() {
	w.lines = append(w.lines, fmt.Sprintf(w.none, w.cur))
	w.pending, w.arrow, w.bound = false, true, ""
}

// step goes one segment further: a field, a case of the variant reached, or a precomputed method.
func (w *walk) step(seg string) {
	if w.pending {
		w.test()
	}
	sep := memberAccess
	if w.arrow {
		sep = arrow
	}
	if w.variant != nil {
		w.caseStep(seg, sep)
		return
	}
	if f := fieldNamed(w.fields, seg); f != nil {
		w.fieldStep(f, sep)
		return
	}
	i := slices.IndexFunc(w.fns, func(fn *ir.ExportFn) bool { return fn.Name == seg && fn.Kind == ir.FnPrecomputed })
	if i < 0 {
		w.g.malformed(unknownReads, seg)
		w.cur, w.fields, w.fns = cppInvalid, nil, nil
		return
	}
	getter, _ := w.g.pl.StoredGetter(w.fns[i])
	t, optional := resultType(w.fns[i].Result)
	w.reach(w.cur+sep+getter+callSuffix, t, optional)
}

// fieldStep reads a field: self's member, else its getter.
func (w *walk) fieldStep(f *ir.Field, sep string) {
	expr := w.cur + sep + w.g.getterName(f) + callSuffix
	if w.self {
		m, err := w.g.member(f.Name)
		w.g.fail(err)
		expr, w.self = m, false
	}
	w.reach(expr, f.Type, f.Optional)
}

// caseStep reads the case seg of the variant reached through its As<Case>, absent unless the case holds.
func (w *walk) caseStep(seg, sep string) {
	i := slices.IndexFunc(w.variant.Cases, func(c *ir.Case) bool { return c != nil && c.Name == seg })
	if i < 0 || len(w.variant.Cases[i].Fields) == 0 {
		w.g.malformed(unknownReads, seg)
		w.cur, w.variant = cppInvalid, nil
		return
	}
	c := w.variant.Cases[i]
	w.bind(w.cur + sep + w.g.pl.AsName(c) + callSuffix)
	w.variant, w.fields, w.fns, w.leaf = nil, c.Fields, c.Methods, ir.TypeRef{}
}

// reach makes expr, of type t, the current value: bound to a local when it may be absent.
func (w *walk) reach(expr string, t ir.TypeRef, optional bool) {
	if optional {
		w.bind(expr)
	} else {
		w.cur, w.arrow = expr, false
	}
	w.leaf = t
	w.shape(t)
}

// bind holds a value that may be absent in a fresh local, not yet tested.
func (w *walk) bind(expr string) {
	name := w.freeStep()
	w.lines = append(w.lines, fmt.Sprintf(stepFormat, name, expr))
	w.cur, w.pending, w.arrow, w.bound = name, true, false, expr
}

// shape is what the next step can read of a value of type t.
func (w *walk) shape(t ir.TypeRef) {
	w.fields, w.fns, w.variant = nil, nil, nil
	switch x := t.Named.(type) {
	case *ir.Record:
		w.fields, w.fns = x.Fields, x.Methods
	case *ir.Variant:
		w.variant = x
	}
}

// freeStep is s0, s1, …, skipping the function's parameter names, which the lambda would hide.
func (w *walk) freeStep() string {
	for {
		name := fmt.Sprintf(stepVarFormat, w.n)
		w.n++
		if w.fn == nil || !slices.ContainsFunc(w.fn.Params, func(p *ir.Param) bool { return w.g.fnParam(p.Name) == name }) {
			return name
		}
	}
}

// recordResult reports a translated fn returning a record or an optional one: its pure function needs the classes and the hooks (CODEGEN.md §2.7).
func recordResult(fn *ir.ExportFn) bool {
	t, _ := resultType(fn.Result)
	return t.Kind == types.Record
}

// namesClass reports a translated method or fn whose public signature names a record, a variant or a ref: it is defined after the classes and the hooks (CODEGEN.md §2.7).
func namesClass(fn *ir.ExportFn) bool {
	t, _ := resultType(fn.Result)
	if t.Kind == types.Record || t.Kind == types.Variant || t.Kind == types.Ref {
		return true
	}
	return slices.ContainsFunc(fn.Params, func(p *ir.Param) bool { return structured(p.Type) || p.Type.Kind == types.Ref })
}
