package cgen

import (
	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// constTexts writes a constant's literal by its kind (CODEGEN.md §8a.4 CS-07, CS-08); a kind it lacks (a list or a map, which CS-08 stores) is not written by this generator.
var constTexts = map[types.Kind]func(*gen, *ir.Const) (string, error){
	types.Bool: boolConst, types.Int: intConst, types.Float: floatConst, types.String: stringConst,
	types.LitUnion: stringConst, types.Duration: durationConst, types.Enum: enumConst, types.VariantKind: kindConst,
}

// stepOps render CL-14's read steps, by op: those the forms of a full column take (a literal, a packed or typed code, a base added, a bitmap's bit, a pair's offset and length); no other is rendered yet.
var stepOps = map[clayout.Op]func(*reading, clayout.Step) error{
	clayout.OpLiteral: opLiteral, clayout.OpWindow: opWindow, clayout.OpAdd: opAdd, clayout.OpBit: opBit, clayout.OpPair: opPair,
}

// fixedCTypes are the kinds of one C type and its alignment on LP64 (CS-07, CS-14, CS-20).
var fixedCTypes = map[types.Kind]fixedCType{
	types.Bool: {boolType, 1}, types.String: {strType, alignPointer}, types.LitUnion: {strType, alignPointer},
	types.Duration: {durationType, alignPointer}, types.List: {listType, alignPointer}, types.Table: {listType, alignPointer},
	types.Map: {mapType, alignPointer}, types.DepMap: {mapType, alignPointer},
}

// cTypes are the C types of the getters of named kinds (CS-08, CS-15, CS-20); a kind neither table holds is not written by this generator.
var cTypes map[types.Kind]func(*gen, ir.TypeRef) (string, int, error)

func init() {
	cTypes = map[types.Kind]func(*gen, ir.TypeRef) (string, int, error){
		types.Enum: enumCType, types.VariantKind: kindCType, types.Ref: refCType, types.Record: viewCType, types.Variant: viewCType,
	}
}
