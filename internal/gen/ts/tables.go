package tsgen

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// kindNames name a kind in a message.
var kindNames = [...]string{
	types.Bool: kindBoolName, types.Int: "Int", types.Float: "Float", types.String: kindStringName, types.Duration: kindDurationName,
	types.Enum: "enum", types.Record: "record", types.Variant: "variant", types.Case: kindCaseName, types.VariantKind: "variant kind",
	types.Optional: "optional", types.List: "list", types.Map: "map", types.DepMap: "dependent map", types.Table: "table",
	types.Ref: "ref", types.LitUnion: "literal union", types.Never: "Never", types.Range: "Range", types.Func: "function",
	types.TypeApp: "dependent type",
}

// alwaysUnits are the helper units every file holds (CODEGEN.md §8.2).
var alwaysUnits = []string{canonEvalErrorName, canonTableInterface}

// nativeOps are the operators TypeScript runs natively (CONFORMANCE.md §3).
var nativeOps = map[ir.Op]string{
	ir.OpEq: "===", ir.OpNe: "!==", ir.OpLt: "<", ir.OpLe: "<=", ir.OpGt: ">", ir.OpGe: ">=", ir.OpAnd: "&&", ir.OpOr: "||",
}

// intOps are the checked helpers of Int and Duration arithmetic; floatOps the operators of Float arithmetic.
var (
	intOps = map[ir.Op]string{
		ir.OpAdd: "canonAdd", ir.OpSub: "canonSub", ir.OpMul: "canonMul", ir.OpDiv: "canonDiv", ir.OpMod: "canonMod",
	}
	floatOps = map[ir.Op]string{ir.OpAdd: "+", ir.OpSub: "-", ir.OpMul: "*", ir.OpDiv: "/", ir.OpMod: "%"}
)

// builtinInt and builtinFloat are the helpers of the built-in functions by operand kind; min and max on integers are Math's.
var (
	builtinInt = map[ir.Builtin]string{
		ir.BuiltinMin: mathMin, ir.BuiltinMax: mathMax, ir.BuiltinAbs: "canonAbs", ir.BuiltinClamp: "canonClamp",
		ir.BuiltinFloor: "canonFloor", ir.BuiltinCeil: "canonCeil", ir.BuiltinRound: "canonRound", ir.BuiltinInt: "canonToInt",
	}
	builtinFloat = map[ir.Builtin]string{ir.BuiltinMin: "canonMinF", ir.BuiltinMax: "canonMaxF", ir.BuiltinClamp: "canonClampF"}
)

// reservedWords are the names a top-level binding or a parameter may not take (CODEGEN.md §3.4): stage E's list.
var reservedWords = ir.TSReservedWords()

// need is how a field's key is read: as is, as a required one (absent is `missing`, null is `null`), or as one a default stands in for when absent (null is `null`) (WIRE.md §5.4, §5.5; CODEGEN.md §5.13).
type need int

// binKinds read a value of each kind written as its own bytes (BINARY.md §4; DECISIONS 26): nil has no binary form in a data-mode file.
var binKinds [types.Error + 1]func(*gen, ir.TypeRef, binSite) binCode

func init() {
	binKinds = [types.Error + 1]func(*gen, ir.TypeRef, binSite) binCode{
		types.Bool: binBool, types.Int: binInteger, types.Float: binFloat, types.String: binString,
		types.Duration: binDuration, types.Enum: binEnum, types.Record: binClassValue, types.Variant: binClassValue,
		types.Case: binCase, types.Optional: binOptional, types.List: binList, types.Map: binMapValue,
		types.DepMap: binMapValue, types.Table: binNestedTable, types.Ref: binRef, types.LitUnion: binUnion,
		types.TypeApp: binDependent,
	}
}

// binScalarReads are the reads of the kinds written as one item, their refinement aside: a Bool outside a bit set, a String, a Duration (BINARY.md §4.1).
var binScalarReads = [types.Error + 1]string{types.Bool: "binByte01($c)", types.String: "binStr($c)", types.Duration: "binDur($c)"}

// binElemReads are the reads of n list elements whose kind writes them as bits: a bit set of Bools, judged by its record at the set's first byte when it holds one and an argument of its type reads none, and a presence bit set then each present value, at the list's level when it is of no byte (BINARY.md §4.7, §6.3, §7); any other is binEachFormat.
var binElemReads = map[types.Kind]string{types.Bool: "binBools($c, %s, %s)", types.Optional: "binOpts($c, %s, %s%s)"}

// binaryAPI are the exported binary units a data-mode file with a table or keyed list holds for its callers (CODEGEN.md §8.3).
var binaryAPI = []string{canonDataName, canonHeadSizeName, canonFetchHeadName}
