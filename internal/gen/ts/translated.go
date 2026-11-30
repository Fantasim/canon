package tsgen

import (
	"fmt"
	"math"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// pureFn is a translated fn as written: its names, and what the conformance file needs to call it (CONFORMANCE.md §2.3, §7).
type pureFn struct {
	site         fnSite
	public, pure string
	inputs       []input
}

// input is a parameter of the pure function: a path of self or of a structured parameter, then a declared parameter that is no structured one; an optional parameter is its element type with optional set; big holds its integers and Durations as bigints: a declared parameter of a fn with @ts(bigint), a read of a @ts(bigint) field or method by one (DECISIONS 540 (D-TSBIGFN), 595).
type input struct {
	canon, name string
	t           ir.TypeRef
	optional    bool
	big         bool
	param       *ir.Param
}

// translated writes a translated fn: the pure function, and for a method or a fn with a structured parameter the public function calling it (CODEGEN.md §5.10).
func (g *gen) translated(s fnSite) {
	fn := s.fn
	if fn.Err != nil || fn.Body == nil {
		g.failf(ErrMalformed, malformedFn, s.label)
		return
	}
	p := &pureFn{site: s}
	p.public, p.pure = g.pureNames(s)
	g.declare(p.public, s.label)
	if p.pure != p.public {
		g.declare(p.pure, s.label)
	}
	p.inputs = g.inputsOf(s)
	if len(fn.Vectors) > 0 { // the conformance file tests a fn exactly when it has vectors; one without is written all the same (DECISIONS 594)
		g.pures = append(g.pures, p)
	}
	if p.pure != p.public {
		g.add(g.publicFn(p))
	}
	g.add(g.pureDecl(p))
}

// pureNames are the public and the pure name of a fn: a package-level fn is both unless a structured parameter sets them apart; a method's pure form is `$` + the public name (CODEGEN.md §3.3, §5.10).
func (g *gen) pureNames(s fnSite) (public, pure string) {
	if s.rec == nil && s.cs == nil {
		name := fnName(s.fn)
		if hasStructured(s.fn) {
			return name, pureMark + name
		}
		return name, name
	}
	owner := ir.TSLowerCamel(g.ownerName(s))
	public = escape(ir.TSEffective(s.fn.TS, owner+ir.UpperCamel(s.fn.Name)))
	return public, pureMark + public
}

// ownerName is the Canon name of a method's owner: the record, or the variant and its case.
func (g *gen) ownerName(s fnSite) string {
	if s.rec != nil {
		return s.rec.Name
	}
	return g.variantOf[s.cs].Name + underscore + s.cs.Name
}

// inputsOf are the pure function's parameters: the paths the body reads of self and of each structured parameter, then the declared parameters that are no structured ones (CONFORMANCE.md §2.3); a number fn takes a @ts(bigint) method's result as a number (publicFn).
func (g *gen) inputsOf(s fnSite) []input {
	fn := s.fn
	var out []input
	for _, r := range fn.Reads {
		out = append(out, input{canon: r.Name, name: g.bind(r.Name), t: r.Type, optional: r.Optional, big: fn.BigInt && g.readBig(s, r)})
	}
	for _, p := range fn.Params {
		if structuredType(p.Type) {
			continue
		}
		in := input{canon: p.Name, name: g.bind(p.Name), t: p.Type, big: fn.BigInt, param: p}
		if p.Type.Kind == types.Optional && p.Type.Elem != nil {
			in.t, in.optional = *p.Type.Elem, true
		}
		out = append(out, in)
	}
	return out
}

// pureTypeAs is the type a pure function takes and returns (CONFORMANCE.md §2.3): numbers, or with big bigints for its integers and Durations (CODEGEN.md §5.10; DECISIONS 540 (D-TSBIGFN)), a variant read as its kind, a ref as its key, an optional as its element or null.
func (g *gen) pureTypeAs(t ir.TypeRef, big bool) string {
	switch t.Kind {
	case types.Variant:
		return g.kindType(t.Named)
	case types.Ref:
		return g.keyType(t, false)
	case types.Optional:
		return fmt.Sprintf(nullableFormat, g.pureTypeAs(g.elem(t), big))
	default:
		return g.posType(t, big)
	}
}

// paramText is `name: type`, `type | null` for an optional read or parameter.
func (g *gen) paramText(in input) string {
	typ := g.pureTypeAs(in.t, in.big)
	if in.optional {
		typ = fmt.Sprintf(nullableFormat, typ)
	}
	return in.name + keyValueSep + typ
}

// pureDecl is the pure function: entry checks, then the body with its exit checks.
func (g *gen) pureDecl(p *pureFn) string {
	fn := p.site.fn
	params := make([]string, len(p.inputs))
	var body strings.Builder
	for i, in := range p.inputs {
		params[i] = g.paramText(in)
		body.WriteString(g.entryChecks(in))
	}
	t := &tr{g: g, fn: fn, inputs: p.inputs, label: p.site.label}
	body.WriteString(t.block())
	doc := ""
	if p.pure == p.public {
		doc = docComment("", fn.Doc)
	}
	return doc + fmt.Sprintf(functionFormat, p.pure, strings.Join(params, listSep), g.pureTypeAs(fn.Result, fn.BigInt), body.String())
}

// widthCheck is canonCheckWidth for a sized integer or a Duration (TYPES.md §7.2), canonCheckWidthBig with big, or "".
func (g *gen) widthCheck(t ir.TypeRef, v string, big bool) string {
	var basic types.Basic
	switch {
	case t.Kind == types.Duration:
		basic = types.Basic{K: types.Duration}
	case t.Kind == types.Int && (t.Bits != int64Bits || !t.Signed):
		basic = types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}
	default:
		return ""
	}
	lo, hi, _ := basic.Limits()
	if big {
		return fmt.Sprintf(checkFormat, g.helper(canonCheckWidthBigName), v, bigText(lo), bigText(hi))
	}
	return fmt.Sprintf(checkFormat, g.helper(canonCheckWidthName), v, intText(lo), intText(hi))
}

// rangeCheck is canonCheckRange with inclusive bounds (`a..b` checks b − 1; a Float's, the double below b), canonCheckRangeBig for an integer or a Duration with big, or "".
func (g *gen) rangeCheck(t ir.TypeRef, b *types.Bound, v string, big bool) string {
	if b == nil || !b.HasLo && !b.HasHi {
		return ""
	}
	l, h := intBounds(b)
	switch {
	case t.Kind == types.Float:
		lo, hi := g.floatBounds(b, t.Bits == float32Bits)
		return fmt.Sprintf(checkFormat, g.helper(canonCheckRangeName), v, lo, hi)
	case big:
		return fmt.Sprintf(checkFormat, g.helper(canonCheckRangeBigName), v, bigText(l), bigText(h))
	}
	return fmt.Sprintf(checkFormat, g.helper(canonCheckRangeName), v, intText(l), intText(h))
}

// intBounds are the inclusive sides of an integer or Duration range, an open side the Int range's.
func intBounds(b *types.Bound) (lo, hi int64) {
	lo, hi = math.MinInt64, math.MaxInt64
	if b.HasLo {
		lo = b.Lo.I
	}
	if b.HasHi {
		hi = b.Hi.I
		if !b.HiIncluded {
			hi--
		}
	}
	return lo, hi
}

// floatBounds are the two sides of a Float range check; a side the range sets is judged at the slot's width (an exclusive one before the value below it is taken), an open one is the binary64 extreme.
func (g *gen) floatBounds(b *types.Bound, binary32 bool) (lo, hi string) {
	bits := float64Bits
	if binary32 {
		bits = float32Bits
	}
	lo, hi = g.exactFloat(-math.MaxFloat64, float64Bits), g.exactFloat(math.MaxFloat64, float64Bits)
	if b.HasLo {
		lo = g.exactFloat(b.Lo.F, bits)
	}
	if b.HasHi {
		hi = g.exactFloat(b.Hi.F, bits)
		if !b.HiIncluded {
			hi = g.exactFloat(below(b.Hi.F, binary32), bits)
		}
	}
	return lo, hi
}

// storeChecks wrap a value stored as t, in the evaluator's order: its sized type or Duration range (E3201), its range refinement r (E3204), with bigint bounds where big holds the value as a bigint; a Float32 is stored as it is, a Convert having rounded it (E3202) (CONFORMANCE.md §2.2, §4, DECISIONS 521, 540).
func (g *gen) storeChecks(t ir.TypeRef, r *types.Bound, v string, big bool) string {
	if w := g.widthCheck(t, v, big); w != "" {
		v = w
	}
	if c := g.rangeCheck(t, r, v, big); c != "" {
		v = c
	}
	return v
}

// below is the float of the width just under h: the largest value an exclusive bound admits.
func below(h float64, binary32 bool) float64 {
	if binary32 {
		return float64(math.Nextafter32(float32(h), float32(math.Inf(-1))))
	}
	return math.Nextafter(h, math.Inf(-1))
}
