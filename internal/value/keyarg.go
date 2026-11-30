package value

import "github.com/fantasim/canonlang/internal/types"

// KeyArg is a key of coll as a finding's value argument (ERRORS.md §1.3, DECISIONS 31).
type KeyArg struct {
	Key  Key
	Coll *types.Collection
}

func (a KeyArg) CanonText() string { return a.Key.Text() }

func (a KeyArg) Quoted() string { return keyQuoted(a.Key, a.Coll) }

func keyQuoted(k Key, coll *types.Collection) string {
	if k.IsInt || (coll != nil && coll.KeyedBy != nil && isEnumKey(coll.KeyedBy.Type)) {
		return k.Text()
	}
	return types.QuoteString(k.S)
}

// isEnumKey reports a key type whose chain of ref keys ends in an enum (TYPES.md §9.1).
func isEnumKey(t types.Type) bool {
	for range maxKeyChain {
		if t == nil {
			return false
		}
		switch x := t.Base().(type) {
		case *types.EnumType:
			return true
		case *types.RefType:
			if x.Target == nil || x.Target.KeyedBy == nil {
				return false
			}
			t = x.Target.KeyedBy.Type
		default:
			return false
		}
	}
	return false
}
