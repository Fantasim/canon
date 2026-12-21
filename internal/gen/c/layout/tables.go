package clayout

import "github.com/fantasim/canonlang/internal/types"

// The kinds of a row type's leaves and collections.
var (
	leafKinds = []types.Kind{
		types.Bool, types.Int, types.Float, types.String, types.Duration, types.Enum, types.VariantKind, types.Ref, types.LitUnion,
	}
	collKinds = []types.Kind{types.List, types.Map, types.DepMap, types.Table}
	// unionBases are the bases a literal union's value is a pool string of: its literal, a key, a member's name.
	unionBases = []types.Kind{types.String, types.Ref, types.Enum}
)
