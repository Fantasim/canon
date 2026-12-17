package cppgen

import "github.com/fantasim/canonlang/internal/ir"

var (
	// mirroredOp is each comparison with its operands swapped.
	mirroredOp = map[ir.Op]ir.Op{ir.OpEq: ir.OpEq, ir.OpNe: ir.OpNe, ir.OpLt: ir.OpGt, ir.OpLe: ir.OpGe, ir.OpGt: ir.OpLt, ir.OpGe: ir.OpLe}
	// misjudgedPairs are `x != L && x <= L` (or `x < L⁺`) and `x == L || x > L` (or `x >= L⁺`), by join (DECISIONS 701).
	misjudgedPairs = map[ir.Op]misjudgedRule{
		ir.OpAnd: {eq: ir.OpNe, at: ir.OpLe, past: ir.OpLt},
		ir.OpOr:  {eq: ir.OpEq, at: ir.OpGt, past: ir.OpGe},
	}
)
