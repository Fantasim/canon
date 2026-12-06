package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// structExpr is the expression of a node of ADR-0027 §5: a Let in expression position, a record literal, an index, a length, an optional's node; any other is malformed.
func (t *tr) structExpr(n ir.PExpr) string {
	switch x := n.(type) {
	case *ir.Let:
		return t.letExpr(x)
	case *ir.RecordLit:
		return t.recordLit(x)
	case *ir.Index:
		return t.index(x)
	case *ir.Len:
		return t.length(x)
	case *ir.KeyRead:
		return fmt.Sprintf(callFormat, ir.KeyHelperName(x), t.keyText(x))
	}
	if text, ok := t.optionalNode(n); ok {
		return text
	}
	t.g.failf(ErrMalformed, malformedExpr, n, t.g.at)
	return tsUndefined
}

// optionalNode is the text of the optional nodes: none is `null`; a wrap is its value, TypeScript holding `T | null` where T is stored; an unwrap is `x!`, the narrowing the checker proved (CONFORMANCE.md §2.2; DECISIONS 525 (D-OPTPARAM)).
func (t *tr) optionalNode(n ir.PExpr) (string, bool) {
	switch x := n.(type) {
	case *ir.NoneLit:
		return tsNull, true
	case *ir.Wrap:
		return t.expr(x.X), true
	case *ir.Unwrap:
		return fmt.Sprintf(unwrapFormat, t.operand(x.X)), true
	case *ir.IsNone:
		return fmt.Sprintf(isNullFormat, t.operand(x.X)), true
	}
	return "", false
}

// paramInput is the pure function's input for the declared parameter i: a structured parameter has none, its reads being the inputs.
func (t *tr) paramInput(i int) string {
	if i < 0 || i >= len(t.fn.Params) {
		t.g.failf(ErrMalformed, malformedExpr, i, t.g.at)
		return tsUndefined
	}
	if in, ok := t.paramIn(i); ok {
		return in.name
	}
	t.g.failf(ErrMalformed, malformedExpr, t.fn.Params[i], t.g.at)
	return tsUndefined
}

// paramIn is the pure function's input for the declared parameter i; false for none.
func (t *tr) paramIn(i int) (input, bool) {
	if i < 0 || i >= len(t.fn.Params) {
		return input{}, false
	}
	for _, in := range t.inputs {
		if in.param == t.fn.Params[i] {
			return in, true
		}
	}
	return input{}, false
}

// letExpr is a Let in expression position: an immediately called arrow function binding the value once, `((opt1: T): R => body)(value)` (DECISIONS 525 (D-OPTPARAM)).
func (t *tr) letExpr(x *ir.Let) string {
	v := t.expr(x.Value)
	t.scopes = append(t.scopes, nil)
	defer func() { t.scopes = t.scopes[:len(t.scopes)-1] }()
	name := t.declareLet(x.Name, x.Value)
	return fmt.Sprintf(letIIFEFormat, name, t.typeOf(x.Value.Type()), t.typeOf(x.T), t.expr(x.Body), v)
}

// index is `canonAt(xs, i)`: element i, from the end when negative, E4002 outside the list (STDLIB.md §4.1; DECISIONS 526 (D-LISTPARAM)); the list as it is held, its element converted by exprAs.
func (t *tr) index(x *ir.Index) string {
	return fmt.Sprintf(atFormat, t.g.helper(canonAtName), t.node(x.X), t.indexText(x.I))
}

// length is `xs.length`, `BigInt(xs.length)` in a @ts(bigint) fn.
func (t *tr) length(x *ir.Len) string {
	if t.fn.BigInt {
		return fmt.Sprintf(bigLengthFormat, t.node(x.X))
	}
	return t.operand(x.X) + lengthProp
}

// recordLit is `canonFreeze<R>({ f: v, … })`: each written field computed then stored in the order written, then the fields it leaves out at their constant default or none (CONFORMANCE.md §2.6; DECISIONS 527 (D-RECRESULT)).
func (t *tr) recordLit(x *ir.RecordLit) string {
	rec, ok := x.T.Named.(*ir.Record)
	if !ok || x.T.Kind != types.Record {
		t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
		return tsUndefined
	}
	written := make([]bool, len(rec.Fields))
	props := make([]string, 0, len(rec.Fields))
	for _, f := range x.Fields {
		if f.Index < 0 || f.Index >= len(rec.Fields) || written[f.Index] {
			t.g.failf(ErrMalformed, malformedExpr, x, t.g.at)
			return tsUndefined
		}
		written[f.Index] = true
		fd := rec.Fields[f.Index]
		props = append(props, fmt.Sprintf(propInitFormat, property(fieldProp(fd)), t.fieldValue(fd, f.X, x.Copy)))
	}
	for i, fd := range rec.Fields {
		if !written[i] {
			props = append(props, fmt.Sprintf(propInitFormat, property(fieldProp(fd)), t.omitted(fd)))
		}
	}
	return fmt.Sprintf(freezeObjFormat, t.g.helper(canonFreezeName), t.g.named(rec), fmt.Sprintf(objectFormat, strings.Join(props, listSep)))
}

// omitted is a field the literal leaves out: its constant default, else none.
func (t *tr) omitted(f *ir.Field) string {
	switch {
	case f.Default != nil:
		return t.g.lit(f.Type, f.Default, f.BigInt)
	case f.Optional:
		return tsNull
	}
	t.g.failf(ErrMalformed, malformedNoValue, f.Name, t.g.at)
	return tsUndefined
}

// fieldValue is a written field's value stored at the field's type, held as the field holds it (a number unless the field is @ts(bigint): a @ts(bigint) fn's value leaves through canonNum before the field's own checks) and checked before the next field is computed; a copy checks nothing (the evaluator checks none) (CONFORMANCE.md §2.6, §4; DECISIONS 581, 597).
func (t *tr) fieldValue(f *ir.Field, n ir.PExpr, copied bool) string {
	if copied {
		return t.exprAs(n, f.BigInt)
	}
	typ := f.Type
	if f.Optional {
		typ = ir.TypeRef{Kind: types.Optional, Elem: &f.Type}
	}
	return t.storedAs(typ, f.Type.Range, n, f.BigInt)
}

// stored is n stored as type typ with range rng, as this fn holds its integers.
func (t *tr) stored(typ ir.TypeRef, rng *types.Bound, n ir.PExpr) string {
	return t.storedAs(typ, rng, n, t.fn.BigInt)
}

// storedAs is n held as big says and stored as type typ with range rng: its sized type or Duration range (E3201), then its range refinement (E3204), an optional only when it is present.
func (t *tr) storedAs(typ ir.TypeRef, rng *types.Bound, n ir.PExpr, big bool) string {
	if typ.Kind != types.Optional || typ.Elem == nil {
		return t.g.storeChecks(typ, rng, t.exprAs(n, big), big)
	}
	elem := *typ.Elem
	if rng == nil {
		rng = elem.Range
	}
	if t.g.storeChecks(elem, rng, valueVar, big) == valueVar {
		return t.exprAs(n, big)
	}
	switch x := n.(type) {
	case *ir.NoneLit:
		return tsNull
	case *ir.Wrap:
		return t.g.storeChecks(elem, rng, t.exprAs(x.X, big), big)
	}
	text := t.exprAs(n, big)
	if identifier.MatchString(text) {
		return fmt.Sprintf(nullOrFormat, text, t.g.storeChecks(elem, rng, text, big))
	}
	checks := fmt.Sprintf(nullOrFormat, valueVar, t.g.storeChecks(elem, rng, valueVar, big))
	return fmt.Sprintf(optIIFEFormat, valueVar, t.g.pureTypeAs(typ, big), checks, text)
}

// forList is `for (const x of xs) {`: the list evaluated once, in order, as it is held; a variable nothing reads is marked read, one over a number list in a @ts(bigint) fn converted where it is read (CONFORMANCE.md §2.5, §4; DECISIONS 526 (D-LISTPARAM), 597).
func (t *tr) forList(s *ir.ForList, b *strings.Builder, depth int) {
	if s.List == nil || s.List.Type().Kind != types.List || s.Body == nil {
		t.g.failf(ErrMalformed, malformedExpr, s, t.g.at)
		return
	}
	pad := strings.Repeat(indent, depth)
	t.temps++
	name := fmt.Sprintf(tempFormat, t.temps, tempIndex)
	list := t.node(s.List)
	t.scopes = append(t.scopes, nil)
	defer func() { t.scopes = t.scopes[:len(t.scopes)-1] }()
	if s.Var != "" {
		name = t.declare(s.Var)
		t.holdNumbers(t.fn.BigInt && !t.holdsBig(s.List))
	}
	loop := &loopCtx{label: t.loopLabel(s.Body)}
	t.loops = append(t.loops, loop)
	prefix := ""
	if loop.label != "" {
		prefix = loop.label + labelSep
	}
	fmt.Fprintf(b, forOfFormat, pad, prefix, name, list)
	var body strings.Builder
	t.stmtList(s.Body, &body, depth+1)
	if !mentions(body.String(), name) {
		fmt.Fprintf(b, voidFormat, pad+indent, name)
	}
	b.WriteString(body.String())
	t.loops = t.loops[:len(t.loops)-1]
	b.WriteString(pad + rbrace + newline)
}
