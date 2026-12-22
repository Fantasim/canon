package cgen

import (
	"strconv"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// constTexts writes a constant's literal by its kind (CODEGEN.md §8a.4 CS-07, CS-08).
var constTexts = map[types.Kind]func(*gen, *ir.Const) (string, error){
	types.Bool: boolConst, types.Int: intConst, types.Float: floatConst, types.String: stringConst,
	types.LitUnion: stringConst, types.Duration: durationConst, types.Enum: enumConst, types.VariantKind: kindConst,
}

// stepOps render CL-14's read steps, by op; the code-to-position's search loop is rendered by its own template (CL-17).
// floatArrays are the array kinds whose elements are float or double literals (CL-12).
var floatArrays = map[clayout.ArrayKind]bool{clayout.ArrayFloat32: true, clayout.ArrayFloat64: true}

var stepOps = map[clayout.Op]func(*reading, clayout.Step) error{
	clayout.OpLiteral: opLiteral, clayout.OpWindow: opWindow, clayout.OpAdd: opAdd, clayout.OpBit: opBit, clayout.OpPair: opPair,
	clayout.OpWord: opWord, clayout.OpRank: opRank, clayout.OpSentinel: opSentinel, clayout.OpDict: opDict,
	clayout.OpEnds: opEnds, clayout.OpCount: opCount,
}

// presenceForms are the forms whose first bit is a cell's presence, or a list's non-empty bit (CL-06, CL-09).
var presenceForms = map[clayout.Form]bool{
	clayout.FormBitmapDense: true, clayout.FormBitmapRank: true, clayout.FormBitmapConstant: true, clayout.FormSparseEnds: true,
}

// The constants stored like a value without a container, and their elements' kinds (CS-08).
var (
	storedConsts = map[types.Kind]bool{types.List: true, types.Map: true}
	leafConst    = map[types.Kind]bool{
		types.Bool: true, types.Int: true, types.Float: true, types.String: true, types.LitUnion: true, types.Duration: true,
		types.Enum: true, types.VariantKind: true, types.Ref: true,
	}
)

// constantForms hold no code: a lookup's cells in them are defined in .gen.c (CS-25; CL-06, CL-09).
var constantForms = map[clayout.Form]bool{clayout.FormConstant: true, clayout.FormEmpty: true}

// containedKinds are the kinds of a value with a container (CS-04, CS-10): records, variants and collections.
var containedKinds = map[types.Kind]bool{
	types.Record: true, types.Variant: true, types.List: true, types.Map: true, types.DepMap: true, types.Table: true,
}

// fixedCTypes are the kinds of one C type and its alignment on LP64 (CS-07, CS-14, CS-20).
var fixedCTypes = map[types.Kind]fixedCType{
	types.Bool: {boolType, 1}, types.String: {strType, alignPointer}, types.LitUnion: {strType, alignPointer},
	types.Duration: {durationType, alignPointer}, types.List: {listType, alignPointer}, types.Table: {listType, alignPointer},
	types.Map: {mapType, alignPointer}, types.DepMap: {mapType, alignPointer},
}

// cTypes are the C types of the getters of named kinds (CS-08, CS-15, CS-20); a kind neither table holds is not written by this generator.
var cTypes map[types.Kind]func(*gen, ir.TypeRef) (string, int, error)

// leafPrints print a driver's leaf expression of each kind in the dump's form (CONFORMANCE.md §9.2; ADR-0030 §7.2 CT-02).
var leafPrints map[types.Kind]func(*driver, *ir.TypeRef, string) string

func init() {
	leafPrints = map[types.Kind]func(*driver, *ir.TypeRef, string) string{
		types.Bool: boolPrint, types.Duration: millisPrint, types.String: strPrint, types.Int: intPrint, types.Float: floatPrint,
		types.Enum: enumPrint, types.Ref: refPrint, types.LitUnion: unionPrint,
	}
	cTypes = map[types.Kind]func(*gen, ir.TypeRef) (string, int, error){
		types.Enum: enumCType, types.VariantKind: kindCType, types.Ref: refCType, types.Record: viewCType, types.Variant: viewCType,
	}
}

// packedKinds are the arrays of packed codes, typed uint64_t past 57 bits (CL-05, CL-12).
var packedKinds = map[clayout.ArrayKind]bool{
	clayout.ArrayCodes: true, clayout.ArrayLengths: true, clayout.ArrayPairOffsets: true, clayout.ArrayPairLengths: true, clayout.ArrayIndex: true,
}

// The texts of C's booleans, as generated code writes them.
var trueText, falseText = strconv.FormatBool(true), strconv.FormatBool(false)
