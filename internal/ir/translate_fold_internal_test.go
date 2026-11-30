package ir

import (
	"fmt"
	"math"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

var (
	tfInt   = TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	tfBool  = TypeRef{Kind: types.Bool}
	tfStr   = TypeRef{Kind: types.String}
	tfDur   = TypeRef{Kind: types.Duration}
	tfF64   = TypeRef{Kind: types.Float, Bits: types.FloatType.Bits}
	tfF32   = TypeRef{Kind: types.Float, Bits: types.Float32Type.Bits}
	tfOptI  = TypeRef{Kind: types.Optional, Elem: &tfInt}
	tfTone  = &types.EnumType{Name: "Tone", Members: []*types.Member{{Name: "soft"}, {Name: "loud"}, {Name: "mid"}}}
	tfEnum  = TypeRef{Kind: types.Enum}
	tfX     = &ParamRef{T: tfInt}
	tfY     = &ParamRef{T: tfInt, Index: 1}
	tfB     = &ParamRef{T: tfBool, Index: 2}
	tfC     = &ParamRef{T: tfBool, Index: 3}
	tfF     = &ParamRef{T: tfF64, Index: 4}
	tfG     = &ParamRef{T: tfF32, Index: 5}
	tfS     = &ParamRef{T: tfStr, Index: 6}
	tfD     = &ParamRef{T: tfDur, Index: 7}
	tfE     = &ParamRef{T: tfEnum, Index: 8}
	tfO     = &ParamRef{T: tfOptI, Index: 9}
	tfTrue  = boolLit(tfBool, true)
	tfFalse = boolLit(tfBool, false)
)

func tfLit(n int64) *Lit { return &Lit{T: tfInt, V: &value.Int{V: n, T: types.IntType}} }

func tfFloat(f float64) *Lit { return &Lit{T: tfF64, V: &value.Float{V: f, T: types.FloatType}} }

func tfF32Lit(f float64) *Lit { return &Lit{T: tfF32, V: &value.Float{V: f, T: types.Float32Type}} }

// tfWide is the Float32 parameter g widened to a Float.
func tfWide() *Convert { return &Convert{T: tfF64, X: tfG} }

// tfIf is `if c { x } else { y }` of x's type.
func tfIf(c, x, y PExpr) *If { return &If{T: x.Type(), Cond: c, Then: x, Else: y} }

// tfNone is `o == none`.
func tfNone() *IsNone { return &IsNone{T: tfBool, X: tfO} }

func tfMember(i int) *Lit { return &Lit{T: tfEnum, V: &value.Member{Enum: tfTone, Index: i}} }

func tfLocal(name string) *LocalRef { return &LocalRef{T: tfInt, Name: name} }

func tfBin(op Op, x, y PExpr) *Binary {
	ty := tfInt
	if comparison(op) || op == OpAnd || op == OpOr {
		ty = tfBool
	}
	return &Binary{T: ty, Op: op, X: x, Y: y}
}

// tfReads is a translator holding the reads tfRead names; read returns a fresh ReadRef to one of them, as each use of a path gets.
func tfReads() (*translator, func(i int) *ReadRef) {
	field := &types.Field{Name: "f"}
	prs := []*pendingRead{
		tfField:      {read: &Read{Type: tfInt, Path: []string{"f"}}, field: field},
		tfOptField:   {read: &Read{Type: tfInt, Path: []string{"f"}, Optional: true}, field: field},
		tfPresence:   {read: &Read{Type: tfBool, Path: []string{"s"}, Presence: true}},
		tfMethod:     {read: &Read{Type: tfInt, Path: []string{"twice"}}},
		tfShape2:     {read: &Read{Type: tfVariant(2), Param: 1}},
		tfShape3:     {read: &Read{Type: tfVariant(3), Param: 2}},
		tfOptRecord:  {read: &Read{Type: tfInt, Path: []string{"o"}, Optional: true}, field: field},
		tfOptMethod:  {read: &Read{Type: tfInt, Path: []string{"half"}, Optional: true}},
		tfBoolMethod: {read: &Read{Type: tfBool, Path: []string{"high"}}},
	}
	t := &translator{refReads: map[*ReadRef]*pendingRead{}}
	return t, func(i int) *ReadRef {
		ref := &ReadRef{T: prs[i].read.Type, Index: -1}
		if prs[i].read.Optional {
			ref.T = tfOptI
		}
		t.uses = append(t.uses, readUse{ref: ref, read: prs[i]})
		t.refReads[ref] = prs[i]
		return ref
	}
}

// The reads of tfReads: a field, a field through an optional step, an optional record's presence, a precomputed
// method, a structured parameter of a two-case and of a three-case variant, an optional field, an optional precomputed
// method, a Bool one.
const (
	tfField = iota
	tfOptField
	tfPresence
	tfMethod
	tfShape2
	tfShape3
	tfOptRecord
	tfOptMethod
	tfBoolMethod
)

// The operands of TestSelfEvidentLongChain's chains.
const (
	tfLongChain  = 1000
	tfShortChain = 500
)

// tfVariant is a variant of n cases.
func tfVariant(n int) TypeRef {
	v := &Variant{Name: "Shape"}
	for range n {
		v.Cases = append(v.Cases, &Case{})
	}
	return TypeRef{Kind: types.Variant, Named: v}
}

// tfIs is `v is c` on the read r.
func tfIs(r *ReadRef, c int) *IsCase { return &IsCase{T: tfBool, X: r, Case: c} }

// tfNames name the test parameters, by index, and the operators, as tfText writes them.
var (
	tfNames   = []string{"x", "y", "b", "c", "f", "g", "s", "d", "e", "o"}
	tfOpNames = map[Op]string{OpAdd: "+", OpNot: "not", OpAnd: "and", OpOr: "or", OpEq: "==", OpNe: "!=", OpLt: "<", OpLe: "<=", OpGt: ">", OpGe: ">="}
)

// tfText writes n as a test expects it: a read by its name, a literal by its Canon text, a node as (op operands).
func tfText(n PExpr) string {
	switch x := n.(type) {
	case *ParamRef:
		return tfNames[x.Index]
	case *LocalRef:
		return x.Name
	case *ReadRef:
		return "read"
	case *Lit:
		return x.V.CanonText()
	case *Unwrap:
		return tfText(x.X) + "!"
	case *Unary:
		return "(" + tfOpNames[x.Op] + " " + tfText(x.X) + ")"
	case *Binary:
		return "(" + tfOpNames[x.Op] + " " + tfText(x.X) + " " + tfText(x.Y) + ")"
	case *If:
		return "(if " + tfText(x.Cond) + " " + tfText(x.Then) + " " + tfText(x.Else) + ")"
	case *IsNone:
		return "(none " + tfText(x.X) + ")"
	case *Convert:
		return "(Float " + tfText(x.X) + ")"
	case *IsCase:
		return fmt.Sprintf("(is %s %d)", tfText(x.X), x.Case)
	case *Call:
		return "call"
	case *CallFn:
		return "fn"
	}
	return fmt.Sprintf("%T", n)
}

// tfChain is the chain of op over ops, grouped from the left as the parser groups it, each prefix folded as the translator folds it: the last operand meets the fold under test.
func tfChain(tr *translator, op Op, ops ...PExpr) *Binary {
	acc := ops[0]
	for _, o := range ops[1 : len(ops)-1] {
		acc = tr.selfEvident(tfBin(op, acc, o))
	}
	return tfBin(op, acc, ops[len(ops)-1])
}

// tfCase is one fold: n, and the text selfEvident(n) writes ("" for n unchanged, the same node).
type tfCase struct {
	name string
	n    *Binary
	want string
}

// tfRun requires each case's fold.
func tfRun(t *testing.T, tr *translator, cases []tfCase) {
	t.Helper()
	for _, c := range cases {
		got := tr.selfEvident(c.n)
		switch {
		case c.want == "" && got != c.n:
			t.Errorf("%s: folded to %s, want it unchanged", c.name, tfText(got))
		case c.want != "" && tfText(got) != c.want:
			t.Errorf("%s: got %s, want %s", c.name, tfText(got), c.want)
		}
	}
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): a fault-free expression compared with the same one, not a float.
func TestSelfEvidentSelfComparison(t *testing.T) {
	t.Parallel()
	tr, read := tfReads()
	abs := func() PExpr { return &Call{T: tfInt, Fn: BuiltinAbs, Args: []PExpr{tfX}} }
	eq1 := func() *Binary { return tfBin(OpEq, tfX, tfLit(1)) }
	tfRun(t, tr, []tfCase{
		{"== is true", tfBin(OpEq, tfX, tfX), "true"},
		{"!= is false", tfBin(OpNe, tfX, tfX), "false"},
		{"< is false", tfBin(OpLt, tfX, tfX), "false"},
		{"<= is true", tfBin(OpLe, tfX, tfX), "true"},
		{"> is false", tfBin(OpGt, tfX, tfX), "false"},
		{">= is true", tfBin(OpGe, tfX, tfX), "true"},
		{"a local", tfBin(OpEq, tfLocal("n"), tfLocal("n")), "true"},
		{"a field read", tfBin(OpGe, read(0), read(0)), "true"},
		{"a Bool", tfBin(OpNe, tfB, tfB), "false"},
		{"a String", tfBin(OpEq, tfS, tfS), "true"},
		{"a Duration", tfBin(OpLt, tfD, tfD), "false"},
		{"an enum", tfBin(OpEq, tfE, tfE), "true"},
		{"a narrowed optional", tfBin(OpEq, &Unwrap{T: tfInt, X: tfO}, &Unwrap{T: tfInt, X: tfO}), "true"},
		{"a read through an optional step, narrowed", tfBin(OpLe, &Unwrap{T: tfInt, X: read(1)}, &Unwrap{T: tfInt, X: read(1)}), "true"},
		{"two literals", tfBin(OpEq, tfLit(1), tfLit(1)), "true"},
		{"two members", tfBin(OpNe, tfMember(1), tfMember(1)), "false"},
		{"a comparison", tfBin(OpEq, eq1(), eq1()), "true"},
		{"a comparison mirrored", tfBin(OpNe, eq1(), tfBin(OpEq, tfLit(1), tfX)), "false"},
		{"an order mirrored", tfBin(OpEq, tfBin(OpLt, tfX, tfY), tfBin(OpGt, tfY, tfX)), "true"},
		{"a negation", tfBin(OpNe, &Unary{T: tfBool, Op: OpNot, X: tfB}, &Unary{T: tfBool, Op: OpNot, X: tfB}), "false"},
		{"an and", tfBin(OpEq, tfBin(OpAnd, tfB, tfC), tfBin(OpAnd, tfB, tfC)), "true"},
		{"a comparison of floats", tfBin(OpEq, tfBin(OpLt, tfF, tfFloat(1)), tfBin(OpLt, tfF, tfFloat(1))), "true"},
		{"Float not folded", tfBin(OpEq, tfF, tfF), ""},
		{"Float32 not folded", tfBin(OpLt, tfG, tfG), ""},
		{"two parameters", tfBin(OpEq, tfX, tfY), ""},
		{"two locals", tfBin(OpEq, tfLocal("n"), tfLocal("m")), ""},
		{"two literals of different values", tfBin(OpEq, tfLit(1), tfLit(2)), ""},
		{"an optional parameter", tfBin(OpEq, tfO, tfO), ""},
		{"a presence read", tfBin(OpEq, read(2), read(2)), "true"},
		{"a variant test", tfBin(OpNe, tfIs(read(tfShape3), 1), tfIs(read(tfShape3), 1)), "false"},
		{"a presence test of a field", tfBin(OpEq, &IsNone{T: tfBool, X: read(tfOptRecord)}, &IsNone{T: tfBool, X: read(tfOptRecord)}), "true"},
		{"variant tests of other cases", tfBin(OpEq, tfIs(read(tfShape3), 1), tfIs(read(tfShape3), 2)), ""},
		{"a presence test of a method", tfBin(OpEq, &IsNone{T: tfBool, X: read(tfOptMethod)}, &IsNone{T: tfBool, X: read(tfOptMethod)}), "true"},
		{"a precomputed method", tfBin(OpEq, read(tfMethod), read(tfMethod)), "true"},
		{"a precomputed method, narrowed", tfBin(OpGe, &Unwrap{T: tfInt, X: read(tfOptMethod)}, &Unwrap{T: tfInt, X: read(tfOptMethod)}), "true"},
		{"an optional precomputed method", tfBin(OpEq, read(tfOptMethod), read(tfOptMethod)), ""},
		{"two precomputed methods", tfBin(OpEq, read(tfMethod), read(tfOptMethod)), ""},
		{"a built-in call", tfBin(OpEq, abs(), abs()), ""},
		{"arithmetic", tfBin(OpEq, tfBin(OpAdd, tfX, tfLit(1)), tfBin(OpAdd, tfX, tfLit(1))), ""},
		{"a call of an export fn", tfBin(OpEq, &CallFn{T: tfInt}, &CallFn{T: tfInt}), ""},
		{"an if expression", tfBin(OpEq, tfIf(tfB, tfX, tfY), tfIf(tfB, tfX, tfY)), "true"},
		{"an if expression of a comparison", tfBin(OpGe, tfIf(tfBin(OpLt, tfX, tfLit(1)), tfX, tfLit(2)), tfIf(tfBin(OpGt, tfLit(1), tfX), tfX, tfLit(2))), "true"},
		{"a presence test", tfBin(OpNe, tfNone(), tfNone()), "false"},
		{"a comparison of widenings", tfBin(OpEq, tfBin(OpLt, tfWide(), tfFloat(1)), tfBin(OpLt, tfWide(), tfFloat(1))), "true"},
		{"a widening, a float", tfBin(OpEq, tfWide(), tfWide()), ""},
		{"an if expression of a call", tfBin(OpEq, tfIf(tfB, &CallFn{T: tfInt}, tfY), tfIf(tfB, &CallFn{T: tfInt}, tfY)), ""},
		{"an if expression of other branches", tfBin(OpEq, tfIf(tfB, tfX, tfY), tfIf(tfB, tfY, tfX)), ""},
		{"swapped, not mirrored", tfBin(OpEq, tfBin(OpLt, tfX, tfY), tfBin(OpLt, tfY, tfX)), ""},
	})
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): a chain drops an operand the same as an earlier one, fault-free operands between.
func TestSelfEvidentRepeated(t *testing.T) {
	t.Parallel()
	tr, read := tfReads()
	eq := func() *Binary { return tfBin(OpEq, tfX, tfLit(1)) }
	call := func() *Binary { return tfBin(OpEq, &CallFn{T: tfInt}, tfLit(1)) }
	not := func(x PExpr) *Unary { return &Unary{T: tfBool, Op: OpNot, X: x} }
	tfRun(t, tr, []tfCase{
		{"b or b", tfBin(OpOr, tfB, tfB), "b"},
		{"b and b", tfBin(OpAnd, tfB, tfB), "b"},
		{"a comparison", tfBin(OpOr, eq(), eq()), "(== x 1)"},
		{"a comparison mirrored", tfBin(OpAnd, eq(), tfBin(OpEq, tfLit(1), tfX)), "(== x 1)"},
		{"x != 1 or 1 != x", tfBin(OpOr, tfBin(OpNe, tfX, tfLit(1)), tfBin(OpNe, tfLit(1), tfX)), "(!= x 1)"},
		{"a field comparison", tfBin(OpOr, tfBin(OpGt, read(0), tfLit(0)), tfBin(OpGt, read(0), tfLit(0))), "(> read 0)"},
		{"a negation", tfBin(OpOr, not(tfB), not(tfB)), "(not b)"},
		{"across fault-free operands", tfChain(tr, OpOr, tfB, tfC, tfBin(OpLt, tfX, tfY), tfB), "(or (or b c) (< x y))"},
		{"a presence test", tfBin(OpOr, tfNone(), tfNone()), "(none o)"},
		{"across a presence test, a widening and an if", tfChain(tr, OpAnd, tfB, tfNone(), tfBin(OpLt, tfWide(), tfFloat(1)), tfIf(tfC, tfB, tfC), tfB), "(and (and (and b (none o)) (< (Float g) 1)) (if c b c))"},
		{"the inner chain on the right", tfBin(OpOr, tfB, tfBin(OpOr, tfC, tfB)), "(or b c)"},
		{"after a call, kept before it", tfChain(tr, OpAnd, tfB, call(), tfC, tfC), "(and (and b (== fn 1)) c)"},
		{"across a call", tfChain(tr, OpOr, tfB, call(), tfB), ""},
		{"two Bools", tfBin(OpOr, tfB, tfC), ""},
		{"other literals", tfBin(OpOr, eq(), tfBin(OpEq, tfX, tfLit(2))), ""},
		{"0.0 and -0.0", tfBin(OpAnd, tfBin(OpNe, tfF, tfFloat(0)), tfBin(OpNe, tfF, tfFloat(math.Copysign(0, -1)))), ""},
		{"a call", tfBin(OpOr, call(), call()), ""},
		{"a presence read", tfBin(OpOr, read(2), read(2)), "read"},
		{"v is dot or v is dot", tfBin(OpOr, tfIs(read(tfShape3), 0), tfIs(read(tfShape3), 0)), "(is read 0)"},
		{"across a presence read", tfChain(tr, OpOr, tfBin(OpEq, tfX, tfLit(1)), read(tfPresence), tfBin(OpEq, tfX, tfLit(1))), "(or (== x 1) read)"},
		{"pm and pm", tfBin(OpAnd, read(tfBoolMethod), read(tfBoolMethod)), "read"},
		{"pm or pm", tfBin(OpOr, read(tfBoolMethod), read(tfBoolMethod)), "read"},
		{"pm across a Bool", tfChain(tr, OpOr, read(tfBoolMethod), tfB, read(tfBoolMethod)), "(or read b)"},
		{"pm across a call", tfChain(tr, OpOr, read(tfBoolMethod), call(), read(tfBoolMethod)), ""},
		{"pm or not pm", tfBin(OpOr, read(tfBoolMethod), &Unary{T: tfBool, Op: OpNot, X: read(tfBoolMethod)}), "true"},
	})
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): `e or not e` is true, `e and not e` false, e fault-free, written in place of the first.
func TestSelfEvidentNegation(t *testing.T) {
	t.Parallel()
	tr := &translator{}
	not := func(x PExpr) *Unary { return &Unary{T: tfBool, Op: OpNot, X: x} }
	lt := func() *Binary { return tfBin(OpLt, tfX, tfY) }
	call := func() *Binary { return tfBin(OpEq, &CallFn{T: tfInt}, tfLit(1)) }
	tfRun(t, tr, []tfCase{
		{"b or not b", tfBin(OpOr, tfB, not(tfB)), "true"},
		{"not b or b", tfBin(OpOr, not(tfB), tfB), "true"},
		{"b and not b", tfBin(OpAnd, tfB, not(tfB)), "false"},
		{"a comparison", tfBin(OpAnd, not(lt()), tfBin(OpGt, tfY, tfX)), "false"},
		{"across fault-free operands", tfChain(tr, OpOr, tfB, tfC, not(tfB)), "true"},
		{"a presence test", tfBin(OpAnd, tfNone(), not(tfNone())), "false"},
		{"a call before stays, the rest drops", tfChain(tr, OpOr, call(), tfB, not(tfB), call()), "(or (== fn 1) true)"},
		{"across a call", tfChain(tr, OpOr, tfB, call(), not(tfB)), ""},
		{"not of a call", tfBin(OpOr, call(), not(call())), ""},
	})
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): `true or e` is true, `false or e` is e; on the right only for a fault-free e (and alike).
func TestSelfEvidentLiteralOperands(t *testing.T) {
	t.Parallel()
	tr := &translator{}
	call := func() *Binary { return tfBin(OpEq, &CallFn{T: tfInt}, tfLit(1)) }
	tfRun(t, tr, []tfCase{
		{"true or e", tfBin(OpOr, tfTrue, call()), "true"},
		{"false and e", tfBin(OpAnd, tfFalse, call()), "false"},
		{"false or e", tfBin(OpOr, tfFalse, call()), "(== fn 1)"},
		{"true and e", tfBin(OpAnd, tfTrue, call()), "(== fn 1)"},
		{"e or true", tfBin(OpOr, tfB, tfTrue), "true"},
		{"e and false", tfBin(OpAnd, tfB, tfFalse), "false"},
		{"e or false", tfBin(OpOr, tfB, tfFalse), "b"},
		{"e and true", tfBin(OpAnd, tfB, tfTrue), "b"},
		{"true or true", tfBin(OpOr, tfTrue, tfTrue), "true"},
		{"a call or true", tfBin(OpOr, call(), tfTrue), ""},
		{"a call and false", tfBin(OpAnd, call(), tfFalse), ""},
		{"a call and true", tfBin(OpAnd, call(), tfTrue), "(== fn 1)"},
		{"a call or false", tfBin(OpOr, call(), tfFalse), "(== fn 1)"},
		{"true in a chain drops what follows", tfChain(tr, OpOr, call(), tfTrue, tfB), "(or (== fn 1) true)"},
		{"false in a chain", tfChain(tr, OpOr, call(), tfFalse, tfB), "(or (== fn 1) b)"},
	})
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): two comparisons of one plain read whose values cover every value (or, true) or share none (and, false).
func TestSelfEvidentDecidingPair(t *testing.T) {
	t.Parallel()
	tr, read := tfReads()
	str := func(s string) *Lit { return &Lit{T: tfStr, V: &value.Str{V: s, T: types.StringType}} }
	dur := func(ms int64) *Lit { return &Lit{T: tfDur, V: &value.Dur{Ms: ms}} }
	b := func(op Op, x, y PExpr) *Binary { return tfBin(op, x, y) }
	call := func() *Binary { return tfBin(OpEq, &CallFn{T: tfInt}, tfLit(1)) }
	narrowed := func() PExpr { return &Unwrap{T: tfInt, X: tfO} }
	tfRun(t, tr, []tfCase{
		{"x != 1 or x != 2", b(OpOr, b(OpNe, tfX, tfLit(1)), b(OpNe, tfX, tfLit(2))), "true"},
		{"1 != x or 2 != x", b(OpOr, b(OpNe, tfLit(1), tfX), b(OpNe, tfLit(2), tfX)), "true"},
		{"x == 1 and 2 == x", b(OpAnd, b(OpEq, tfX, tfLit(1)), b(OpEq, tfLit(2), tfX)), "false"},
		{"x == 1 or x != 1", b(OpOr, b(OpEq, tfX, tfLit(1)), b(OpNe, tfX, tfLit(1))), "true"},
		{"x > 5 or x < 9", b(OpOr, b(OpGt, tfX, tfLit(5)), b(OpLt, tfX, tfLit(9))), "true"},
		{"x >= 5 or x < 5", b(OpOr, b(OpGe, tfX, tfLit(5)), b(OpLt, tfX, tfLit(5))), "true"},
		{"x > 5 and x < 3", b(OpAnd, b(OpGt, tfX, tfLit(5)), b(OpLt, tfX, tfLit(3))), "false"},
		{"x > 5 and 6 > x", b(OpAnd, b(OpGt, tfX, tfLit(5)), b(OpGt, tfLit(6), tfX)), "false"},
		{"x == 3 and x > 4", b(OpAnd, b(OpEq, tfX, tfLit(3)), b(OpGt, tfX, tfLit(4))), "false"},
		{"x < min or x >= min", b(OpOr, b(OpLt, tfX, tfLit(math.MinInt64)), b(OpGe, tfX, tfLit(math.MinInt64))), "true"},
		{"x > max and x == max", b(OpAnd, b(OpGt, tfX, tfLit(math.MaxInt64)), b(OpEq, tfX, tfLit(math.MaxInt64))), "false"},
		{"a field", b(OpAnd, b(OpEq, read(0), tfLit(1)), b(OpEq, read(0), tfLit(2))), "false"},
		{"a narrowed optional", b(OpOr, b(OpNe, narrowed(), tfLit(1)), b(OpNe, narrowed(), tfLit(2))), "true"},
		{"members by order", b(OpOr, b(OpLe, tfE, tfMember(1)), b(OpGt, tfE, tfMember(0))), "true"},
		{"members, every one", b(OpAnd, b(OpNe, tfE, tfMember(0)), b(OpLt, tfE, tfMember(1))), "false"},
		{"members", b(OpOr, b(OpNe, tfE, tfMember(0)), b(OpNe, tfMember(1), tfE)), "true"},
		{"Bools", b(OpOr, b(OpEq, tfB, tfTrue), b(OpEq, tfB, tfFalse)), "true"},
		{"durations", b(OpOr, b(OpGe, tfD, dur(0)), b(OpLt, tfD, dur(0))), "true"},
		{"strings", b(OpAnd, b(OpEq, tfS, str("a")), b(OpEq, tfS, str("b"))), "false"},
		{"a Float", b(OpOr, b(OpNe, tfF, tfFloat(1)), b(OpNe, tfF, tfFloat(2))), "true"},
		{"f > 5.0 or f < 9.0", b(OpOr, b(OpGt, tfF, tfFloat(5)), b(OpLt, tfF, tfFloat(9))), "true"},
		{"f >= 9.0 and f < 5.0", b(OpAnd, b(OpGe, tfF, tfFloat(9)), b(OpLt, tfF, tfFloat(5))), "false"},
		{"f > 1.0 or 1.0 >= f", b(OpOr, b(OpGt, tfF, tfFloat(1)), b(OpGe, tfFloat(1), tfF)), "true"},
		{"f < 5.0 and f > 5.0", b(OpAnd, b(OpLt, tfF, tfFloat(5)), b(OpGt, tfF, tfFloat(5))), "false"},
		{"f >= 0.0 or f < -0.0", b(OpOr, b(OpGe, tfF, tfFloat(0)), b(OpLt, tfF, tfFloat(math.Copysign(0, -1)))), "true"},
		{"f > 0.0 and f <= -0.0", b(OpAnd, b(OpGt, tfF, tfFloat(0)), b(OpLe, tfF, tfFloat(math.Copysign(0, -1)))), "false"},
		{"f == 1.0 or f != 1.0", b(OpOr, b(OpEq, tfF, tfFloat(1)), b(OpNe, tfF, tfFloat(1))), "true"},
		{"f == 0.0 and f == -0.0", b(OpAnd, b(OpEq, tfF, tfFloat(0)), b(OpEq, tfF, tfFloat(math.Copysign(0, -1)))), ""},
		{"across fault-free operands, the rest dropped", tfChain(tr, OpOr, call(), b(OpNe, tfX, tfLit(1)), tfB, b(OpNe, tfX, tfLit(2)), call()), "(or (== fn 1) true)"},
		{"after fault-free operands", tfChain(tr, OpOr, tfB, b(OpNe, tfX, tfLit(1)), b(OpNe, tfX, tfLit(2))), "true"},
		{"across a call", tfChain(tr, OpOr, b(OpNe, tfX, tfLit(1)), call(), b(OpNe, tfX, tfLit(2))), ""},
		{"x > 5 or x < 3", b(OpOr, b(OpGt, tfX, tfLit(5)), b(OpLt, tfX, tfLit(3))), ""},
		{"x > 5 and x < 9", b(OpAnd, b(OpGt, tfX, tfLit(5)), b(OpLt, tfX, tfLit(9))), ""},
		{"x == 1 or x == 2", b(OpOr, b(OpEq, tfX, tfLit(1)), b(OpEq, tfX, tfLit(2))), ""},
		{"x != 1 and x != 2", b(OpAnd, b(OpNe, tfX, tfLit(1)), b(OpNe, tfX, tfLit(2))), ""},
		{"Float32 by order", b(OpOr, b(OpGt, tfG, tfF32Lit(1)), b(OpLt, tfG, tfF32Lit(2))), "true"},
		{"f > 1.0 or f < 1.0", b(OpOr, b(OpGt, tfF, tfFloat(1)), b(OpLt, tfF, tfFloat(1))), ""},
		{"f <= 5.0 and f >= 5.0", b(OpAnd, b(OpLe, tfF, tfFloat(5)), b(OpGe, tfF, tfFloat(5))), ""},
		{"a widened Float32", b(OpOr, b(OpGt, tfWide(), tfFloat(5)), b(OpLt, tfWide(), tfFloat(9))), ""},
		{"0.0 and -0.0", b(OpOr, b(OpNe, tfF, tfFloat(0)), b(OpNe, tfF, tfFloat(math.Copysign(0, -1)))), ""},
		{"strings ==", b(OpOr, b(OpEq, tfS, str("a")), b(OpEq, tfS, str("b"))), ""},
		{"two reads", b(OpOr, b(OpNe, tfX, tfLit(1)), b(OpNe, tfY, tfLit(2))), ""},
		{"a read against a read", b(OpOr, b(OpNe, tfX, tfY), b(OpNe, tfX, tfLit(2))), ""},
		{"a precomputed method", b(OpOr, b(OpNe, read(tfMethod), tfLit(1)), b(OpNe, read(tfMethod), tfLit(2))), "true"},
		{"pm < 129 or pm >= 59", b(OpOr, b(OpLt, read(tfMethod), tfLit(129)), b(OpGe, read(tfMethod), tfLit(59))), "true"},
		{"pm != 1 and pm == 1", b(OpAnd, b(OpNe, read(tfMethod), tfLit(1)), b(OpEq, read(tfMethod), tfLit(1))), "false"},
		{"pm < 59 or pm >= 129", b(OpOr, b(OpLt, read(tfMethod), tfLit(59)), b(OpGe, read(tfMethod), tfLit(129))), ""},
		{"two precomputed methods", b(OpOr, b(OpNe, read(tfMethod), tfLit(1)), b(OpNe, &Unwrap{T: tfInt, X: read(tfOptMethod)}, tfLit(2))), ""},
		{"around a presence read", tfChain(tr, OpOr, b(OpNe, tfX, tfLit(1)), read(tfPresence), b(OpNe, tfX, tfLit(2))), "true"},
		{"around a variant test", tfChain(tr, OpOr, b(OpNe, tfX, tfLit(1)), tfIs(read(tfShape3), 0), b(OpNe, tfX, tfLit(2))), "true"},
		{"around a presence test", tfChain(tr, OpAnd, b(OpEq, tfX, tfLit(1)), tfNone(), b(OpEq, tfX, tfLit(2))), "false"},
		{"v is dot and v is box", b(OpAnd, tfIs(read(tfShape3), 0), tfIs(read(tfShape3), 1)), "false"},
		{"v is dot or v is box, two cases", b(OpOr, tfIs(read(tfShape2), 0), tfIs(read(tfShape2), 1)), "true"},
		{"v is dot or v is box, three cases", b(OpOr, tfIs(read(tfShape3), 0), tfIs(read(tfShape3), 1)), ""},
		{"two variant reads", b(OpAnd, tfIs(read(tfShape2), 0), tfIs(read(tfShape3), 1)), ""},
		{"an optional", b(OpOr, b(OpNe, tfO, &Wrap{T: tfOptI, X: tfLit(1)}), b(OpNe, tfO, &Wrap{T: tfOptI, X: tfLit(2)})), ""},
	})
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): folds apply innermost first and again over their own result.
func TestSelfEvidentInnermostFirst(t *testing.T) {
	t.Parallel()
	tr := &translator{}
	fold := func(op Op, x, y PExpr) PExpr { return tr.selfEvident(tfBin(op, x, y)) }
	suspect := tfBin(OpOr, fold(OpNe, tfB, fold(OpEq, tfX, tfX)), fold(OpNe, tfB, fold(OpNe, tfY, tfY)))
	twice := tfBin(OpAnd, fold(OpEq, tfB, fold(OpLe, tfX, tfX)), fold(OpEq, tfB, fold(OpGe, tfY, tfY)))
	literals := tfBin(OpOr, fold(OpEq, tfX, tfX), fold(OpEq, tfY, tfY))
	tfRun(t, tr, []tfCase{
		{"a pair over folded operands", suspect, "true"},
		{"repeated over folded operands", twice, "(== b true)"},
		{"two folded literals", literals, "true"},
		{"a literal operand compared", tfBin(OpEq, fold(OpEq, tfX, tfX).(*Lit), tfB), ""},
		{"a comparison of repeated chains", tfBin(OpEq, fold(OpOr, tfB, tfB), tfB), "true"},
	})
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): an assignment of a local to itself, through a narrowing and a wrap, is not written.
func TestSelfEvidentAssignsItself(t *testing.T) {
	t.Parallel()
	p := &LocalRef{T: tfOptI, Name: "p"}
	for _, c := range []struct {
		target string
		value  PExpr
		want   bool
	}{
		{"x", tfLocal("x"), true},
		{"p", p, true},
		{"p", &Wrap{T: tfOptI, X: &Unwrap{T: tfInt, X: p}}, true},
		{"x", tfLocal("y"), false},
		{"x", tfBin(OpAdd, tfLocal("x"), tfLit(1)), false},
	} {
		if got := assignsItself(c.value, c.target); got != c.want {
			t.Errorf("%s = %s: %v, want %v", c.target, tfText(c.value), got, c.want)
		}
	}
}

// tfVar is a local of type ty, declared by decl.
type tfVar struct {
	ty   types.Type
	decl syntax.Node
}

func (v tfVar) Kind() check.ObjKind { return check.ObjLocal }
func (v tfVar) Name() string        { return "v" }
func (v tfVar) Pkg() string         { return "a" }
func (v tfVar) Type() types.Type    { return v.ty }
func (v tfVar) Decl() syntax.Node   { return v.decl }
func (v tfVar) File() *syntax.File  { return nil }
func tfRange(of types.Type) types.Type {
	return &types.Refined{Of: of, Range: &types.Bound{HasHi: true, HiIncluded: true}}
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): a self-assignment is written as its check when its store applies one, the var having
// no written type its value was checked against: a Duration, a sized integer, a range refinement (CONFORMANCE.md §2.3).
func TestSelfEvidentChecksItself(t *testing.T) {
	t.Parallel()
	inferred, written := &syntax.VarStmt{}, &syntax.VarStmt{Type: &syntax.NamedType{}}
	opt := func(ty types.Type) types.Type { return &types.OptionalType{Elem: ty} }
	for _, c := range []struct {
		name string
		v    tfVar
		want bool
	}{
		{"a Duration", tfVar{types.DurationType, inferred}, true},
		{"a UInt16", tfVar{types.UInt16Type, inferred}, true},
		{"a UInt64", tfVar{types.UInt64Type, inferred}, true},
		{"an Int8", tfVar{types.Int8Type, inferred}, true},
		{"a refined Int", tfVar{tfRange(types.IntType), inferred}, true},
		{"a refined Float", tfVar{tfRange(types.FloatType), inferred}, true},
		{"a refined Float32", tfVar{tfRange(types.Float32Type), inferred}, true},
		{"a Duration of a written type", tfVar{types.DurationType, written}, false},
		{"a refined Int of a written type", tfVar{tfRange(types.IntType), written}, false},
		{"an Int", tfVar{types.IntType, inferred}, false},
		{"a Float", tfVar{types.FloatType, inferred}, false},
		{"a Float32", tfVar{types.Float32Type, inferred}, false},
		{"a Bool", tfVar{types.BoolType, inferred}, false},
		{"a String", tfVar{types.StringType, inferred}, false},
		{"an optional Duration", tfVar{opt(types.DurationType), inferred}, true},
		{"an optional UInt8", tfVar{opt(types.UInt8Type), inferred}, true},
		{"an optional Duration of a written type", tfVar{opt(types.DurationType), written}, false},
		{"an optional Int", tfVar{opt(types.IntType), inferred}, false},
		{"a let", tfVar{types.DurationType, &syntax.LetStmt{}}, false},
	} {
		if got := checksItself(c.v); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if !assignChecks(opt(types.DurationType)) || assignChecks(opt(types.IntType)) {
		t.Error("an optional's store checks its value's type")
	}
}

// EVALUATION.md §4.3, CONFORMANCE.md §2.3: a written type's store checks a sized integer, a Float32, a Duration or a
// refinement, an optional's value included (checked when present).
func TestStoreChecksWrittenOptional(t *testing.T) {
	t.Parallel()
	opt := func(ty types.Type) types.Type { return &types.OptionalType{Elem: ty} }
	for _, c := range []struct {
		name string
		ty   types.Type
		want bool
	}{
		{"Duration?", opt(types.DurationType), true},
		{"Int8?", opt(types.Int8Type), true},
		{"Float32?", opt(types.Float32Type), true},
		{"a refined Int?", opt(tfRange(types.IntType)), true},
		{"Int?", opt(types.IntType), false},
		{"Float?", opt(types.FloatType), false},
		{"Bool?", opt(types.BoolType), false},
		{"Duration", types.DurationType, true},
		{"Int", types.IntType, false},
	} {
		if got := storeChecks(c.ty); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// CODEGEN.md §5.10 (GEN-TAUTOLOGY): a chain of N operands folds in at most N²/2 pair checks, twice the operands four times the checks.
func TestSelfEvidentLongChain(t *testing.T) {
	t.Parallel()
	long, short := tfChainPairs(t, tfLongChain), tfChainPairs(t, tfShortChain)
	if limit := tfLongChain * tfLongChain / 2; long > limit {
		t.Errorf("%d operands: %d pair checks, over %d", tfLongChain, long, limit)
	}
	if long < 3*short || long > 5*short {
		t.Errorf("%d pair checks for %d operands, %d for %d: not about N²", long, tfLongChain, short, tfShortChain)
	}
}

// tfChainPairs folds `x == 0 or x == 1 or …` of n operands, built as the parser groups it, where no pair folds, and returns the pair checks made.
func tfChainPairs(t *testing.T, n int) int {
	t.Helper()
	tr := &translator{}
	var acc PExpr = tfBin(OpEq, tfX, tfLit(0))
	for k := 1; k < n; k++ {
		acc = tr.selfEvident(tfBin(OpOr, acc, tfBin(OpEq, tfX, tfLit(int64(k)))))
	}
	if got := len(chainOf(acc, OpOr, nil)); got != n {
		t.Fatalf("%d operands, want %d: no pair of different values decides an or", got, n)
	}
	return tr.pairs
}
