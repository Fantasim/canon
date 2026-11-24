package conform

import (
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// templateEdgeValues are CONFORMANCE.md §6.2.1's template row.
var templateEdgeValues = []float64{0.125, -0.125, 2.5, -2.5, 2.675, -2.675, 1e-6, -1e-6, 1e-7, -1e-7,
	1e21, -1e21, 1.5e21, -1.5e21, 999999999999999900000, -999999999999999900000}

// refOf is the IR form of a scalar type.
func refOf(t types.Basic) ir.TypeRef {
	return ir.TypeRef{Kind: t.K, Bits: t.Bits, Signed: t.Signed}
}

// templateOf is a body `"${x}"` interpolating parameter 0, of type t.
func templateOf(t types.Basic) ir.PExpr {
	return &ir.Template{T: refOf(types.StringType), Parts: []ir.TemplatePart{{Text: "x = ", X: &ir.ParamRef{T: refOf(t), Index: 0}}}}
}

// candidateFloats is parameter 0's Float candidates, of type t, for a body.
func candidateFloats(t types.Basic, body ir.PExpr) []float64 {
	s := &site{fn: &ir.ExportFn{Params: []*ir.Param{{Name: "x", Type: refOf(t)}}, Body: body}, sig: &types.FuncType{Params: []types.Type{t}}, structured: []bool{false}}
	s.edges = opEdges(body)
	var out []float64
	for _, v := range s.candidates(0, nil, nil) {
		out = append(out, v.(*value.Float).V)
	}
	return out
}

// CONFORMANCE.md §6.2.1, template row (DECISIONS 544 (D-OPEDGES)): a Float interpolated in a template gives every Float and Float32 parameter its tie and notation edges, rounded to binary32 for a Float32 one; an Int interpolated gives none.
func TestTemplateEdges(t *testing.T) {
	cases := []struct {
		name  string
		param types.Basic
		body  ir.PExpr
		want  bool
	}{
		{"a Float interpolated, Float parameter", types.FloatType, templateOf(types.FloatType), true},
		{"a Float interpolated, Float32 parameter", types.Float32Type, templateOf(types.FloatType), true},
		{"an Int interpolated", types.FloatType, templateOf(types.IntType), false},
	}
	for _, c := range cases {
		got := candidateFloats(c.param, c.body)
		for _, e := range templateEdgeValues {
			if c.param == types.Float32Type {
				e = float64(float32(e))
			}
			if has := slices.ContainsFunc(got, func(f float64) bool { return math.Float64bits(f) == math.Float64bits(e) }); has != c.want {
				t.Errorf("%s: candidate %v present %t, want %t", c.name, e, has, c.want)
			}
		}
	}
}

// CONFORMANCE.md §6.2.1, every row (DECISIONS 544): each row's values are given to the parameter kinds it names and to no other; a value is binary32 where a Float32 parameter takes it.
func TestEdgeRowsByKind(t *testing.T) {
	param := &ir.ParamRef{T: refOf(types.IntType)}
	f32 := refOf(types.Float32Type)
	bodies := map[string]ir.PExpr{
		"bits":    &ir.Call{T: refOf(types.IntType), Fn: ir.BuiltinShiftRight, Args: []ir.PExpr{param, param}},
		"toF":     &ir.Call{T: refOf(types.FloatType), Fn: ir.BuiltinFloat, Args: []ir.PExpr{param}},
		"f32":     &ir.Unary{T: f32, Op: ir.OpNeg, X: &ir.ParamRef{T: f32}},
		"pow":     &ir.Call{T: refOf(types.FloatType), Fn: ir.BuiltinPow, Args: []ir.PExpr{&ir.ParamRef{T: refOf(types.FloatType)}, param}},
		"sqrt":    &ir.Call{T: refOf(types.FloatType), Fn: ir.BuiltinSqrt, Args: []ir.PExpr{&ir.ParamRef{T: refOf(types.FloatType)}}},
		"tmpl":    templateOf(types.FloatType),
		"nothing": param,
	}
	want := map[string][classCount]int{
		"bits": {classInt: len(bitEdges)}, "toF": {classInt: len(toFloatEdges)}, "f32": {classFloat32: len(float32Edges)},
		"pow": {classInt: len(powEdges)}, "sqrt": {classFloat: len(sqrtEdges)},
		"tmpl": {classFloat: len(templateEdges), classFloat32: len(templateEdges)}, "nothing": {},
	}
	for _, name := range slices.Sorted(maps.Keys(bodies)) {
		e := opEdges(bodies[name])
		for c := range classCount {
			if len(e[c]) != want[name][c] {
				t.Errorf("%s: %d edges for parameter class %d, want %d", name, len(e[c]), c, want[name][c])
			}
		}
		for _, v := range e[classFloat32] {
			if f := v.(*value.Float).V; !isBinary32(f) && name != "tmpl" {
				t.Errorf("%s: Float32 edge %v is no binary32 value", name, f)
			}
		}
	}
}

// CONFORMANCE.md §6 (DECISIONS 530, 544; LK-CONFORM): a lookup's body adds no key, edge or fusion vector, even one the IR held; a translated fn's adds them.
func TestLookupSiteHasNoEdges(t *testing.T) {
	f := refOf(types.FloatType)
	product := &ir.Binary{T: f, Op: ir.OpMul, X: &ir.ParamRef{T: f, Index: 1}, Y: &ir.ParamRef{T: f, Index: 1}}
	sum := &ir.Binary{T: f, Op: ir.OpAdd, X: product, Y: &ir.ParamRef{T: f, Index: 2}}
	body := &ir.Call{T: refOf(types.IntType), Fn: ir.BuiltinBitAnd, Args: []ir.PExpr{&ir.ParamRef{T: refOf(types.IntType)}, &ir.Call{T: refOf(types.IntType), Fn: ir.BuiltinInt, Args: []ir.PExpr{sum}}}}
	lookup := &site{table: &ir.LookupTable{}}
	lookup.readBody(body)
	if len(lookup.edges[classInt]) != 0 || len(lookup.fusions) != 0 {
		t.Errorf("a lookup has %d integer edges and %d fusion shapes, want none", len(lookup.edges[classInt]), len(lookup.fusions))
	}
	translated := &site{}
	translated.readBody(body)
	if len(translated.edges[classInt]) != len(bitEdges) || len(translated.fusions) != 1 {
		t.Errorf("a translated fn has %d integer edges and %d fusion shapes, want %d and 1", len(translated.edges[classInt]), len(translated.fusions), len(bitEdges))
	}
}
