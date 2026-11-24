package tsgen

import (
	"math"
	"strconv"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	min32    = math.MinInt32
	max32    = math.MaxInt32
	maxUint8 = 255
	maxU16   = 1<<16 - 1
	maxU32   = 1<<32 - 1
)

// The parameters of the bounds fn, by index.
const (
	pI8 = iota
	pU8
	pI16
	pU16
	pI32
	pU32
	pInt
	pU64
	pClosed
	pHalfOpen
	pFrom
	pI8From
	pI8Wide
	pU64UpTo
	pI32Excl
	pOptI8
	pFloat
	pDur
	pCell
	pCount63
	pCount64
	pCountNeg
	pCount31
	pCount32
	pCount24
	pCount2to4
)

// The reads of the bounds fn, by index.
const (
	rBits = iota
	rLevel
	rWide
	rCellMask
	rPresence
	rOptI8
)

var (
	intT   = ir.TypeRef{Kind: types.Int, Bits: int64Bits, Signed: true}
	boolT  = ir.TypeRef{Kind: types.Bool}
	floatT = ir.TypeRef{Kind: types.Float, Bits: int64Bits}
)

func sizedT(bits int, signed bool) ir.TypeRef {
	return ir.TypeRef{Kind: types.Int, Bits: bits, Signed: signed}
}

// refinedT is t refined to r.
func refinedT(t ir.TypeRef, r *types.Bound) ir.TypeRef {
	t.Range = r
	return t
}

// closedR is lo..=hi, halfR lo..hi, fromR lo.., upToR ..=hi.
func closedR(lo, hi int64) *types.Bound {
	return &types.Bound{Lo: types.Limit{I: lo}, Hi: types.Limit{I: hi}, HasLo: true, HasHi: true, HiIncluded: true}
}

func halfR(lo, hi int64) *types.Bound {
	return &types.Bound{Lo: types.Limit{I: lo}, Hi: types.Limit{I: hi}, HasLo: true, HasHi: true}
}

func fromR(lo int64) *types.Bound { return &types.Bound{Lo: types.Limit{I: lo}, HasLo: true} }

func upToR(hi int64) *types.Bound {
	return &types.Bound{Hi: types.Limit{I: hi}, HasHi: true, HiIncluded: true}
}

func optT(t ir.TypeRef) ir.TypeRef { return ir.TypeRef{Kind: types.Optional, Elem: &t} }

// boundsFn is a translated fn whose parameters and reads hold every declared form TestBounds32 reads.
func boundsFn() *ir.ExportFn {
	ts := []ir.TypeRef{
		pI8: sizedT(8, true), pU8: sizedT(8, false), pI16: sizedT(16, true), pU16: sizedT(16, false),
		pI32: sizedT(32, true), pU32: sizedT(32, false), pInt: intT, pU64: sizedT(int64Bits, false),
		pClosed: refinedT(intT, closedR(0, 100)), pHalfOpen: refinedT(intT, halfR(0, 100)),
		pFrom: refinedT(intT, fromR(0)), pI8From: refinedT(sizedT(8, true), fromR(0)),
		pI8Wide: refinedT(sizedT(8, true), upToR(200)), pU64UpTo: refinedT(sizedT(int64Bits, false), upToR(10)),
		pI32Excl: refinedT(sizedT(32, true), halfR(-5, 5)), pOptI8: optT(sizedT(8, true)),
		pFloat: floatT, pDur: {Kind: types.Duration}, pCell: {Kind: types.Record, Named: &ir.Record{Name: "Cell"}},
		pCount63: refinedT(intT, closedR(0, 63)), pCount64: refinedT(intT, closedR(0, 64)),
		pCountNeg: refinedT(intT, closedR(-1, 3)), pCount31: refinedT(intT, closedR(0, 31)),
		pCount32: refinedT(intT, closedR(0, 32)), pCount24: refinedT(intT, closedR(0, 24)),
		pCount2to4: refinedT(intT, closedR(2, 4)),
	}
	fn := &ir.ExportFn{Name: "bounds", Kind: ir.FnTranslated}
	for i, t := range ts {
		p := &ir.Param{Name: "p" + strconv.Itoa(i), Type: t}
		if t.Kind != types.Optional {
			p.Range = t.Range
		}
		fn.Params = append(fn.Params, p)
	}
	fn.Reads = []*ir.Read{
		rBits:     {Name: "bits", Path: []string{"bits"}, Type: sizedT(16, false)},
		rLevel:    {Name: "level", Path: []string{"level"}, Type: refinedT(intT, closedR(1, 20))},
		rWide:     {Name: "wide", Path: []string{"wide"}, Type: intT},
		rCellMask: {Name: "c_mask", Path: []string{"mask"}, Type: sizedT(8, false), Param: pCell + 1},
		rPresence: {Name: "has", Path: []string{"has"}, Type: boolT, Presence: true},
		rOptI8:    {Name: "maybe", Path: []string{"maybe"}, Type: sizedT(8, true), Optional: true},
	}
	return fn
}

// boundsTr translates the body of boundsFn, with one scope open.
func boundsTr() *tr {
	g := &gen{p: &ir.Package{}, used: map[string]bool{}, names: map[string]string{}}
	fn := boundsFn()
	return &tr{g: g, fn: fn, inputs: g.inputsOf(fnSite{fn: fn}), scopes: [][]binding{nil}}
}

func bLit(v int64) ir.PExpr { return &ir.Lit{T: intT, V: &value.Int{V: v}} }

func bParam(i int) ir.PExpr {
	return &ir.ParamRef{T: boundsFn().Params[i].Type, Index: i}
}

func bRead(i int) ir.PExpr {
	r := boundsFn().Reads[i]
	if r.Optional {
		return &ir.ReadRef{T: optT(r.Type), Index: i}
	}
	return &ir.ReadRef{T: r.Type, Index: i}
}

func bLocal(name string) ir.PExpr { return &ir.LocalRef{T: intT, Name: name} }

func bCall(fn ir.Builtin, args ...ir.PExpr) *ir.Call { return &ir.Call{T: intT, Fn: fn, Args: args} }

func bNeg(x ir.PExpr) ir.PExpr { return &ir.Unary{T: intT, Op: ir.OpNeg, X: x} }

func bSpan(lo, hi int64) bound { return bound{lo: lo, hi: hi, known: true} }

// boundCase is an expression, the locals bound before it, and its bound (the zero bound is none).
type boundCase struct {
	name string
	x    ir.PExpr
	let  func(t *tr)
	want bound
}

// literalAndDeclaredCases are rules 1-3 of CONFORMANCE.md §4's Bit functions bullet.
func literalAndDeclaredCases() []boundCase {
	return []boundCase{
		{name: "1 literal", x: bLit(5), want: bSpan(5, 5)},
		{name: "1 smallest literal", x: bLit(math.MinInt64), want: bSpan(math.MinInt64, math.MinInt64)},
		{name: "1 Float literal: none", x: &ir.Lit{T: floatT, V: &value.Float{V: 1}}},
		{name: "1 Duration literal: none", x: &ir.Lit{T: ir.TypeRef{Kind: types.Duration}, V: &value.Dur{Ms: 1}}},
		{name: "2 Int8", x: bParam(pI8), want: bSpan(-128, 127)},
		{name: "2 UInt8", x: bParam(pU8), want: bSpan(0, maxUint8)},
		{name: "2 Int16", x: bParam(pI16), want: bSpan(-1<<15, 1<<15-1)},
		{name: "2 UInt16", x: bParam(pU16), want: bSpan(0, maxU16)},
		{name: "2 Int32", x: bParam(pI32), want: bSpan(min32, max32)},
		{name: "2 UInt32", x: bParam(pU32), want: bSpan(0, maxU32)},
		{name: "2 Int: none", x: bParam(pInt)},
		{name: "2 UInt64: none", x: bParam(pU64)},
		{name: "2 Int(0..=100)", x: bParam(pClosed), want: bSpan(0, 100)},
		{name: "2 Int(0..100) as 0..=99", x: bParam(pHalfOpen), want: bSpan(0, 99)},
		{name: "2 Int(0..): an open side, none", x: bParam(pFrom)},
		{name: "2 Int8(0..)", x: bParam(pI8From), want: bSpan(0, 127)},
		{name: "2 Int8(..=200)", x: bParam(pI8Wide), want: bSpan(-128, 127)},
		{name: "2 UInt64(..=10): an open side, none", x: bParam(pU64UpTo)},
		{name: "2 Int32(-5..5)", x: bParam(pI32Excl), want: bSpan(-5, 4)},
		{name: "2 Int8? present", x: bParam(pOptI8), want: bSpan(-128, 127)},
		{name: "2 Int8? narrowed present", x: &ir.Unwrap{T: sizedT(8, true), X: bParam(pOptI8)}, want: bSpan(-128, 127)},
		{name: "2 Float: none", x: bParam(pFloat)},
		{name: "2 Duration: none", x: bParam(pDur)},
		{name: "3 self UInt16", x: bRead(rBits), want: bSpan(0, maxU16)},
		{name: "3 self Int(1..=20)", x: bRead(rLevel), want: bSpan(1, 20)},
		{name: "3 self Int: none", x: bRead(rWide)},
		{name: "3 self Int8?", x: bRead(rOptI8), want: bSpan(-128, 127)},
		{name: "3 a structured parameter's read: none", x: bRead(rCellMask)},
		{name: "3 a presence read: none", x: bRead(rPresence)},
	}
}

// boundOf declares name as a let of x's bound in t's innermost scope.
func boundOf(name string, x ir.PExpr) func(t *tr) {
	return func(t *tr) { t.declareLet(name, x) }
}

// localAndHullCases are rules 4-6.
func localAndHullCases() []boundCase {
	optI8 := bParam(pOptI8)
	return []boundCase{
		{name: "4 let", x: bLocal("m"), let: boundOf("m", bParam(pU8)), want: bSpan(0, maxUint8)},
		{name: "4 let of a let", x: bLocal("n"), let: func(t *tr) {
			t.declareLet("m", bLit(7))
			t.declareLet("n", bNeg(bLocal("m")))
		}, want: bSpan(-7, -7)},
		{name: "4 an inner let hides an outer one", x: bLocal("m"), let: func(t *tr) {
			t.declareLet("m", bLit(1))
			t.scopes = append(t.scopes, nil)
			t.declareLet("m", bLit(2))
		}, want: bSpan(2, 2)},
		{name: "4 a let's value reads the outer name", x: bLocal("m"), let: func(t *tr) {
			t.declareLet("m", bLit(3))
			t.scopes = append(t.scopes, nil)
			t.declareLet("m", bNeg(bLocal("m")))
		}, want: bSpan(-3, -3)},
		{name: "4 a var: none", x: bLocal("v"), let: func(t *tr) { t.declare("v") }},
		{name: "4 a var hides a let: none", x: bLocal("m"), let: func(t *tr) {
			t.declareLet("m", bLit(1))
			t.scopes = append(t.scopes, nil)
			t.declare("m")
		}},
		{name: "4 an unbound name: none", x: bLocal("q")},
		{name: "5 -e", x: bNeg(bParam(pI8)), want: bSpan(-127, 128)},
		{name: "5 -e of a literal", x: bNeg(bLit(5)), want: bSpan(-5, -5)},
		{name: "5 -e one above the smallest Int", x: bNeg(bLit(math.MinInt64 + 1)), want: bSpan(math.MaxInt64, math.MaxInt64)},
		{name: "5 -e of the smallest Int: none", x: bNeg(bLit(math.MinInt64))},
		{name: "5 -e of none: none", x: bNeg(bParam(pInt))},
		{name: "5 not: none", x: &ir.Unary{T: boolT, Op: ir.OpNot, X: &ir.Lit{T: boolT, V: &value.Bool{V: true}}}},
		{name: "6 if hull", x: &ir.If{T: intT, Cond: bParam(pI8), Then: bLit(300), Else: bParam(pI8)}, want: bSpan(-128, 300)},
		{name: "6 if with a side none: none", x: &ir.If{T: intT, Cond: bParam(pI8), Then: bLit(3), Else: bParam(pInt)}},
		{name: "6 ?? hull", x: &ir.Coalesce{T: intT, X: optI8, Y: bLit(-300)}, want: bSpan(-300, 127)},
		{name: "6 ?? of an optional self read", x: &ir.Coalesce{T: intT, X: bRead(rOptI8), Y: bLit(0)}, want: bSpan(-128, 127)},
		{name: "6 ?? with a side none: none", x: &ir.Coalesce{T: intT, X: optI8, Y: bParam(pInt)}},
	}
}

// bitCases are rules 7-10.
func bitCases() []boundCase {
	return []boundCase{
		{name: "7 bitAnd of int32 arguments", x: bCall(ir.BuiltinBitAnd, bParam(pI8), bParam(pU16), bLit(7)), want: bSpan(min32, max32)},
		{name: "7 bitOr of Int32", x: bCall(ir.BuiltinBitOr, bParam(pI32), bParam(pI32)), want: bSpan(min32, max32)},
		{name: "7 bitXor with an argument past int32: none", x: bCall(ir.BuiltinBitXor, bParam(pI8), bParam(pU32))},
		{name: "7 bitAnd with an argument none: none", x: bCall(ir.BuiltinBitAnd, bParam(pInt), bParam(pI8))},
		{name: "7 bitNot", x: bCall(ir.BuiltinBitNot, bParam(pU32)), want: bSpan(-maxU32-1, -1)},
		{name: "7 bitNot of the largest Int", x: bCall(ir.BuiltinBitNot, bLit(math.MaxInt64)), want: bSpan(math.MinInt64, math.MinInt64)},
		{name: "7 bitNot of the smallest Int", x: bCall(ir.BuiltinBitNot, bLit(math.MinInt64)), want: bSpan(math.MaxInt64, math.MaxInt64)},
		{name: "7 bitNot of none: none", x: bCall(ir.BuiltinBitNot, bParam(pInt))},
		{name: "8 shiftRight of a signed x", x: bCall(ir.BuiltinShiftRight, bParam(pI8), bParam(pCount63)), want: bSpan(-128, 127)},
		{name: "8 shiftRight of a positive x", x: bCall(ir.BuiltinShiftRight, bLit(10), bLit(1)), want: bSpan(0, 10)},
		{name: "8 shiftRight of a negative x", x: bCall(ir.BuiltinShiftRight, bNeg(bParam(pU8)), bLit(1)), want: bSpan(-maxUint8, 0)},
		{name: "8 shiftRight of an x past int32", x: bCall(ir.BuiltinShiftRight, bParam(pU32), bLit(8)), want: bSpan(0, maxU32)},
		{name: "8 shiftRight by up to 64: none", x: bCall(ir.BuiltinShiftRight, bParam(pI8), bParam(pCount64))},
		{name: "8 shiftRight by a negative count: none", x: bCall(ir.BuiltinShiftRight, bParam(pI8), bParam(pCountNeg))},
		{name: "8 shiftRight of none: none", x: bCall(ir.BuiltinShiftRight, bParam(pInt), bLit(1))},
		{name: "8 shiftRight by none: none", x: bCall(ir.BuiltinShiftRight, bParam(pI8), bParam(pInt))},
		{name: "9 shiftLeft of Int8 by up to 24", x: bCall(ir.BuiltinShiftLeft, bParam(pI8), bParam(pCount24)), want: bSpan(-128<<24, 127<<24)},
		{name: "9 shiftLeft of a positive literal", x: bCall(ir.BuiltinShiftLeft, bLit(3), bLit(2)), want: bSpan(12, 12)},
		{name: "9 shiftLeft of a positive x over a count range", x: bCall(ir.BuiltinShiftLeft, bLit(3), bParam(pCount2to4)), want: bSpan(12, 48)},
		{name: "9 shiftLeft of a negative x over a count range", x: bCall(ir.BuiltinShiftLeft, bLit(-3), bParam(pCount2to4)), want: bSpan(-48, -12)},
		{name: "9 shiftLeft of a signed x over a count range", x: bCall(ir.BuiltinShiftLeft, bParam(pI32Excl), bParam(pCount2to4)), want: bSpan(-80, 64)},
		{name: "9 shiftLeft of Int32 by up to 31, past int32", x: bCall(ir.BuiltinShiftLeft, bParam(pI32), bParam(pCount31)), want: bSpan(min32<<31, max32<<31)},
		{name: "9 shiftLeft of 1 by 31", x: bCall(ir.BuiltinShiftLeft, bLit(1), bLit(31)), want: bSpan(1<<31, 1<<31)},
		{name: "9 shiftLeft of -1 by 31", x: bCall(ir.BuiltinShiftLeft, bLit(-1), bLit(31)), want: bSpan(min32, min32)},
		{name: "9 shiftLeft by up to 32: none", x: bCall(ir.BuiltinShiftLeft, bParam(pI8), bParam(pCount32))},
		{name: "9 shiftLeft of an x past int32: none", x: bCall(ir.BuiltinShiftLeft, bParam(pU32), bLit(1))},
		{name: "9 shiftLeft by a negative count: none", x: bCall(ir.BuiltinShiftLeft, bLit(1), bParam(pCountNeg))},
		{name: "10 a sum: none", x: &ir.Binary{T: intT, Op: ir.OpAdd, X: bParam(pI8), Y: bParam(pI8)}},
		{name: "10 abs: none", x: bCall(ir.BuiltinAbs, bParam(pI8))},
		{name: "10 a let expression: none", x: &ir.Let{T: intT, Name: "opt1", Value: bParam(pI8), Body: bLocal("opt1")}},
		{name: "10 a package fn: none", x: &ir.CallFn{T: intT, Fn: &ir.ExportFn{Name: "f"}}},
		{name: "10 a list length: none", x: &ir.Len{T: intT, X: bParam(pInt)}},
	}
}

// CONFORMANCE.md §4 (the Bit functions bullet), DECISIONS 538 (D-BITS-TS), ADR-0027 §9.1 rules 1-10: each integer expression's bound, an inclusive interval or none.
func TestBounds32(t *testing.T) {
	cases := append(append(literalAndDeclaredCases(), localAndHullCases()...), bitCases()...)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := boundsTr()
			if c.let != nil {
				c.let(tr)
			}
			if got := tr.exprBound(c.x); got != c.want {
				t.Errorf("bound %+v, want %+v", got, c.want)
			}
		})
	}
}

// formCase is a bit function and the JavaScript form written for it, "" for the BigInt helper.
type formCase struct {
	name string
	x    *ir.Call
	want string
}

// formCases are the int32 edges of each operator: ±2^31, 2^31−1, shifts by 31 and 32, a left shift's result at the int32 edges.
func formCases() []formCase {
	gt := &ir.Binary{T: boolT, Op: ir.OpGt, X: bParam(pI8), Y: bLit(0)}
	return []formCase{
		{name: "and at both int32 edges", x: bCall(ir.BuiltinBitAnd, bLit(min32), bLit(max32)), want: "(-2147483648 & 2147483647)"},
		{name: "and one below int32", x: bCall(ir.BuiltinBitAnd, bLit(min32-1), bLit(0))},
		{name: "and one above int32", x: bCall(ir.BuiltinBitAnd, bLit(0), bLit(max32+1))},
		{name: "or of three", x: bCall(ir.BuiltinBitOr, bParam(pI32), bParam(pI8), bParam(pU16)), want: "(p4 | p0 | p3)"},
		{name: "xor with a UInt32", x: bCall(ir.BuiltinBitXor, bParam(pI32), bParam(pU32))},
		{name: "xor with none", x: bCall(ir.BuiltinBitXor, bParam(pI32), bParam(pInt))},
		{name: "not of 2^31−1", x: bCall(ir.BuiltinBitNot, bLit(max32)), want: "(~2147483647)"},
		{name: "not of −2^31", x: bCall(ir.BuiltinBitNot, bLit(min32)), want: "(~-2147483648)"},
		{name: "not of 2^31", x: bCall(ir.BuiltinBitNot, bLit(max32+1))},
		{name: "not of a UInt16", x: bCall(ir.BuiltinBitNot, bParam(pU16)), want: "(~p3)"},
		{name: "right by 31", x: bCall(ir.BuiltinShiftRight, bParam(pI32), bLit(31)), want: "(p4 >> 31)"},
		{name: "right by 32", x: bCall(ir.BuiltinShiftRight, bParam(pI32), bLit(32))},
		{name: "right by 0..=31", x: bCall(ir.BuiltinShiftRight, bParam(pI32), bParam(pCount31)), want: "(p4 >> p22)"},
		{name: "right by 0..=32", x: bCall(ir.BuiltinShiftRight, bParam(pI32), bParam(pCount32))},
		{name: "right of a UInt32", x: bCall(ir.BuiltinShiftRight, bParam(pU32), bLit(1))},
		{name: "left of −1 by 31 is −2^31", x: bCall(ir.BuiltinShiftLeft, bLit(-1), bLit(31)), want: "(-1 << 31)"},
		{name: "left of 1 by 31 is 2^31", x: bCall(ir.BuiltinShiftLeft, bLit(1), bLit(31))},
		{name: "left of 1 by 30", x: bCall(ir.BuiltinShiftLeft, bLit(1), bLit(30)), want: "(1 << 30)"},
		{name: "left of 2^31−1 by 0", x: bCall(ir.BuiltinShiftLeft, bLit(max32), bLit(0)), want: "(2147483647 << 0)"},
		{name: "left of −2^31 by 1", x: bCall(ir.BuiltinShiftLeft, bLit(min32), bLit(1))},
		{name: "left of −2^31 by 32", x: bCall(ir.BuiltinShiftLeft, bLit(min32), bLit(32))},
		{name: "left of an Int8 by 0..=24", x: bCall(ir.BuiltinShiftLeft, bParam(pI8), bParam(pCount24)), want: "(p0 << p24)"},
		{name: "left of an Int8 by 0..=32", x: bCall(ir.BuiltinShiftLeft, bParam(pI8), bParam(pCount32))},
		{name: "left of an Int32 by 0..=31", x: bCall(ir.BuiltinShiftLeft, bParam(pI32), bParam(pCount31))},
		{name: "nested", x: bCall(ir.BuiltinBitAnd, bCall(ir.BuiltinShiftRight, bParam(pI32), bParam(pCount31)), bLit(maxUint8)), want: "((p4 >> p22) & 255)"},
		{name: "an if operand", x: bCall(ir.BuiltinBitXor, &ir.If{T: intT, Cond: gt, Then: bParam(pI8), Else: bLit(-1)}, bLit(3)), want: "(((p0 > 0) ? p0 : -1) ^ 3)"},
		{name: "a ?? operand", x: bCall(ir.BuiltinBitAnd, &ir.Coalesce{T: intT, X: bParam(pOptI8), Y: bLit(0)}, bLit(7)), want: "((p15 ?? 0) & 7)"},
		{name: "a self read", x: bCall(ir.BuiltinBitAnd, bRead(rBits), bLit(maxUint8)), want: "(bits & 255)"},
		{name: "a structured parameter's read", x: bCall(ir.BuiltinBitAnd, bRead(rCellMask), bLit(3))},
	}
}

// CONFORMANCE.md §4 (the Bit functions bullet), DECISIONS 538 (D-BITS-TS): `&`, `|`, `^`, `~` when every argument is int32, `>>` when x is int32 and n in 0..31, `<<` when its bound is int32 too, each form parenthesized; otherwise the BigInt helper.
func TestBits32Forms(t *testing.T) {
	for _, c := range formCases() {
		t.Run(c.name, func(t *testing.T) {
			got, ok := boundsTr().bits32(c.x)
			if ok != (c.want != "") || got != c.want {
				t.Errorf("form %q (%v), want %q", got, ok, c.want)
			}
		})
	}
	t.Run("not in a @ts(bigint) fn", func(t *testing.T) {
		tr := boundsTr()
		tr.fn.BigInt = true
		if got, ok := tr.bits32(bCall(ir.BuiltinBitAnd, bLit(1), bLit(3))); ok {
			t.Errorf("form %q in a @ts(bigint) fn", got)
		}
	})
}
