package cgen

import (
	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
)

// stackOf is the most stack the open of d takes at -O2 or -Os on a reference row, in bytes, as its header states it (CODEGEN.md §8a.12 CBR-07; TestCBinStack measures it): the open and the runtime below it, then the functions checking the deepest row, one inside another.
func (r *reader) stackOf(d *dataValue) int {
	return binStackOpen + r.stackIn(d.rowType(), map[ir.Type]int{})
}

// stackIn is the most stack the functions checking a value of type t take, those of the classes below it included: a class's own, and for a variant the one that calls its case's.
func (r *reader) stackIn(t *ir.TypeRef, met map[ir.Type]int) int {
	if t.Named == nil {
		return 0
	}
	if n, ok := met[t.Named]; ok {
		return n
	}
	most := 0
	if x, ok := t.Named.(*ir.Variant); ok {
		for _, c := range x.Cases {
			most = max(most, r.frames[x.QName()+qnameSep+c.Name]+r.stackUnder(classParts(c.Fields, c.Methods), met))
		}
		most += binStackLevel
	} else {
		most = r.frames[t.Named.QName()] + r.stackUnder(partsOf(t.Named), met)
	}
	met[t.Named] = most
	return most
}

// stackUnder is stackIn of the one of parts that takes the most.
func (r *reader) stackUnder(parts []*ir.TypeRef, met map[ir.Type]int) int {
	most := 0
	for _, part := range parts {
		most = max(most, r.stackIn(part, met))
	}
	return most
}

// frame is the most stack the functions checking a class take beside those they call: a level each, two for one cut into parts, and what it keeps for its notes twice, a compiler holding its words in places of their own beside the array.
func frame(words, places int, cut bool) int {
	n := binStackLevel
	if cut {
		n += binStackLevel
	}
	return n + binStackCopies*(binWordBytes*words+binPlaceBytes*places)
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
