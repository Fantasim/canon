package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// CppDefinable reports whether a declaration of type t can take `@cpp(defines:)` (CODEGEN.md §7.9, DECISIONS 658): an enum or a constant whose type has a C++ literal, the type E8012 `cppDefine` accepts, or the let of a coded stable table (E8012 `definesTable` refuses any other let). The caller passes the type of an enum, a constant or a let only.
func CppDefinable(t types.Type) bool {
	if t == nil {
		return false
	}
	return hasDefineLiteral(t.Base().Kind()) || codedType(t)
}

// hasDefineLiteral reports whether a constant of kind k has a C++ literal a #define can hold: E8012 `cppDefine`'s predicate.
func hasDefineLiteral(k types.Kind) bool {
	return slices.Contains(defineKinds, k)
}
