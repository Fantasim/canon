package tsgen

import "github.com/fantasim/canonlang/internal/ir"

// builtinMath are the helper units of sqrt, pow with an Int exponent and the bit functions (STDLIB.md §2.2, §2.5; CODEGEN.md §8.2), whatever the operand kind.
var builtinMath = map[ir.Builtin]string{
	ir.BuiltinSqrt: "canonSqrt", ir.BuiltinPow: "canonPow",
	ir.BuiltinBitAnd: "canonBitAnd", ir.BuiltinBitOr: "canonBitOr", ir.BuiltinBitXor: "canonBitXor", ir.BuiltinBitNot: "canonBitNot",
	ir.BuiltinShiftLeft: "canonShiftLeft", ir.BuiltinShiftRight: "canonShiftRight",
}

// bitOperators are JavaScript's operators of the bit functions, written where the bounds prove int32 operands (CONFORMANCE.md §4, Bit functions).
var bitOperators = map[ir.Builtin]string{
	ir.BuiltinBitAnd: "&", ir.BuiltinBitOr: "|", ir.BuiltinBitXor: "^", ir.BuiltinBitNot: "~",
	ir.BuiltinShiftLeft: "<<", ir.BuiltinShiftRight: ">>",
}
