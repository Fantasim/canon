package conform

import (
	"cmp"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// paramClass is the kind of parameter an operation edge goes to (CONFORMANCE.md §6.2.1).
type paramClass uint8

// edgeSet is the candidates a body's operations add, by parameter class (CONFORMANCE.md §6.2.1).
type edgeSet [classCount][]value.Value

// edgeRow is one row of CONFORMANCE.md §6.2.1: the operation it finds, the parameters it adds to and its values.
type edgeRow struct {
	holds   func(ir.PExpr) bool
	classes []paramClass
	values  []value.Value
}

// edgeRows are CONFORMANCE.md §6.2.1's rows, in its order (DECISIONS 544 (D-OPEDGES)).
var edgeRows = [...]edgeRow{
	{holds: isBitCall, classes: []paramClass{classInt}, values: intEdges(bitEdges[:])},
	{holds: isIntToFloat, classes: []paramClass{classInt}, values: intEdges(toFloatEdges[:])},
	{holds: isFloat32Arith, classes: []paramClass{classFloat32}, values: floatEdges(types.Float32Type, float32Edges[:])},
	{holds: isPowInt, classes: []paramClass{classInt}, values: intEdges(powEdges[:])},
	{holds: isSqrt, classes: []paramClass{classFloat}, values: floatEdges(types.FloatType, sqrtEdges[:])},
	{holds: isFloatTemplate, classes: []paramClass{classFloat, classFloat32}, values: floatEdges(types.FloatType, templateEdges[:])},
}

// readBody sets what s's body adds: the keys it reads by, its operation edges and its fusion shapes; a lookup's adds none, its vectors reading its table (CONFORMANCE.md §6, §6.2, §6.2.1, §6.3.1; DECISIONS 530, 531).
func (s *site) readBody(body ir.PExpr) {
	if s.table != nil {
		return
	}
	s.keys, s.edges, s.fusions = readKeys(body), opEdges(body), fusionShapes(body)
}

// opEdges is the candidates of every row of CONFORMANCE.md §6.2.1 whose operation body holds, by parameter class.
func opEdges(body ir.PExpr) edgeSet {
	var held [len(edgeRows)]bool
	eachNode(body, func(n ir.PExpr) {
		for i, r := range edgeRows {
			held[i] = held[i] || r.holds(n)
		}
	})
	var out edgeSet
	for i, r := range edgeRows {
		for _, c := range r.classes {
			if held[i] {
				out[c] = append(out[c], r.values...)
			}
		}
	}
	return out
}

// eachNode calls f once on each node of body, in evaluation order.
func eachNode(body ir.PExpr, f func(ir.PExpr)) {
	seen := map[ir.PExpr]bool{}
	ir.Inspect(body, func(n ir.PExpr) bool {
		if seen[n] {
			return false
		}
		seen[n] = true
		f(n)
		return true
	})
}

// classOf is the class of a parameter of type t: an optional or a list has none (CONFORMANCE.md §6.2.1 "every integer parameter").
func classOf(t types.Type) paramClass {
	b, ok := t.Base().(types.Basic)
	switch {
	case !ok:
	case b.K == types.Int:
		return classInt
	case b.K == types.Float && b.Bits == types.Float32Type.Bits:
		return classFloat32
	case b.K == types.Float:
		return classFloat
	}
	return classNone
}

// intEdges is ns as Int values.
func intEdges(ns []int64) []value.Value {
	out := make([]value.Value, len(ns))
	for i, n := range ns {
		out[i] = &value.Int{V: n, T: types.IntType}
	}
	return out
}

// floatEdges is fs as values of the float type t.
func floatEdges(t types.Basic, fs []float64) []value.Value {
	out := make([]value.Value, len(fs))
	for i, f := range fs {
		out[i] = &value.Float{V: f, T: t}
	}
	return out
}

// isBitCall reports a call of a bit builtin.
func isBitCall(n ir.PExpr) bool {
	c, ok := n.(*ir.Call)
	return ok && slices.Contains(bitBuiltins[:], c.Fn)
}

// isIntToFloat reports `Float(i)` or `Float32(i)` on an integer.
func isIntToFloat(n ir.PExpr) bool {
	c, ok := n.(*ir.Call)
	return ok && (c.Fn == ir.BuiltinFloat || c.Fn == ir.BuiltinFloat32) && len(c.Args) == 1 && c.Args[0].Type().Kind == types.Int
}

// isFloat32Arith reports `+ - * /` or unary `-` on Float32 (CONFORMANCE.md §2.2).
func isFloat32Arith(n ir.PExpr) bool {
	switch x := n.(type) {
	case *ir.Binary:
		return isNarrowRef(x.T) && slices.Contains(arithOps[:], x.Op)
	case *ir.Unary:
		return isNarrowRef(x.T) && slices.Contains(arithOps[:], x.Op)
	}
	return false
}

// isPowInt reports `pow` with an Int exponent, its last argument.
func isPowInt(n ir.PExpr) bool {
	c, ok := n.(*ir.Call)
	return ok && c.Fn == ir.BuiltinPow && len(c.Args) > 1 && c.Args[len(c.Args)-1].Type().Kind == types.Int
}

// isSqrt reports a call of `sqrt`.
func isSqrt(n ir.PExpr) bool {
	c, ok := n.(*ir.Call)
	return ok && c.Fn == ir.BuiltinSqrt
}

// isFloatTemplate reports a template interpolating a Float, binary64.
func isFloatTemplate(n ir.PExpr) bool {
	t, ok := n.(*ir.Template)
	return ok && slices.ContainsFunc(t.Parts, func(p ir.TemplatePart) bool {
		return p.X != nil && p.X.Type().Kind == types.Float && !isNarrowRef(p.X.Type())
	})
}

// isNarrowRef reports the IR type Float32.
func isNarrowRef(t ir.TypeRef) bool {
	return t.Kind == types.Float && t.Bits == types.Float32Type.Bits
}

// fusePair is the fusion vector's s and t at one width (CONFORMANCE.md §6.3.1).
type fusePair struct {
	s, t float64
}

// fusionShape is x*y ± z over declared parameters x, y and z, at one width: sub for −, narrow for Float32 (CONFORMANCE.md §6.3.1).
type fusionShape struct {
	x, y, z     int
	sub, narrow bool
}

// fusionShapes is each x*y+z, z+x*y, x*y−z or z−x*y of body on Float or Float32 declared parameters, in body order; one whose z is x or y has no vector.
func fusionShapes(body ir.PExpr) []fusionShape {
	var out []fusionShape
	eachNode(body, func(n ir.PExpr) {
		if f, ok := shapeOf(n); ok {
			out = append(out, f)
		}
	})
	return out
}

// shapeOf is n as a fusion shape, false when it is none.
func shapeOf(n ir.PExpr) (fusionShape, bool) {
	b, ok := n.(*ir.Binary)
	if !ok || b.T.Kind != types.Float || b.Op != ir.OpAdd && b.Op != ir.OpSub {
		return fusionShape{}, false
	}
	f := fusionShape{sub: b.Op == ir.OpSub, narrow: isNarrowRef(b.T)}
	var xOK, zOK bool
	if f.x, f.y, xOK = paramProduct(b.X); xOK {
		f.z, zOK = paramIndex(b.Y)
	} else if f.x, f.y, xOK = paramProduct(b.Y); xOK {
		f.z, zOK = paramIndex(b.X)
	}
	return f, xOK && zOK && f.z != f.x && f.z != f.y
}

// paramProduct is the parameters of a product of two declared parameters.
func paramProduct(n ir.PExpr) (int, int, bool) {
	b, ok := n.(*ir.Binary)
	if !ok || b.Op != ir.OpMul {
		return 0, 0, false
	}
	x, xOK := paramIndex(b.X)
	y, yOK := paramIndex(b.Y)
	return x, y, xOK && yOK
}

// paramIndex is the declared parameter n reads.
func paramIndex(n ir.PExpr) (int, bool) {
	p, ok := n.(*ir.ParamRef)
	if !ok {
		return 0, false
	}
	return p.Index, true
}

// fusionVectors is a vector per fusion shape, in body order: x = y = s, z = −t for + and +t for −, the other inputs the first test vector's, else the first tuple's with each parameter's candidate closest to 0 (CONFORMANCE.md §6.3.1).
func (s *site) fusionVectors(tests []input, tuples []tuple, calls []Call) []input {
	if len(s.fusions) == 0 {
		return nil
	}
	base := s.fusionBase(tests, tuples, calls)
	out := make([]input, len(s.fusions))
	for i, f := range s.fusions {
		st := fuseWide
		if f.narrow {
			st = fuseNarrow
		}
		z := -st.t
		if f.sub {
			z = st.t
		}
		in := base
		in.args = slices.Clone(base.args)
		in.args[f.x] = &value.Float{V: st.s, T: s.sig.Params[f.x].Base()}
		in.args[f.y] = &value.Float{V: st.s, T: s.sig.Params[f.y].Base()}
		in.args[f.z] = &value.Float{V: z, T: s.sig.Params[f.z].Base()}
		out[i] = in
	}
	return out
}

// fusionBase is the first test vector, else the first tuple with each other parameter's candidate closest to 0.
func (s *site) fusionBase(tests []input, tuples []tuple, calls []Call) input {
	if len(tests) > 0 {
		return tests[0]
	}
	t := tuples[0]
	in := input{full: t.full, held: t.held, recv: t.reads, args: make([]value.Value, len(s.sig.Params))}
	for i := range s.sig.Params {
		if !s.structured[i] {
			in.args[i] = closest(s.candidates(i, t.reads, calls))
		}
	}
	return in
}

// closest is the candidate closest to 0, +0.0 before −0.0, the first of equals: the first candidate when none is a number (the first member, false, "", []).
func closest(cands []value.Value) value.Value {
	var best value.Value
	for _, c := range cands {
		if best == nil || compareMagnitude(c, best) < 0 {
			best = c
		}
	}
	return best
}

// compareMagnitude orders numbers by distance from 0, +0.0 before −0.0, before anything that is no number.
func compareMagnitude(a, b value.Value) int {
	ma, sa := magnitude(a)
	mb, sb := magnitude(b)
	if c := cmp.Compare(ma, mb); c != 0 {
		return c
	}
	return cmp.Compare(boolRank(sa), boolRank(sb))
}

// magnitude is a number's distance from 0 and its sign bit; +Inf for anything else.
func magnitude(v value.Value) (float64, bool) {
	switch x := v.(type) {
	case *value.Int:
		return math.Abs(float64(x.V)), false
	case *value.Dur:
		return math.Abs(float64(x.Ms)), false
	case *value.Float:
		return math.Abs(x.V), math.Signbit(x.V)
	}
	return math.Inf(toUpper), false
}
