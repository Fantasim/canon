package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// structured reports a structured parameter's type: a record, an optional record or a variant, which the pure function takes as its reads (CONFORMANCE.md §2.1, §2.3; DECISIONS 524 (D-STRUCTPARAM)).
func structured(t ir.TypeRef) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		return t.Elem.Kind == types.Record
	}
	return t.Kind == types.Record || t.Kind == types.Variant
}

// paramChecks are one declared parameter's entry checks as statements, in order (CONFORMANCE.md §2.3): a scalar's assignments, an optional's only when present, a list's elements and then its element count.
func (g *gen) paramChecks(p *ir.Param) []string {
	name := g.fnParam(p.Name)
	switch {
	case p.Type.Kind == types.Optional && p.Type.Elem != nil:
		return g.presentChecks(*p.Type.Elem, name)
	case p.Type.Kind == types.List && p.Type.Elem != nil:
		return g.listChecks(p, name)
	}
	var out []string
	for _, c := range g.entryChecks(p.Type, p.Range, name) {
		out = append(out, fmt.Sprintf(assignFormat, name, c))
	}
	return out
}

// presentChecks check an optional parameter's value only when it is present (DECISIONS 525 (D-OPTPARAM)).
func (g *gen) presentChecks(elem ir.TypeRef, name string) []string {
	v := derefStar + name
	checks := g.entryChecks(elem, elem.Range, v)
	if len(checks) == 0 {
		return nil
	}
	out := []string{fmt.Sprintf(ifOpenFormat, name)}
	for _, c := range checks {
		out = append(out, indentUnit+fmt.Sprintf(assignFormat, v, c))
	}
	return append(out, closeBrace)
}

// listChecks check a list parameter on entry (DECISIONS 526 (D-LISTPARAM)): every Float element finite, then each element's sized type, where its C++ element type does not already hold it (a UInt64 past int64, a Duration's range), then its range refinement, then the element count refinement.
func (g *gen) listChecks(p *ir.Param, name string) []string {
	elem := *p.Type.Elem
	e := widened(elem, elemLoopVar)
	var finite, each []string
	if elem.Kind == types.Float {
		finite = g.entryChecks(elem, nil, e)
	}
	if w := widthCheck(elem, e); w != "" && (elem.Kind == types.Duration || !elem.Signed && elem.Bits == bits64) {
		each = append(each, w)
	}
	if r := g.rangeCheck(elem, elem.Range, e); r != "" {
		each = append(each, r)
	}
	out := append(elemLoop(name, finite), elemLoop(name, each)...)
	bound := p.Range
	if bound == nil {
		bound = p.Type.Range
	}
	if r := g.rangeCheck(ir.TypeRef{Kind: types.Int, Bits: bits64, Signed: true}, bound, fmt.Sprintf(sizeFormat, name)); r != "" {
		out = append(out, fmt.Sprintf(unusedFormat, r))
	}
	return out
}

// elemLoop is a loop over list's elements signalling each check, or nothing without a check.
func elemLoop(list string, checks []string) []string {
	if len(checks) == 0 {
		return nil
	}
	out := []string{fmt.Sprintf(forEachFormat, elemLoopVar, list)}
	for _, c := range checks {
		out = append(out, indentUnit+fmt.Sprintf(unusedFormat, c))
	}
	return append(out, closeBrace)
}
