package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// RanksEnum reports an enum a data reader ranks through a table built once, this package's enumRank_<E> or another's rank<Pkg><E>: a @codes one, whose value is its code and not its ordinal, where the ordinals are compared (BINARY.md §5.5, §6.3): the key of a map or a keyed list, the key a looked-up ref's chain ends in, a dependent type's discriminant.
func (pl *GoNamePlan) RanksEnum(e *Enum) bool { return slices.Contains(pl.rankedEnums(), e) }

func (pl *GoNamePlan) rankedEnums() []*Enum {
	if pl.e.Mode != ModeData || pl.ranked != nil {
		return pl.ranked
	}
	pl.ranked = []*Enum{}
	seen := map[*Dependent]bool{}
	for _, v := range pl.emitted {
		pl.rank(v.Type, nil)
	}
	for _, class := range slices.Concat(pl.binRead(), pl.foreign.Read) {
		for _, t := range classRefs(class) {
			walkReadType(t, seen, func(t TypeRef) { pl.rank(t, class) })
		}
	}
	return pl.ranked
}

// rankedKeys are, by kind, the type whose ordinals reading a value of t in class compares, nil for none (DECISIONS 26).
var rankedKeys = map[types.Kind]func(pl *GoNamePlan, t TypeRef, class any) *TypeRef{
	types.Map:    func(_ *GoNamePlan, t TypeRef, _ any) *TypeRef { return t.Key },
	types.DepMap: func(_ *GoNamePlan, t TypeRef, _ any) *TypeRef { return t.Key },
	types.List:   func(_ *GoNamePlan, t TypeRef, _ any) *TypeRef { return keyedType(t) },
	types.Ref: func(pl *GoNamePlan, t TypeRef, class any) *TypeRef {
		if check, _ := pl.RefCheck(t.Ref, class); check == GoRefUnchecked {
			return nil
		}
		return &t
	},
	types.TypeApp: func(_ *GoNamePlan, t TypeRef, _ any) *TypeRef {
		if d, ok := t.Named.(*Dependent); ok {
			return d.Disc
		}
		return nil
	},
}

// rank notes the enum whose ordinals reading a value of t in class compares, its key's at its chain's leaf.
func (pl *GoNamePlan) rank(t TypeRef, class any) {
	f := rankedKeys[t.Kind]
	if f == nil {
		return
	}
	key := f(pl, t, class)
	if key != nil && key.Kind == types.Ref {
		key = RefLeaf(*key).Key
	}
	if key == nil {
		return
	}
	e, ok := key.Named.(*Enum)
	if !ok || key.Kind != types.Enum || e.Codes == nil || slices.Contains(pl.ranked, e) || e.Pkg == pl.p.Name && OpenEnum(pl.p, pl.e, e) {
		return
	}
	pl.ranked = append(pl.ranked, e)
}

// keyedType is the type of the key field of a keyed list of t, nil for any other list.
func keyedType(t TypeRef) *TypeRef {
	if t.KeyedBy == nil || t.Elem == nil {
		return nil
	}
	rec, ok := t.Elem.Named.(*Record)
	if !ok {
		return nil
	}
	i := slices.IndexFunc(rec.Fields, func(f *Field) bool { return slices.Equal(f.WirePath, t.KeyedBy.WirePath) })
	if i < 0 {
		return nil
	}
	return &rec.Fields[i].Type
}
