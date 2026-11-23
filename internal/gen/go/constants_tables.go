package gogen

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The rt helpers of the portable subset by operand kind, Int then Float, Go's native operators and the kinds of a scalar (CONFORMANCE.md §3).
var (
	opHelper  = map[ir.Op]helperPair{ir.OpAdd: {"AddInt", "AddFloat"}, ir.OpSub: {"SubInt", "SubFloat"}, ir.OpMul: {"MulInt", "MulFloat"}, ir.OpDiv: {"DivInt", "DivFloat"}, ir.OpMod: {"ModInt", "ModFloat"}}
	negHelper = helperPair{"NegInt", "NegFloat"}
	// mathHelper are the rt helpers of the math built-ins: sqrt, pow with an Int exponent and the bit functions (STDLIB.md §2.2, §2.5; CONFORMANCE.md §3).
	mathHelper = map[ir.Builtin]helperPair{
		ir.BuiltinSqrt: both("SqrtFloat"), ir.BuiltinPow: both("PowFloat"), ir.BuiltinBitAnd: both("BitAnd"), ir.BuiltinBitOr: both("BitOr"),
		ir.BuiltinBitXor: both("BitXor"), ir.BuiltinBitNot: both("BitNot"), ir.BuiltinShiftLeft: both("ShiftLeft"), ir.BuiltinShiftRight: both("ShiftRight"),
	}
	// leftFold are the built-ins of two or more arguments, nested left to right (IMPLEMENTATION-PLAN.md §4.5, Builtin; CONFORMANCE.md §3).
	leftFold = map[ir.Builtin]bool{ir.BuiltinMin: true, ir.BuiltinMax: true, ir.BuiltinBitAnd: true, ir.BuiltinBitOr: true, ir.BuiltinBitXor: true}
	// opHelper32 and builtinHelper32 are the rt helpers of binary32 operands (DECISIONS 534; CONFORMANCE.md §3).
	opHelper32      = map[ir.Op]string{ir.OpAdd: "AddF32", ir.OpSub: "SubF32", ir.OpMul: "MulF32", ir.OpDiv: "DivF32"}
	builtinHelper32 = map[ir.Builtin]string{ir.BuiltinMin: "MinF32", ir.BuiltinMax: "MaxF32", ir.BuiltinAbs: "AbsF32", ir.BuiltinClamp: "ClampF32"}
	opText          = map[ir.Op]string{ir.OpEq: "==", ir.OpNe: "!=", ir.OpLt: "<", ir.OpLe: "<=", ir.OpGt: ">", ir.OpGe: ">=", ir.OpAnd: "&&", ir.OpOr: "||"}
	scalarKinds     = map[types.Kind]bool{types.Bool: true, types.Int: true, types.Float: true, types.String: true, types.Duration: true, types.Enum: true}
	// goImportNames are the packages a generated file may import, which a local never takes (CODEGEN.md §3.4).
	goImportNames = map[string]bool{
		ir.GoRT: true, jsonPkg: true, fmtPkg: true, iterPkg: true, "os": true, atomicName: true, syncPkg: true,
		timePkg: true, strconvPkg: true, stringsPkg: true, slicesPkg: true, mathPkg: true, regexpPkg: true,
		"embed": true, errorsPkg: true, utf8Pkg: true,
	}
)
