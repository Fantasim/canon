package value_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

type quoter interface{ Quoted() string }

// ERRORS.md §1.3, DECISIONS 31: a key prints by its key type.
func TestKeysPrintByKeyType(t *testing.T) {
	enum := &types.EnumType{Name: "Kind"}
	field := func(ty types.Type) *types.Field { return &types.Field{Name: "id", Type: ty} }
	table := &types.Collection{Name: "t"}
	byString := &types.Collection{KeyedBy: field(types.StringType)}
	byEnum := &types.Collection{KeyedBy: field(enum)}
	byInt := &types.Collection{KeyedBy: field(types.IntType)}
	els := &types.Collection{Name: "els", KeyedBy: field(enum)}
	byRef := &types.Collection{Name: "byRef", KeyedBy: field(&types.RefType{Target: els})}
	byRefTable := &types.Collection{Name: "byRefTable", KeyedBy: field(&types.RefType{Target: table})}
	ref := func(c *types.Collection, k value.Key) quoter {
		return &value.Ref{T: &types.RefType{Target: c}, Key: k}
	}
	cases := []struct {
		name string
		got  quoter
		want string
	}{
		{"a String key", value.KeyArg{Key: value.Key{S: "a"}, Coll: byString}, `"a"`},
		{"a table key", value.KeyArg{Key: value.Key{S: "a"}, Coll: table}, `"a"`},
		{"an enum key", value.KeyArg{Key: value.Key{S: "a"}, Coll: byEnum}, `a`},
		{"an integer key", value.KeyArg{Key: value.Key{I: 3, IsInt: true}, Coll: byInt}, `3`},
		{"a ref target in a table", ref(table, value.Key{S: "a"}), `"a"`},
		{"a ref target by enum", ref(byEnum, value.Key{S: "a"}), `a`},
		{"a key by a ref chain ending in an enum", value.KeyArg{Key: value.Key{S: "a"}, Coll: byRef}, `a`},
		{"a ref target by a ref chain ending in an enum", ref(byRef, value.Key{S: "a"}), `a`},
		{"a key by a ref chain ending in a table", value.KeyArg{Key: value.Key{S: "a"}, Coll: byRefTable}, `"a"`},
		{"a String of ref type to an enum", &value.Str{V: "a", T: &types.RefType{Target: els}}, `a`},
		{"a String of enum type", &value.Str{V: "a", T: enum}, `a`},
		{"a String", &value.Str{V: "a", T: types.StringType}, `"a"`},
	}
	for _, c := range cases {
		if got := c.got.Quoted(); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
