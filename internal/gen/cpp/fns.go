package cppgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// pureType is the type a pure function takes (CONFORMANCE.md §2.3): a Float is a double, a Float32 a float (DECISIONS 534); a variant read is its kind.
func (g *gen) pureType(t ir.TypeRef) string {
	switch t.Kind {
	case types.Bool:
		return cppBool
	case types.Int, types.Duration:
		return cppInt64
	case types.Float:
		return floatType(t)
	case types.String:
		return cppStringView
	case types.Enum:
		return g.typeName(t.Named)
	case types.Variant:
		if v, ok := t.Named.(*ir.Variant); ok {
			return g.kindName(v)
		}
	case types.List, types.Optional:
		return g.composite(t)
	default:
	}
	// ir translates only the parameters, reads and results of CONFORMANCE.md §2.1 (E9006, E9004): unreachable.
	g.malformed(kindText(t.Kind), g.at)
	return cppInvalid
}

// composite is the pure type of a list, `const std::vector<T>&` with T the getter element type, or of an optional scalar, `std::optional<T>` (CONFORMANCE.md §2.3; DECISIONS 525, 526).
func (g *gen) composite(t ir.TypeRef) string {
	if t.Elem == nil {
		g.malformed(noElem, g.at)
		return cppInvalid
	}
	if t.Kind == types.List {
		return fmt.Sprintf(constRefFormat, fmt.Sprintf(vectorFormat, g.storage(*t.Elem)))
	}
	return fmt.Sprintf(optionalFormat, g.pureType(*t.Elem))
}

// pureResult is what a pure function returns: a String is built, a ref is its key (§2.1), a record is built by value, an optional holds its element's (CONFORMANCE.md §2.6).
func (g *gen) pureResult(t ir.TypeRef) string {
	switch t.Kind {
	case types.String:
		return cppString
	case types.Ref, types.Record:
		return g.storage(t)
	case types.Optional:
		if t.Elem == nil {
			g.malformed(noElem, g.at)
			return cppInvalid
		}
		return fmt.Sprintf(optionalFormat, g.pureResult(*t.Elem))
	default:
		return g.pureType(t)
	}
}

// localType is a temporary's or a let's type: a String owns its bytes.
func (t *tr) localType(ty ir.TypeRef) string { return t.g.pureResult(ty) }

// readType is a read's pure type: std::optional when its path goes through an optional, a bool for a presence read.
func (g *gen) readType(r *ir.Read) string {
	if r.Presence {
		return cppBool
	}
	if r.Optional {
		return fmt.Sprintf(optionalFormat, g.pureType(r.Type))
	}
	return g.pureType(r.Type)
}

// pureSignature is `R name(reads…, params…)`, the paths of self first (CONFORMANCE.md §2.3).
func (g *gen) pureSignature(name string, fn *ir.ExportFn) string {
	var params []string
	for _, r := range fn.Reads {
		params = append(params, g.readType(r)+space+g.fnParam(r.Name))
	}
	for _, p := range fn.Params {
		if !ir.Structured(p.Type) {
			params = append(params, g.pureType(p.Type)+space+g.fnParam(p.Name))
		}
	}
	return fmt.Sprintf(signatureFormat, g.pureResult(fn.Result), name, strings.Join(params, listSep))
}

// pureFn writes an inline pure function: entry checks, then the checked body (CONFORMANCE.md §2.3). A function with a loop first reads the error count, before its first check (DECISIONS 586).
func (g *gen) pureFn(name string, fn *ir.ExportFn) {
	if fn.Body == nil {
		g.fail(fmt.Errorf("%w: translated fn %s without a body", ErrMalformed, g.at))
		return
	}
	t, b := g.translateBody(fn)
	g.h.printf(pureOpenFormat, g.pureSignature(name, fn))
	if t.sig != "" {
		g.h.linef(1, signalsFormat, t.sig)
	}
	for i, r := range fn.Reads {
		if !anyNode(fn.Body, refersTo(i, true)) {
			g.h.linef(1, unusedFormat, g.fnParam(r.Name))
		}
	}
	for i, p := range fn.Params {
		if ir.Structured(p.Type) {
			continue // the pure function takes its reads (CONFORMANCE.md §2.3)
		}
		checks := g.paramChecks(p)
		for _, c := range checks {
			g.h.lineAt(1, c)
		}
		if len(checks) == 0 && !anyNode(fn.Body, refersTo(i, false)) {
			g.h.linef(1, unusedFormat, g.fnParam(p.Name)) // -Wunused-parameter under -Werror (CODEGEN.md §9)
		}
	}
	for _, l := range b.lines {
		g.h.lineAt(1, l)
	}
	g.h.line(closeBrace)
}

// refersTo matches a read of self (read) or a declared parameter at index i.
func refersTo(i int, read bool) func(ir.PExpr) bool {
	return func(n ir.PExpr) bool {
		switch x := n.(type) {
		case *ir.ReadRef:
			return read && x.Index == i
		case *ir.ParamRef:
			return !read && x.Index == i
		default:
			return false
		}
	}
}

// entryChecks are the checks of a value v of type t refined by bound, in order: a Float's or a Float32's
// finiteness (E4104), the sized type or Duration range (E3201), the range refinement (E3204).
func (g *gen) entryChecks(t ir.TypeRef, bound *types.Bound, v string) []string {
	var out []string
	switch {
	case f32(t):
		out = append(out, fmt.Sprintf(helperFormat, checkF32Arg, v))
	case t.Kind == types.Float:
		out = append(out, fmt.Sprintf(helperFormat, checkFloatArg, v))
	}
	if w := widthCheck(t, v); w != "" {
		out = append(out, w)
	}
	if r := g.rangeCheck(t, bound, v); r != "" {
		out = append(out, r)
	}
	return out
}

// inclusiveHi is the upper bound CheckFloatRange takes, a value of the slot's width: b's own, or for `..b` the largest value of the width below b, b judged a value of the width first (DECISIONS 535).
func (g *gen) inclusiveHi(b *types.Bound, bits int) float64 {
	if !g.exact(b.Hi.F, bits) || b.HiIncluded {
		return b.Hi.F
	}
	return ir.NextBelow(b.Hi.F, bits == float32Bits)
}

// exitChecks wraps a result: its sized type or Duration range, then its range refinement; a Float32 is binary32 already (a Convert rounded it, DECISIONS 534).
func (g *gen) exitChecks(t ir.TypeRef, bound *types.Bound, v string) string {
	if w := widthCheck(t, v); w != "" {
		v = w
	}
	if r := g.rangeCheck(t, bound, v); r != "" {
		v = r
	}
	return v
}

// widthCheck is CheckIntWidth for a sized integer or a Duration (TYPES.md §7.2), or "".
func widthCheck(t ir.TypeRef, v string) string {
	var basic types.Basic
	switch {
	case t.Kind == types.Duration:
		basic = types.Basic{K: types.Duration}
	case t.Kind == types.Int && (t.Bits != bits64 || !t.Signed):
		basic = types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}
	default:
		return ""
	}
	lo, hi, _ := basic.Limits()
	return fmt.Sprintf(helper3Format, checkIntWidth, v, intLit(lo), intLit(hi))
}

// rangeCheck is CheckIntRange or CheckFloatRange with inclusive bounds (for `a..b`, b − 1), or ""; a Float32's is compared in binary64 and narrowed back (DECISIONS 535).
func (g *gen) rangeCheck(t ir.TypeRef, b *types.Bound, v string) string {
	if b == nil || !b.HasLo && !b.HasHi {
		return ""
	}
	if t.Kind == types.Float {
		lo, hi := g.floatBounds(b, floatWidth(t))
		return atWidth(t, fmt.Sprintf(helper3Format, checkFloatRange, v, lo, hi))
	}
	lo, hi := intBounds(b)
	return fmt.Sprintf(helper3Format, checkIntRange, v, lo, hi)
}

// floatBounds are a float range's inclusive bounds as C++ double literals, each a value of the slot's width bits, the double limits for an open end.
func (g *gen) floatBounds(b *types.Bound, bits int) (lo, hi string) {
	lo, hi = floatMinText, floatMaxText
	if b.HasLo {
		lo = g.boundText(b.Lo.F, bits)
	}
	if b.HasHi {
		hi = g.boundText(g.inclusiveHi(b, bits), bits)
	}
	return lo, hi
}

// intBounds are an integer or Duration range's inclusive bounds (for `a..b`, b − 1), the int64 limits for an open end.
func intBounds(b *types.Bound) (lo, hi string) {
	lo, hi = intMinConst, intMaxConst
	if b.HasLo {
		lo = intLit(b.Lo.I)
	}
	if b.HasHi && b.HiIncluded {
		hi = intLit(b.Hi.I)
	} else if b.HasHi {
		hi = intLit(b.Hi.I - 1)
	}
	return lo, hi
}
