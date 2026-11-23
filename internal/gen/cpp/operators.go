package cppgen

import "github.com/fantasim/canonlang/internal/ir"

// The operators and built-ins of the portable subset (CONFORMANCE.md §3).
var (
	opText = map[ir.Op]string{
		ir.OpAnd: "&&", ir.OpOr: "||", ir.OpEq: "==", ir.OpNe: "!=",
		ir.OpLt: "<", ir.OpLe: "<=", ir.OpGt: ">", ir.OpGe: ">=",
	}
	opHelper = map[ir.Op]string{
		ir.OpAdd: "canon::Add", ir.OpSub: "canon::Sub", ir.OpMul: "canon::Mul", ir.OpDiv: "canon::Div", ir.OpMod: "canon::Mod",
	}
	// opHelper32 are the helpers of a binary32 operation (DECISIONS 534 (D-F32ARITH), CONFORMANCE.md §3).
	opHelper32    = map[ir.Op]string{ir.OpAdd: "canon::AddF32", ir.OpSub: "canon::SubF32", ir.OpMul: "canon::MulF32", ir.OpDiv: "canon::DivF32"}
	builtinHelper = map[ir.Builtin]string{
		ir.BuiltinFloat: "canon::IntToFloat", ir.BuiltinInt: "canon::FloatToInt", ir.BuiltinMin: "canon::Min",
		ir.BuiltinMax: "canon::Max", ir.BuiltinAbs: "canon::Abs", ir.BuiltinClamp: "canon::Clamp",
		ir.BuiltinFloor: "canon::FloorFloat", ir.BuiltinCeil: "canon::CeilFloat", ir.BuiltinRound: "canon::RoundFloat",
		ir.BuiltinSqrt: "canon::SqrtFloat", ir.BuiltinPow: "canon::PowFloat",
		ir.BuiltinBitAnd: "canon::BitAnd", ir.BuiltinBitOr: "canon::BitOr", ir.BuiltinBitXor: "canon::BitXor",
		ir.BuiltinBitNot: "canon::BitNot", ir.BuiltinShiftLeft: "canon::ShiftLeft", ir.BuiltinShiftRight: "canon::ShiftRight",
	}
	// nestedBuiltin are the variadic built-ins that nest left to right; the value tells whether the helper's name takes the operand-kind suffix (min and max: MinInt, MinFloat; the bit helpers are Int only) (IMPLEMENTATION-PLAN.md §4.5, STDLIB.md §2.5; ADR-0027 §9).
	nestedBuiltin = map[ir.Builtin]bool{
		ir.BuiltinMin: true, ir.BuiltinMax: true,
		ir.BuiltinBitAnd: false, ir.BuiltinBitOr: false, ir.BuiltinBitXor: false,
	}
)
