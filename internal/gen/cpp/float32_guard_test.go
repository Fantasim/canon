package cppgen_test

import (
	"errors"
	"math"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	guardPkg = "demo.f32"
	guardFn  = "lit"
	guardRec = "R"
	guardIn  = "R.f"
	// beyondBinary32 is a finite binary64 that rounds to +Inf in binary32 (DECISIONS 534: a Float32 slot is judged at its own width).
	beyondBinary32 = 1e39
	// notBinary32 is a finite binary64 that is no binary32 value (DECISIONS 534: a Float32 slot holds exactly a binary32 value).
	notBinary32 = 0.1
)

// guardPackage is a types-mode package of a record R { f: Float32(..=0.25) } and a translated
// lit(x: Float32) -> Float32 { return x + 0.5 } with one vector, whose IR the guard cases corrupt.
func guardPackage() *ir.Package {
	rec := &ir.Record{Pkg: guardPkg, Name: guardRec, Fields: []*ir.Field{field("f", "f", "", within(tFloat32, floatUpTo(0.25)))}}
	fn := fnSpec{
		name: guardFn, params: params(tFloat32, "x"), result: tFloat32,
		body:    bin(ir.OpAdd, tFloat32, param(0, tFloat32), lit(tFloat32, flt(0.5))),
		vectors: [][]value.Value{vals(flt(0.25), flt(0.75))},
	}.build()
	return &ir.Package{
		Name: guardPkg, Dir: "demo/f32", Types: []ir.Type{rec}, Fns: []*ir.ExportFn{fn},
		Emits: []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "demo/f32/out", Mode: ir.ModeTypes, Namespace: "demo::f32"}},
	}
}

// guardInputs is a data-mode package of a record R with one optional Float32 input field whose own range is r.
func guardInputs(r *types.Bound) *ir.Package {
	rec := &ir.Record{Pkg: guardPkg, Name: guardRec, Fields: []*ir.Field{input("f", "CANON_TEST_F", tFloat32, true, r)}}
	return &ir.Package{
		Name: guardPkg, Dir: "demo/f32", Types: []ir.Type{rec},
		Emits: []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "demo/f32/out", Mode: ir.ModeData, Namespace: "demo::f32"}},
	}
}

func guardFnOf(p *ir.Package) *ir.ExportFn { return p.Fns[0] }

func guardLit(p *ir.Package) *ir.Lit { return guardFnOf(p).Body.(*ir.Binary).Y.(*ir.Lit) }

func guardField(p *ir.Package) *ir.Field { return p.Types[0].(*ir.Record).Fields[0] }

// floatFrom is the float range lo.. (a lower bound only); floatBelow is ..hi (exclusive).
func floatFrom(lo float64) *types.Bound { return &types.Bound{Lo: types.Limit{F: lo}, HasLo: true} }

func floatBelow(hi float64) *types.Bound { return &types.Bound{Hi: types.Limit{F: hi}, HasHi: true} }

// guardCase corrupts one place guardPackage (or a package of its own) writes a float.
type guardCase struct {
	name, at string
	pkg      func() *ir.Package
}

// corrupt is a case on guardPackage with edit applied.
func corrupt(name, at string, edit func(p *ir.Package)) guardCase {
	return guardCase{name, at, func() *ir.Package {
		p := guardPackage()
		edit(p)
		return p
	}}
}

// guardCases mirror F32-GO's and F32-TS's guard tables: a NaN, an infinity, a binary64 past binary32 or one that is no binary32 value, at a bound constant and its decoder check, a translated range check (each side, inclusive and exclusive), a literal, a vector input and result, an input field's range, and an exclusive bound with no float below it.
var guardCases = []guardCase{
	corrupt("a bound constant", guardRec, func(p *ir.Package) { guardField(p).Type.Range.Hi.F = math.Inf(1) }),
	corrupt("a bound constant past binary32", guardRec, func(p *ir.Package) { guardField(p).Type.Range.Hi.F = beyondBinary32 }),
	corrupt("a bound constant that is no binary32", guardRec, func(p *ir.Package) { guardField(p).Type.Range.Hi.F = notBinary32 }),
	corrupt("a literal", guardFn, func(p *ir.Package) { guardLit(p).V = flt(math.NaN()) }),
	corrupt("a literal past binary32", guardFn, func(p *ir.Package) { guardLit(p).V = flt(beyondBinary32) }),
	corrupt("a literal that is no binary32", guardFn, func(p *ir.Package) { guardLit(p).V = flt(notBinary32) }),
	corrupt("an inclusive parameter bound past binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatUpTo(beyondBinary32) }),
	corrupt("an inclusive parameter bound that is no binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatUpTo(notBinary32) }),
	corrupt("an exclusive parameter bound past binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatBelow(beyondBinary32) }),
	corrupt("an exclusive parameter bound that is no binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatBelow(notBinary32) }),
	corrupt("an exclusive bound at -FLT_MAX", guardFn, func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatBelow(-math.MaxFloat32) }),
	corrupt("a lower parameter bound that is no binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatFrom(-notBinary32) }),
	corrupt("a result bound that is no binary32", guardFn, func(p *ir.Package) { guardFnOf(p).ResultRange = floatUpTo(notBinary32) }),
	corrupt("a vector value", guardFn, func(p *ir.Package) { guardFnOf(p).Vectors[0].Args[0] = flt(math.Inf(-1)) }),
	corrupt("a vector value past binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Vectors[0].Args[0] = flt(beyondBinary32) }),
	corrupt("a vector value that is no binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Vectors[0].Args[0] = flt(notBinary32) }),
	corrupt("a vector result that is no binary32", guardFn, func(p *ir.Package) { guardFnOf(p).Vectors[0].Want = flt(notBinary32) }),
	{"an input's upper bound that is no binary32", guardIn, func() *ir.Package { return guardInputs(floatUpTo(notBinary32)) }},
	{"an input's lower bound that is no binary32", guardIn, func() *ir.Package { return guardInputs(floatFrom(notBinary32)) }},
	{"an input's exclusive bound past binary32", guardIn, func() *ir.Package { return guardInputs(floatBelow(beyondBinary32)) }},
}

// DECISIONS 534, 535 (D-F32ARITH, D-F32BOUND), EVALUATION.md §6.2, CONFORMANCE.md §5: NaN and the infinities are no Canon value, and a Float32 slot holds exactly a binary32 value (overflow judged by the exact threshold 3.4028235677973366e38, never by a narrowing); a bound, a range side, a literal or a vector value that holds another is malformed IR, named by its item, never `inf`, `nan` or the digits of another binary32 in a file C++ refuses or runs differently.
func TestFloat32NotFiniteIsMalformed(t *testing.T) {
	for _, c := range guardCases {
		p := c.pkg()
		_, err := cppgen.Generate(p, cppEmit(p))
		at, ok := cppgen.NotFiniteAt(err)
		if !errors.Is(err, cppgen.ErrMalformed) || !errors.Is(err, cppgen.ErrNotFinite) || !ok || at != c.at {
			t.Errorf("%s: %v, want ErrNotFinite (malformed IR) at %s", c.name, err, c.at)
		}
	}
}

// DECISIONS 534, 535: a float that is a finite value of its slot's width passes the guard at binary32 (-0.0, the smallest subnormal, the largest binary32, the binary32 nearest 0.1), as a literal, a parameter bound on each side, a bound constant, an input's range and a vector input and result.
func TestFloat32AtWidthPasses(t *testing.T) {
	for _, f := range []float64{math.Copysign(0, -1), math.SmallestNonzeroFloat32, math.MaxFloat32, float64(float32(notBinary32))} {
		pkgs := []*ir.Package{guardInputs(floatUpTo(f)), guardInputs(floatFrom(f))}
		for _, edit := range []func(p *ir.Package){
			func(p *ir.Package) { guardLit(p).V = flt(f) },
			func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatUpTo(f) },
			func(p *ir.Package) { guardFnOf(p).Params[0].Range = floatFrom(f) },
			func(p *ir.Package) { guardField(p).Type.Range.Hi.F = f },
			func(p *ir.Package) { guardFnOf(p).Vectors[0].Args[0], guardFnOf(p).Vectors[0].Want = flt(f), flt(f) },
		} {
			p := guardPackage()
			edit(p)
			pkgs = append(pkgs, p)
		}
		for _, p := range pkgs {
			if _, err := cppgen.Generate(p, cppEmit(p)); err != nil {
				t.Errorf("%v: %v", f, err)
			}
		}
	}
}

// DECISIONS 535, CODEGEN.md §5.15: a Float's exclusive upper bound with no finite double below it is malformed, never `-inf` in the generated code.
func TestFloatExclusiveBoundBelowLowest(t *testing.T) {
	p := guardPackage()
	fn := guardFnOf(p)
	fn.Params[0].Type, fn.Result, fn.Params[0].Range = tFloat, tFloat, floatBelow(-math.MaxFloat64)
	fn.Body = bin(ir.OpAdd, tFloat, param(0, tFloat), lit(tFloat, flt(0.5)))
	_, err := cppgen.Generate(p, cppEmit(p))
	if at, ok := cppgen.NotFiniteAt(err); !errors.Is(err, cppgen.ErrNotFinite) || !ok || at != guardFn {
		t.Errorf("got %v, want ErrNotFinite at %s", err, guardFn)
	}
}

// widthCase is an IR that changes a float's width outside a Convert, and the widths the error names: the value's, then its position's.
type widthCase struct {
	name      string
	got, want int
	edit      func(p *ir.Package)
}

// tooWide is a Float operand where the IR holds a Float32 one.
func tooWide() ir.PExpr { return lit(tFloat, flt(0.5)) }

// optionalRead gives guardFn an optional Float32 read o and returns a ReadRef of it.
func optionalRead(p *ir.Package) *ir.ReadRef {
	fn := guardFnOf(p)
	fn.Reads = []*ir.Read{{Name: "o", Path: []string{"o"}, Type: tFloat32, Optional: true}}
	fn.Vectors[0].Recv = []value.Value{flt(1)}
	return &ir.ReadRef{T: ir.TypeRef{Kind: types.Optional, Elem: &tFloat32}, Index: 0}
}

// widthCases: a Float returned as a Float32 result, a Float32 stored into a Float var, a Float operand of a binary32 operation and of a binary32 min, a Float passed to a Float32 parameter, and a Float branch of a Float32 if, match arm and `??` fallback.
var widthCases = []widthCase{
	{"a Float returned as a Float32", 64, 32, func(p *ir.Package) {
		guardFnOf(p).Body = bin(ir.OpAdd, tFloat, &ir.Convert{T: tFloat, X: param(0, tFloat32)}, tooWide())
	}},
	{"a Float32 stored as a Float", 32, 64, func(p *ir.Package) {
		guardFnOf(p).Body = &ir.Block{T: tFloat32, Stmts: []ir.Stmt{
			&ir.VarStmt{Name: "w", T: tFloat, Value: param(0, tFloat32)},
			&ir.ReturnStmt{X: param(0, tFloat32)},
		}}
	}},
	{"a binary32 operation of a Float operand", 64, 32, func(p *ir.Package) {
		guardFnOf(p).Body = bin(ir.OpMul, tFloat32, param(0, tFloat32), tooWide())
	}},
	{"a Float32 min of a Float argument", 64, 32, func(p *ir.Package) {
		guardFnOf(p).Body = &ir.Call{T: tFloat32, Fn: ir.BuiltinMin, Args: []ir.PExpr{param(0, tFloat32), tooWide()}}
	}},
	{"a Float passed to a Float32 parameter", 64, 32, func(p *ir.Package) {
		callee := fnSpec{name: "half", params: params(tFloat32, "y"), result: tFloat32, body: param(0, tFloat32), vectors: [][]value.Value{vals(flt(1), flt(1))}}.build()
		p.Fns = append(p.Fns, callee)
		guardFnOf(p).Body = &ir.CallFn{T: tFloat32, Fn: callee, Args: []ir.PExpr{&ir.Convert{T: tFloat, X: param(0, tFloat32)}}}
	}},
	{"a Float branch of a Float32 if", 64, 32, func(p *ir.Package) {
		cond := bin(ir.OpLt, tBool, param(0, tFloat32), lit(tFloat32, flt(0.5)))
		guardFnOf(p).Body = bin(ir.OpAdd, tFloat32, &ir.If{T: tFloat32, Cond: cond, Then: param(0, tFloat32), Else: tooWide()}, param(0, tFloat32))
	}},
	{"a Float arm of a Float32 match", 64, 32, func(p *ir.Package) {
		guardFnOf(p).Body = &ir.Match{T: tFloat32, X: lit(tBool, boolean(true)), Arms: []*ir.MatchArm{exprDflt(tooWide())}}
	}},
	{"a Float fallback of a Float32 ??", 64, 32, func(p *ir.Package) {
		guardFnOf(p).Body = &ir.Coalesce{T: tFloat32, X: optionalRead(p), Y: tooWide()}
	}},
	{"a Float32 read under a Float ??", 32, 64, func(p *ir.Package) {
		fn := guardFnOf(p)
		fn.Result, fn.Vectors[0].Want = tFloat, flt(1)
		fn.Body = &ir.Coalesce{T: tFloat, X: optionalRead(p), Y: tooWide()}
	}},
}

// DECISIONS 534 (IR invariants 1 and 3 of F32-IR, run log 2026-11-16): the IR changes a float's width only in a Convert, so a store, a return, an argument, an operand or a branch of a join at the other width is malformed IR (ErrWidth, naming both widths and the item), never a silent C++ narrowing of a double into a float (undefined past the binary32 range, [conv.double]).
func TestFloat32WidthOutsideConvertIsMalformed(t *testing.T) {
	for _, c := range widthCases {
		p := guardPackage()
		c.edit(p)
		_, err := cppgen.Generate(p, cppEmit(p))
		w, ok := cppgen.WidthAt(err)
		if !errors.Is(err, cppgen.ErrMalformed) || !errors.Is(err, cppgen.ErrWidth) || !ok || w != (cppgen.Width{Got: c.got, Want: c.want, At: guardFn}) {
			t.Errorf("%s: %v, want ErrWidth binary%d where binary%d at %s", c.name, err, c.got, c.want, guardFn)
		}
	}
}

// DECISIONS 534, TYPES.md §7.1: a float node the IR never builds is malformed IR (ErrFloatNode): `%` at binary32 (E3007 upstream), a Convert from an Int, a `??` whose width change is no float's.
func TestFloat32NodeIsMalformed(t *testing.T) {
	tInt32Opt := ir.TypeRef{Kind: types.Optional, Elem: &tInt}
	for _, c := range []struct {
		name string
		edit func(p *ir.Package)
	}{
		{"% at binary32", func(p *ir.Package) {
			guardFnOf(p).Body = bin(ir.OpMod, tFloat32, param(0, tFloat32), param(0, tFloat32))
		}},
		{"a Convert of an Int", func(p *ir.Package) { guardFnOf(p).Body = &ir.Convert{T: tFloat32, X: lit(tInt, num(1))} }},
		{"a ?? Convert of an Int read", func(p *ir.Package) {
			fn := guardFnOf(p)
			optionalRead(p)
			fn.Reads[0].Type = tInt
			fn.Vectors[0].Recv = []value.Value{num(1)}
			fn.Body = &ir.Coalesce{T: tFloat32, X: &ir.Convert{T: tFloat32, X: &ir.ReadRef{T: tInt32Opt, Index: 0}}, Y: param(0, tFloat32)}
		}},
	} {
		p := guardPackage()
		c.edit(p)
		_, err := cppgen.Generate(p, cppEmit(p))
		if !errors.Is(err, cppgen.ErrFloatNode) {
			t.Errorf("%s: %v, want ErrFloatNode", c.name, err)
		}
	}
}
