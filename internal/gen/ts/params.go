package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// structuredType reports a parameter's type read through its paths: a record, an optional record or a variant (CONFORMANCE.md §2.1, §2.3; DECISIONS 524 (D-STRUCTPARAM)).
func structuredType(t ir.TypeRef) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		return t.Elem.Kind == types.Record
	}
	return t.Kind == types.Record || t.Kind == types.Variant
}

// hasStructured reports a fn with a structured parameter, whose public function is apart from its pure one (CODEGEN.md §5.10).
func hasStructured(fn *ir.ExportFn) bool {
	for _, p := range fn.Params {
		if structuredType(p.Type) {
			return true
		}
	}
	return false
}

// publicFn is the public function: self first for a method, then the declared parameters, a structured one whole; it calls the pure function on the paths of self and of the structured parameters, a number fn taking a @ts(bigint) method's result as a number its pure function's entry checks (CODEGEN.md §3.3, §5.10; CONFORMANCE.md §4, DECISIONS 597).
func (g *gen) publicFn(p *pureFn) string {
	fn := p.site.fn
	var params []string
	if p.site.rec != nil || p.site.cs != nil {
		params = append(params, selfParam+keyValueSep+g.selfType(p.site))
	}
	args := make([]string, 0, len(p.inputs))
	for i, r := range fn.Reads {
		arg := g.readOf(p.site, r)
		if !p.inputs[i].big && g.readBig(p.site, r) {
			arg = g.toNumber(arg, p.inputs[i])
		}
		args = append(args, arg)
	}
	next := len(fn.Reads)
	for _, prm := range fn.Params {
		if structuredType(prm.Type) {
			params = append(params, g.bind(prm.Name)+keyValueSep+g.tsType(prm.Type, false))
			continue
		}
		params = append(params, g.paramText(p.inputs[next]))
		args = append(args, p.inputs[next].name)
		next++
	}
	call := fmt.Sprintf(callFormat, p.pure, strings.Join(args, listSep))
	return docComment("", fn.Doc) + fmt.Sprintf(functionFormat, p.public, strings.Join(params, listSep), g.pureTypeAs(fn.Result, fn.BigInt), fmt.Sprintf(returnFormat, indent, call))
}

// selfType is the type of a method's receiver.
func (g *gen) selfType(s fnSite) string {
	if s.rec != nil {
		return typeName(s.rec)
	}
	return caseName(g.variantOf[s.cs], s.cs)
}

// scope is where a read path stands: the fields and precomputed methods of a record or case, or a variant whose next step names a case.
type scope struct {
	fields  []*ir.Field
	methods []*ir.ExportFn
	variant *ir.Variant
}

// scopeOf is the scope a type opens, and whether it is optional: a record, an optional record or a variant.
func scopeOf(t ir.TypeRef) (sc scope, optional, ok bool) {
	if t.Kind == types.Optional && t.Elem != nil {
		t, optional = *t.Elem, true
	}
	switch n := t.Named.(type) {
	case *ir.Record:
		return scope{fields: n.Fields, methods: n.Methods}, optional, t.Kind == types.Record
	case *ir.Variant:
		return scope{variant: n}, optional, t.Kind == types.Variant
	}
	return scope{}, optional, false
}

// readOf is a read as the public function passes it: a path of self, or of the structured parameter the read is rooted at.
func (g *gen) readOf(s fnSite, r *ir.Read) string {
	root, sc, chained := selfParam, scope{fields: s.fieldsOf(), methods: s.methods()}, false
	if i, rooted := r.Root(); rooted {
		if i < 0 || i >= len(s.fn.Params) {
			g.failf(ErrMalformed, malformedRead, strings.Join(r.Path, dot), g.at)
			return tsUndefined
		}
		prm := s.fn.Params[i]
		var ok bool
		if sc, chained, ok = scopeOf(prm.Type); !ok {
			g.failf(ErrMalformed, malformedRead, strings.Join(r.Path, dot), g.at)
			return tsUndefined
		}
		root = g.bind(prm.Name)
	}
	return g.readExpr(walk{text: root, chained: chained}, sc, r)
}

// walk is a read path written so far: its text, whether the root or an optional step made the rest `?.`, whether a `?.` was written (the text may then be undefined), and the case tests the path passes (one per case step).
type walk struct {
	text    string
	chained bool
	undef   bool
	guards  []string
}

// readExpr is a path as the pure function takes it (a presence the path cannot reach, an optional step being none or a case not held, is false): `a.b`, `?.` after an optional step, `?? null` when a step made it optional, `.kind` for a variant, a case step a test of the kind, null otherwise, `!== null` for a presence (CONFORMANCE.md §2.3; DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM)).
func (g *gen) readExpr(w walk, sc scope, r *ir.Read) string {
	for i, seg := range r.Path {
		var ok bool
		if sc, ok = g.stepOf(&w, sc, seg, i < len(r.Path)-1); !ok {
			g.failf(ErrMalformed, malformedRead, strings.Join(r.Path, dot), g.at)
			return tsUndefined
		}
	}
	text := w.text
	switch {
	case r.Presence && w.undef:
		return w.guarded(fmt.Sprintf(absentNoneFormat, text), falseText)
	case r.Presence:
		return w.guarded(text+notNullOp, falseText)
	case sc.variant != nil && r.Type.Kind == types.Variant:
		text += g.access(w.chained) + kindProp
		w.undef = w.undef || w.chained
	}
	if w.undef {
		text += coalesceNull
	}
	return w.guarded(text, tsNull)
}

// guarded is value when every case step's test holds, else other: null for a value, false for a presence (a path off the case holds no record).
func (w walk) guarded(value, other string) string {
	if len(w.guards) == 0 {
		return value
	}
	return fmt.Sprintf(condFormat, strings.Join(w.guards, andSep), value, other)
}

// stepOf is one segment of a path: a case of the variant the walk stands at, a field, or a precomputed method; more is whether the path goes on, so an optional field is passed through `?.`.
func (g *gen) stepOf(w *walk, sc scope, seg string, more bool) (scope, bool) {
	if sc.variant != nil {
		c := caseNamed(sc.variant, seg)
		if c == nil {
			return sc, false
		}
		w.guards = append(w.guards, w.text+g.access(w.chained)+kindProp+strictEq+quote(c.Wire))
		w.undef = w.undef || w.chained
		return scope{fields: c.Fields, methods: c.Methods}, true
	}
	if f := fieldByName(sc.fields, seg); f != nil {
		w.text += g.access(w.chained) + fieldProp(f)
		w.undef = w.undef || w.chained
		w.chained = w.chained || f.Optional && more
		next, _, _ := scopeOf(f.Type)
		return next, true
	}
	if m := methodByName(sc.methods, seg); m != nil {
		w.text += g.access(w.chained) + fnProp(m)
		w.undef = w.undef || w.chained
		return scope{}, true
	}
	return sc, false
}

// access is the operator after a path that may have passed an optional record.
func (g *gen) access(chained bool) string {
	if chained {
		return optionalDot
	}
	return dot
}

// caseNamed is the case of a variant called name.
func caseNamed(v *ir.Variant, name string) *ir.Case {
	for _, c := range v.Cases {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// fieldsOf are the fields of a method's owner.
func (s fnSite) fieldsOf() []*ir.Field {
	switch {
	case s.rec != nil:
		return s.rec.Fields
	case s.cs != nil:
		return s.cs.Fields
	}
	return nil
}

// methods are the methods of a method's owner, which a path may read as a field.
func (s fnSite) methods() []*ir.ExportFn {
	switch {
	case s.rec != nil:
		return s.rec.Methods
	case s.cs != nil:
		return s.cs.Methods
	}
	return nil
}

func fieldByName(fields []*ir.Field, name string) *ir.Field {
	for _, f := range fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func methodByName(fns []*ir.ExportFn, name string) *ir.ExportFn {
	for _, fn := range fns {
		if fn.Name == name && fn.Kind == ir.FnPrecomputed {
			return fn
		}
	}
	return nil
}
