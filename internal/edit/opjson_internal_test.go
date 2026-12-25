package edit

import (
	"errors"
	"testing"
)

// API.md E22, E25, E26; DECISIONS 790: an Undo one operation of which has no JSON form is a fault of the compiler, found before
// anything is written; every form an inverse has is printed.
func TestUndoPrints(t *testing.T) {
	set := Operation{Kind: OpSet, Path: "d:a", Value: Source("[1, 2]")}
	for _, op := range []Operation{
		set,
		{Kind: OpSet, Path: "d:a", Value: None{}},
		{Kind: OpReset, Path: "d:a"},
		{Kind: OpAddEntry, Path: "d:m", Key: Source("all"), Value: Source("1")},
		{Kind: OpRename, Path: "d:m[one]", Key: PathKey("two")},
		{Kind: OpRename, Path: "d:m[one]", Key: IntKey(2)},
		{Kind: OpMove, Path: "d:a[1]"},
		{Kind: OpRetire, Path: "d:a.x"},
		{Kind: OpRenameName, Path: "d:a", Name: "b"},
	} {
		if err := undoPrints([]Operation{set, op}); err != nil {
			t.Errorf("API.md E25, %+v: %v", op, err)
		}
	}
	for _, op := range []Operation{
		{Kind: OpRename, Path: "d:m[one]", Key: None{}},
		{Kind: OpRename, Path: "d:m[one]"},
		{Kind: OpSet, Path: "d:a"},
		{Kind: OpSet, Path: "d:a", Value: heldValue{lit: Source("1")}},
	} {
		if err := undoPrints([]Operation{set, op}); !errors.Is(err, ErrInternal) {
			t.Errorf("DECISIONS 790, %+v: %v, want ErrInternal", op, err)
		}
	}
}
