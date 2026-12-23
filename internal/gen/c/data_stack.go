package cgen

import (
	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
)

// stackOf is the most stack the open of d takes at -O2 or -Os, in bytes, as its header states it (CODEGEN.md §8a.12 CBR-07; TestCBinStack measures it): the open and the runtime below it, then the checks of the deepest row, what each class keeps for its notes included.
func (r *reader) stackOf(d *dataValue) int {
	return binStackOpen + r.stackIn(d.rowType(), map[ir.Type]int{})
}

// stackIn is the most stack the checks of a value of type t take, those of the classes below it included.
func (r *reader) stackIn(t *ir.TypeRef, met map[ir.Type]int) int {
	if t.Named == nil {
		return 0
	}
	if n, ok := met[t.Named]; ok {
		return n
	}
	most, own := 0, r.keeps[t.Named]
	for _, part := range partsOf(t.Named) {
		most = max(most, r.stackIn(part, met))
	}
	if x, ok := t.Named.(*ir.Variant); ok {
		for _, c := range x.Cases {
			own = max(own, r.keeps[c])
		}
	}
	met[t.Named] = binStackLevel + own + most
	return met[t.Named]
}

// deepType reports a type whose values nest past the levels a file may have (BINARY.md §7), whose checks count them.
func deepType(t *ir.TypeRef) bool { return typeDepth(t, map[ir.Type]int{}) > binwire.MaxDepth }

// typeDepth is the most levels a value of type t has, its own one (BINARY.md §7): a class's one more than its deepest field's or stored result's, a dependent's than its deepest arm's; a literal union's base and a ref's key add none.
func typeDepth(t *ir.TypeRef, met map[ir.Type]int) int {
	if t.Named == nil {
		return 1
	}
	if n, ok := met[t.Named]; ok {
		return n
	}
	most := 0
	for _, part := range partsOf(t.Named) {
		most = max(most, typeDepth(part, met))
	}
	met[t.Named] = most + 1
	return most + 1
}
