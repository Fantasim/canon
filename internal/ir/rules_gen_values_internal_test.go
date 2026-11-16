package ir

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// ADR-0027 §17.3, DECISIONS 507, 350: literalHolds remembers a composite found clean per type position, so one list held by a map's keys and by its values is searched at each position: refused at the second, it is still found.
func TestLiteralHoldsMemoIsPerTypePosition(t *testing.T) {
	inner := &value.List{}
	m := &value.Map{Keys: []value.Value{inner}, Vals: []value.Value{inner}}
	keyPos := &TypeRef{Kind: types.List, Elem: &TypeRef{Kind: types.Int}}
	valPos := &TypeRef{Kind: types.List, Elem: &TypeRef{Kind: types.Int}}
	mapType := &TypeRef{Kind: types.Map, Key: keyPos, Elem: valPos}
	cases := []struct {
		name     string
		refusing *TypeRef
		want     bool
	}{
		{"refused at the position met second", valPos, true},
		{"refused at the position met first", keyPos, true},
		{"refused nowhere", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bad := func(at *TypeRef, v value.Value) bool { return v == inner && at == c.refusing }
			if got := literalHolds(mapType, m, bad); got != c.want {
				t.Errorf("literalHolds = %v, want %v", got, c.want)
			}
		})
	}
}
