package gogen

import (
	_ "embed"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

//go:embed runtime/rt.go.txt
var rtText string

//go:embed runtime/bin.go.txt
var binRTText string

// helperOrder is the order a file with decoders writes its helpers in, jsonRowID after them.
var helperOrder = []string{helperObject, helperKeys, helperNeed, helperMay, helperCell, helperRead, helperInt, helperSlot, helperSame}

// uintAligns is the alignment of each position type an enum or id struct holds (smallestUint; CODEGEN.md §5.2, §6.1).
var uintAligns = map[string]int{goUint8: alignByte, goUint16: alignQuarter, goUint32: alignHalf}

// alignKinds is the alignment of goType's form of each kind that is not a pointer's (CODEGEN.md §6.1, DECISIONS 628); alignOf takes a ref's from its key.
var alignKinds = map[types.Kind]func(*gen, ir.TypeRef) int{
	types.Bool: boolAlign, types.Int: widthAlign, types.Float: widthAlign, types.Enum: (*gen).enumAlign, types.VariantKind: (*gen).kindAlign,
}
