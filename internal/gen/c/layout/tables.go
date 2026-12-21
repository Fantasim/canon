package clayout

import "github.com/fantasim/canonlang/internal/types"

// The kinds of a row type's leaves and collections.
var (
	leafKinds = []types.Kind{
		types.Bool, types.Int, types.Float, types.String, types.Duration, types.Enum, types.VariantKind, types.Ref, types.LitUnion,
	}
	collKinds = []types.Kind{types.List, types.Map, types.DepMap, types.Table}
	// unionBases are the bases a literal union's value has a wire string over: a literal, a member, a key.
	unionBases = []types.Kind{types.String, types.Ref, types.Enum}
)

// What a column's getter reads, by its role (ElemCode: by its cells) and by its cells.
var (
	roleElems = [...]Elem{RolePresence: ElemBool, RoleRetired: ElemBool, RoleEnds: ElemEnds, RoleRow: ElemRow, RoleWire: ElemCode, RoleDefine: ElemCode}
	kindElems = [...]Elem{CellCode: ElemCode, CellFloat32: ElemFloat32, CellFloat64: ElemFloat, CellString: ElemString}
	// literalCodings are the codings the constant forms take, by cells (CL-06, CL-16).
	literalCodings = [...]Coding{CellCode: CodingFOR, CellFloat32: CodingRaw, CellFloat64: CodingRaw, CellString: CodingLengths}
)

// The forms with a presence bitmap, the arrays packed (Words: past 57 bits), and the names of dictionaries.
var (
	bitmapForms = [formCount]bool{FormBitmapDense: true, FormBitmapRank: true, FormBitmapConstant: true}
	packedKinds = [arrayKindCount]bool{ArrayCodes: true, ArrayLengths: true, ArrayPairOffsets: true, ArrayPairLengths: true, ArrayIndex: true}
	dictNames   = [arrayKindCount]string{ArrayDict: nameDict, ArrayFloat32: nameDict, ArrayFloat64: nameDict, ArrayPairOffsets: namePairOff, ArrayPairLengths: namePairLen}
	// basedLookups are the lookup forms whose record line holds a base even with no index array (CL-22).
	basedLookups = [formCount]bool{FormDirect: true, FormOffset: true, FormSearch: true}
)

// reads is the step table (CL-14), every entry at most three dependent loads and one population count, no
// loop: the code-to-position's search form is the one exception (CL-17). A coded ref then reads its target's
// code table (CL-18), whose one-entry form is a width-0 literal rendered as its base; a mask's count is its Len.
var reads = []Read{
	{FormConstant, CodingFOR, ElemCode, []Step{{OpLiteral, ArrayCodes, AtRow}}},
	{FormDense, CodingFOR, ElemCode, []Step{{OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}}},
	{FormDense, CodingDict, ElemCode, []Step{{OpWindow, ArrayCodes, AtRow}, {OpDict, ArrayDict, AtCode}}},
	{FormSentinel, CodingFOR, ElemCode, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpAdd, ArrayCodes, AtCode}}},
	{FormSentinel, CodingDict, ElemCode, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpDict, ArrayDict, AtCode}}},
	{FormBitmapDense, CodingFOR, ElemCode, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapDense, CodingDict, ElemCode, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpDict, ArrayDict, AtCode}}},
	{FormBitmapRank, CodingFOR, ElemCode, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapRank, CodingDict, ElemCode, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpDict, ArrayDict, AtCode}}},
	{FormBitmapConstant, CodingFOR, ElemCode, []Step{{OpBit, ArrayBitmap, AtRow}, {OpLiteral, ArrayCodes, AtRow}}},
	{FormConstant, CodingFOR, ElemBool, []Step{{OpLiteral, ArrayCodes, AtRow}}},
	{FormDense, CodingFOR, ElemBool, []Step{{OpBit, ArrayBitmap, AtRow}, {OpAdd, ArrayBitmap, AtCode}}},
	{FormSentinel, CodingFOR, ElemBool, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapDense, CodingFOR, ElemBool, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapRank, CodingFOR, ElemBool, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapConstant, CodingFOR, ElemBool, []Step{{OpBit, ArrayBitmap, AtRow}, {OpLiteral, ArrayCodes, AtRow}}},
	{FormConstant, CodingFOR, ElemRow, []Step{{OpLiteral, ArrayCodes, AtRow}}},
	{FormDense, CodingIdentity, ElemRow, []Step{{OpAdd, ArrayCodes, AtRow}}},
	{FormDense, CodingFOR, ElemRow, []Step{{OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}}},
	{FormSentinel, CodingFOR, ElemRow, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapDense, CodingIdentity, ElemRow, []Step{{OpBit, ArrayBitmap, AtRow}, {OpAdd, ArrayCodes, AtRow}}},
	{FormBitmapDense, CodingFOR, ElemRow, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapRank, CodingIdentity, ElemRow, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpAdd, ArrayCodes, AtRank}}},
	{FormBitmapRank, CodingFOR, ElemRow, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpAdd, ArrayCodes, AtCode}}},
	{FormBitmapConstant, CodingFOR, ElemRow, []Step{{OpBit, ArrayBitmap, AtRow}, {OpLiteral, ArrayCodes, AtRow}}},
	{FormConstant, CodingRaw, ElemFloat, []Step{{OpLiteral, ArrayFloat64, AtRow}}},
	{FormDense, CodingRaw, ElemFloat, []Step{{OpWord, ArrayFloat64, AtRow}}},
	{FormDense, CodingFloatDict, ElemFloat, []Step{{OpWindow, ArrayCodes, AtRow}, {OpWord, ArrayFloat64, AtCode}}},
	{FormSentinel, CodingFloatDict, ElemFloat, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpWord, ArrayFloat64, AtCode}}},
	{FormBitmapDense, CodingRaw, ElemFloat, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWord, ArrayFloat64, AtRow}}},
	{FormBitmapDense, CodingFloatDict, ElemFloat, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpWord, ArrayFloat64, AtCode}}},
	{FormBitmapRank, CodingRaw, ElemFloat, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWord, ArrayFloat64, AtRank}}},
	{FormBitmapRank, CodingFloatDict, ElemFloat, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpWord, ArrayFloat64, AtCode}}},
	{FormBitmapConstant, CodingRaw, ElemFloat, []Step{{OpBit, ArrayBitmap, AtRow}, {OpLiteral, ArrayFloat64, AtRow}}},
	{FormConstant, CodingRaw, ElemFloat32, []Step{{OpLiteral, ArrayFloat32, AtRow}}},
	{FormDense, CodingRaw, ElemFloat32, []Step{{OpWord, ArrayFloat32, AtRow}}},
	{FormDense, CodingFloatDict, ElemFloat32, []Step{{OpWindow, ArrayCodes, AtRow}, {OpWord, ArrayFloat32, AtCode}}},
	{FormSentinel, CodingFloatDict, ElemFloat32, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpWord, ArrayFloat32, AtCode}}},
	{FormBitmapDense, CodingRaw, ElemFloat32, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWord, ArrayFloat32, AtRow}}},
	{FormBitmapDense, CodingFloatDict, ElemFloat32, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpWord, ArrayFloat32, AtCode}}},
	{FormBitmapRank, CodingRaw, ElemFloat32, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWord, ArrayFloat32, AtRank}}},
	{FormBitmapRank, CodingFloatDict, ElemFloat32, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpWord, ArrayFloat32, AtCode}}},
	{FormBitmapConstant, CodingRaw, ElemFloat32, []Step{{OpBit, ArrayBitmap, AtRow}, {OpLiteral, ArrayFloat32, AtRow}}},
	{FormConstant, CodingLengths, ElemString, []Step{{OpLiteral, ArrayCodes, AtRow}, {OpLiteral, ArrayLengths, AtRow}}},
	{FormDense, CodingLengths, ElemString, []Step{{OpWindow, ArrayCodes, AtRow}, {OpWindow, ArrayLengths, AtRow}, {OpAdd, ArrayLengths, AtCode}}},
	{FormDense, CodingPairs, ElemString, []Step{{OpWindow, ArrayCodes, AtRow}, {OpPair, ArrayPairOffsets, AtCode}}},
	{FormSentinel, CodingLengths, ElemString, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpWindow, ArrayLengths, AtRow}, {OpAdd, ArrayLengths, AtCode}}},
	{FormSentinel, CodingPairs, ElemString, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpPair, ArrayPairOffsets, AtCode}}},
	{FormBitmapDense, CodingLengths, ElemString, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpWindow, ArrayLengths, AtRow}, {OpAdd, ArrayLengths, AtCode}}},
	{FormBitmapDense, CodingPairs, ElemString, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpPair, ArrayPairOffsets, AtCode}}},
	{FormBitmapRank, CodingLengths, ElemString, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpWindow, ArrayLengths, AtRank}, {OpAdd, ArrayLengths, AtCode}}},
	{FormBitmapRank, CodingPairs, ElemString, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpPair, ArrayPairOffsets, AtCode}}},
	{FormBitmapConstant, CodingLengths, ElemString, []Step{{OpBit, ArrayBitmap, AtRow}, {OpLiteral, ArrayCodes, AtRow}, {OpLiteral, ArrayLengths, AtRow}}},
	{FormConstant, CodingFOR, ElemMask, []Step{{OpLiteral, ArrayCodes, AtRow}, {OpCount, ArrayCodes, AtCode}}},
	{FormDense, CodingFOR, ElemMask, []Step{{OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}, {OpCount, ArrayCodes, AtCode}}},
	{FormDense, CodingDict, ElemMask, []Step{{OpWindow, ArrayCodes, AtRow}, {OpDict, ArrayDict, AtCode}, {OpCount, ArrayCodes, AtCode}}},
	{FormConstant, CodingFOR, ElemCodedRef, []Step{{OpLiteral, ArrayCodes, AtRow}, {OpWindow, ArrayCodeTable, AtCode}, {OpAdd, ArrayCodeTable, AtCode}}},
	{FormDense, CodingFOR, ElemCodedRef, []Step{{OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}, {OpWindow, ArrayCodeTable, AtCode}, {OpAdd, ArrayCodeTable, AtCode}}},
	{FormSentinel, CodingFOR, ElemCodedRef, []Step{{OpWindow, ArrayCodes, AtRow}, {OpSentinel, ArrayCodes, AtCode}, {OpAdd, ArrayCodes, AtCode}, {OpWindow, ArrayCodeTable, AtCode}, {OpAdd, ArrayCodeTable, AtCode}}},
	{FormBitmapDense, CodingFOR, ElemCodedRef, []Step{{OpBit, ArrayBitmap, AtRow}, {OpWindow, ArrayCodes, AtRow}, {OpAdd, ArrayCodes, AtCode}, {OpWindow, ArrayCodeTable, AtCode}, {OpAdd, ArrayCodeTable, AtCode}}},
	{FormBitmapRank, CodingFOR, ElemCodedRef, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpWindow, ArrayCodes, AtRank}, {OpAdd, ArrayCodes, AtCode}, {OpWindow, ArrayCodeTable, AtCode}, {OpAdd, ArrayCodeTable, AtCode}}},
	{FormBitmapConstant, CodingFOR, ElemCodedRef, []Step{{OpBit, ArrayBitmap, AtRow}, {OpLiteral, ArrayCodes, AtRow}, {OpWindow, ArrayCodeTable, AtCode}, {OpAdd, ArrayCodeTable, AtCode}}},
	{FormEmpty, CodingFOR, ElemEnds, []Step{{OpLiteral, ArrayCodes, AtRow}}},
	{FormEnds, CodingFOR, ElemEnds, []Step{{OpEnds, ArrayCodes, AtRow}}},
	{FormSparseEnds, CodingFOR, ElemEnds, []Step{{OpBit, ArrayBitmap, AtRow}, {OpRank, ArrayRank, AtRow}, {OpEnds, ArrayCodes, AtRank}}},
	{FormOffset, CodingFOR, ElemPosition, []Step{{OpAdd, ArrayCodes, AtArg}}},
	{FormDirect, CodingFOR, ElemPosition, []Step{{OpWindow, ArrayIndex, AtArg}}},
	{FormSearch, CodingFOR, ElemPosition, []Step{{OpSearch, ArrayCodes, AtArg}}},
}
