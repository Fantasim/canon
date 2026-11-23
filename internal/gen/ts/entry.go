package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// entryChecks are one input's checks on entry, in CONFORMANCE.md §2.3's order: representability (E8303 for an integer, E4104 for a Float), the sized type or Duration range (E3201), the range refinement (E3204); an optional input only when present (DECISIONS 525 (D-OPTPARAM)), a list's elements one by one (DECISIONS 526 (D-LISTPARAM)).
func (g *gen) entryChecks(in input) string {
	if in.t.Kind == types.List {
		return g.listEntry(in)
	}
	var out strings.Builder
	set := func(call string) {
		out.WriteString(indent + in.name + assignSep + g.present(in, call) + semicolon + newline)
	}
	if helper := g.representable(in.t); helper != "" {
		set(fmt.Sprintf(callFormat, helper, in.name))
	}
	if in.param == nil {
		return out.String()
	}
	if w := g.widthCheck(in.t, in.name); w != "" {
		set(w)
	}
	if r := g.rangeCheck(in.t, g.rangeOf(in), in.name); r != "" {
		set(r)
	}
	return out.String()
}

// rangeOf is the range refinement of a declared parameter: its own, else its element's when it is optional.
func (g *gen) rangeOf(in input) *types.Bound {
	if in.param.Range != nil {
		return in.param.Range
	}
	return in.t.Range
}

// representable is the helper that checks a value of type t is a number TypeScript holds: canonInt for an Int or a Duration, canonF for a Float, canonFround for a Float32 (a host passes any number, so it is rounded to binary32 on entry, E4104 when not finite, DECISIONS 588); "" for any other type.
func (g *gen) representable(t ir.TypeRef) string {
	switch t.Kind {
	case types.Int, types.Duration:
		return g.helper(canonIntName)
	case types.Float:
		if t.Bits == float32Bits {
			return g.helper(canonFroundName)
		}
		return g.helper(canonFName)
	default:
		return ""
	}
}

// present is check applied to an input that may be null: only when it is present.
func (g *gen) present(in input, check string) string {
	if in.optional {
		return fmt.Sprintf(nullOrFormat, in.name, check)
	}
	return check
}

// listEntry checks a list on entry: every element is representable first (E8303, E4104), then, for a declared parameter, each element in order is stored at its type (E3201, E3204), then the element count is checked (E3204) (DECISIONS 526 (D-LISTPARAM)).
func (g *gen) listEntry(in input) string {
	var out strings.Builder
	elem := g.elem(in.t)
	if helper := g.representable(elem); helper != "" {
		fmt.Fprintf(&out, assignFormat, indent, in.name, fmt.Sprintf(mapFormat, in.name, helper))
	}
	if in.param == nil {
		return out.String()
	}
	if checks := g.storeChecks(elem, elem.Range, elemVar); checks != elemVar {
		fmt.Fprintf(&out, mapStmtFormat, indent, in.name, in.name, elemVar, checks)
	}
	if r := g.rangeCheck(in.t, g.rangeOf(in), in.name+lengthProp); r != "" {
		fmt.Fprintf(&out, statementFormat, indent, r)
	}
	return out.String()
}
