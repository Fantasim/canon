package gogen_test

import (
	"math"
	"strings"

	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// hexLowerSpec is FormatSpec.Hex of a lowercase `x` (GRAMMAR.md §2.6).
const hexLowerSpec byte = 'x'

// durMax is the largest Duration a public fn accepts, in milliseconds (CONFORMANCE.md §2.3).
const durMax = math.MaxInt64 / 1_000_000

// textSpecs are the format specs of each interpolation kind a text fn writes: none, then every part of STDLIB.md §9.5.
var (
	floatSpecs = []*ir.FormatSpec{
		nil, {Decimals: ir.NoDecimals, Plus: true}, {Decimals: 2}, {Decimals: 0}, {Decimals: ir.NoDecimals, Comma: true},
		{Decimals: ir.NoDecimals, Width: 12}, {Decimals: 1, Plus: true, Comma: true, Zero: true, Width: 14}, {Decimals: 20, Width: 8},
	}
	intSpecs = []*ir.FormatSpec{
		nil, {Decimals: ir.NoDecimals, Hex: true}, {Decimals: ir.NoDecimals, Hex: true, Upper: true, Zero: true, Width: 20}, {Decimals: 2},
		{Decimals: ir.NoDecimals, Plus: true, Comma: true}, {Decimals: 1, Comma: true, Width: 30}, {Decimals: ir.NoDecimals, Zero: true, Width: 22},
	}
	floatEdges = []float64{
		0, math.Copysign(0, -1), 1, -1, 0.5, -0.5, 0.30000000000000004, 0.125, -0.125, 2.5, -2.5, 1.005, 1e21, -1e21, 1e20, 1e-7, 1e-6, 123456789.125,
		5e-324, -5e-324, math.MaxFloat64, math.SmallestNonzeroFloat64 * 3, 1125899906842624.25, 0.001, -0.001, 999.995, 1234567.891,
	}
	f32Edges = []float64{
		0, 0.1, -0.1, 2097152.25, 1e-45, 3.4028235e38, 16777216, 0.3, 1.0 / 3, 123456.789, 7e-5,
	}
	intEdges = []int64{0, 1, -1, 255, -255, 1234567, -1234567, math.MaxInt64, math.MinInt64, 1000, -999}
	durEdges = []int64{0, 1, -1, 999, 1000, 61000, 3600000, 90061001, -90061001, 86400000, durMax, -durMax}
)

// textParts is x, once per spec, each after a `|`.
func textParts(x ir.PExpr, specs []*ir.FormatSpec) []ir.TemplatePart {
	parts := make([]ir.TemplatePart, len(specs))
	for i, s := range specs {
		parts[i] = ir.TemplatePart{Text: "|", X: x, Spec: s}
	}
	return parts
}

// evalText is the evaluator's text of v under s (STDLIB.md §9.1-§9.5): what a template writes.
func evalText(v value.Value, s *ir.FormatSpec) string {
	if s == nil {
		return v.CanonText()
	}
	spec := syntax.FormatSpec{Plus: s.Plus, Comma: s.Comma, Decimals: s.Decimals, Zero: s.Zero, Width: s.Width}
	if s.Hex {
		spec.Hex = hexLowerSpec
	}
	if s.Upper {
		spec.Hex = syntax.HexUpper
	}
	return std.Format(v, spec)
}

// textVec is the vector of a text fn: its result is the evaluator's text of v under each spec.
func textVec(v value.Value, specs []*ir.FormatSpec) vec {
	var b strings.Builder
	for _, s := range specs {
		b.WriteString("|" + evalText(v, s))
	}
	return ok(nil, str(b.String()), v)
}

// textFn is a translated fn writing its one parameter of type t under every spec.
func textFn(name string, t ir.TypeRef, specs []*ir.FormatSpec, vecs []vec) spec {
	return spec{
		name: name, params: params(t, "x"), result: strT,
		body: &ir.Template{T: strT, Parts: textParts(prm(0, t), specs)}, vecs: vecs,
	}
}

// textFns are CONFORMANCE.md §2.2's templates over Float, Float32, Duration and integers with every format spec, whose vectors are the evaluator's text (CONFORMANCE.md §3, template).
func (c *calc) textFns() []spec {
	var fv, gv, iv, dv []vec
	for _, x := range floatEdges {
		fv = append(fv, textVec(&value.Float{V: x, T: types.FloatType}, floatSpecs))
	}
	for _, x := range f32Edges {
		gv = append(gv, textVec(&value.Float{V: float64(float32(x)), T: types.Float32Type}, floatSpecs))
	}
	for _, x := range intEdges {
		iv = append(iv, textVec(num(x), intSpecs))
	}
	for _, x := range durEdges {
		dv = append(dv, ok(nil, str("|"+types.DurationText(x)), ms(x)))
	}
	return append(append(append(c.textNamed(), c.textLits()...), c.textBoolRefs()...), []spec{
		textFn("showFloat", fltT, floatSpecs, fv), textFn("showFloat32", f32T, floatSpecs, gv),
		textFn("showInt", intT, intSpecs, iv), textFn("showDuration", durT, floatSpecs[:1], dv),
	}...)
}

// textNamed are the templates whose parameter or fn is named rt, the runtime's own name, and a Float32 reached through `??` (CONFORMANCE.md §3, template; CODEGEN.md §2.8).
func (c *calc) textNamed() []spec {
	opt := ir.TypeRef{Kind: types.Optional, Elem: &f32T}
	hexed := &ir.FormatSpec{Decimals: ir.NoDecimals, Hex: true}
	coalesced := &ir.Coalesce{T: f32T, X: prm(0, opt), Y: lit(f32T, flt(float64(float32(0.1))))}
	f32v := func(x float64) value.Value { return &value.Float{V: float64(float32(x)), T: types.Float32Type} }
	return []spec{
		{
			name: "hexed", params: params(intT, "rt"), result: strT,
			body: &ir.Template{T: strT, Parts: []ir.TemplatePart{{X: prm(0, intT), Spec: hexed}}},
			vecs: []vec{ok(nil, str("-ff"), num(-255)), ok(nil, str("ff"), num(255))},
		},
		{
			name: "rt", params: params(fltT, "x"), result: strT,
			body: &ir.Template{T: strT, Parts: []ir.TemplatePart{{Text: "<", X: prm(0, fltT)}, {Text: ">"}}},
			vecs: []vec{ok(nil, str("<0.5>"), flt(0.5))},
		},
		{
			name: "orTenth", params: []*ir.Param{{Name: "x", Type: opt}}, result: strT,
			body: &ir.Template{T: strT, Parts: []ir.TemplatePart{{X: coalesced}, {Text: "|", X: coalesced, Spec: &ir.FormatSpec{Decimals: 12}}}},
			vecs: []vec{
				ok(nil, str(evalText(f32v(0.1), nil)+"|"+evalText(f32v(0.1), &ir.FormatSpec{Decimals: 12})), &value.None{}),
				ok(nil, str(evalText(f32v(0.3), nil)+"|"+evalText(f32v(0.3), &ir.FormatSpec{Decimals: 12})), f32v(0.3)),
			},
		},
	}
}

// f32Value is v rounded to binary32, as the evaluator holds a Float32.
func f32Value(v float64) *value.Float {
	return &value.Float{V: float64(float32(v)), T: types.Float32Type}
}

// textLits are templates whose parts are Float32 and Float literals (a folded `Float32(0.1)`): a literal part reaches the float64 helpers as its binary32 value, never as an untyped Go constant (STDLIB.md §9.5 step 1, DECISIONS 535).
func (c *calc) textLits() []spec {
	lits := func(name string, t ir.TypeRef, edges []float64, mk func(float64) *value.Float) spec {
		var parts []ir.TemplatePart
		var want strings.Builder
		for _, x := range edges {
			for _, sign := range []float64{1, -1} {
				for _, s := range floatSpecs {
					v := mk(sign * x)
					parts = append(parts, ir.TemplatePart{Text: "|", X: lit(t, v), Spec: s})
					want.WriteString("|" + evalText(v, s))
				}
			}
		}
		return spec{
			name: name, params: params(intT, "n"), result: strT,
			body: &ir.Template{T: strT, Parts: parts}, vecs: []vec{ok(nil, str(want.String()), num(0))},
		}
	}
	return []spec{
		lits("lit32", f32T, f32Edges, f32Value),
		lits("litFloat", fltT, floatEdges[2:], func(x float64) *value.Float { return &value.Float{V: x, T: types.FloatType} }),
	}
}

// textBoolRefs are templates over a Bool and over refs into a table, one of them coded: the evaluator's text is `true`/`false` and the ref's key, never its code (CONFORMANCE.md §2.2, STDLIB.md §9.1, DECISIONS 646).
func (c *calc) textBoolRefs() []spec {
	part := func(t ir.TypeRef) *ir.Template {
		return &ir.Template{T: strT, Parts: []ir.TemplatePart{{Text: "<", X: prm(0, t)}, {Text: ">"}}}
	}
	ref := func(k string) value.Value { return &value.Ref{Key: value.Key{S: k}} }
	return []spec{
		{
			name: "showBool", params: params(boolT, "b"), result: strT, body: part(boolT),
			vecs: []vec{ok(nil, str("<"+yes(false).CanonText()+">"), yes(false)), ok(nil, str("<"+yes(true).CanonText()+">"), yes(true))},
		},
		{
			name: "showSize", params: params(c.sizeRef, "r"), result: strT, body: part(c.sizeRef),
			vecs: []vec{ok(nil, str("<small>"), ref("small")), ok(nil, str("<large>"), ref("large"))},
		},
		{
			name: "showTier", params: params(c.tierRef, "r"), result: strT, body: part(c.tierRef),
			vecs: []vec{ok(nil, str("<bronze>"), ref("bronze")), ok(nil, str("<gold>"), ref("gold"))},
		},
	}
}
