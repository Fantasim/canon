package cgen

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// constTexts writes a constant's literal by its kind (CODEGEN.md §8a.4 CS-07, CS-08); a kind it lacks (a list or a map, which CS-08 stores) is not written by this generator.
var constTexts = map[types.Kind]func(*gen, *ir.Const) (string, error){
	types.Bool: boolConst, types.Int: intConst, types.Float: floatConst, types.String: stringConst,
	types.LitUnion: stringConst, types.Duration: durationConst, types.Enum: enumConst, types.VariantKind: kindConst,
}
