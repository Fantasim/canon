package benchkit

import "github.com/fantasim/canonlang/internal/types"

// The column kinds of the scalar types (a kind not listed holds integers), and the scalar kinds themselves.
var (
	kindColumns = map[types.Kind]colKind{types.Float: colFloat, types.String: colString}
	scalarKinds = []types.Kind{types.Int, types.Bool, types.Float, types.String, types.Duration, types.Enum, types.Ref}
)
