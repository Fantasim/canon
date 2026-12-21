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
