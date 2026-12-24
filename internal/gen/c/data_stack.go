package cgen

import (
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// stackOf is the most stack the open of d takes at -O2 or -Os on a reference row, in bytes, as its header states it (CODEGEN.md §8a.12 CBR-07; TestCBinStack measures it): the open and the runtime below it, then the functions checking the deepest row, one inside another.
func (r *reader) stackOf(d *dataValue) int {
	return cruntime.BinStackOpen + r.stackIn(d.rowType(), map[ir.Type]int{})
}

// stackIn is the most stack the functions checking a value of type t take, those of the classes below it included: a class's own, and for a variant the one that calls its case's; a collection's those of what it holds.
func (r *reader) stackIn(t *ir.TypeRef, met map[ir.Type]int) int {
	if classOf(t) == nil {
		return r.stackUnder(inner(t), met)
	}
	if n, ok := met[t.Named]; ok {
		return n
	}
	if r.recursive(t) {
		return r.stackCycle(t.Named, met)
	}
	most := 0
	if x, ok := t.Named.(*ir.Variant); ok {
		for _, c := range x.Cases {
			most = max(most, r.frames[x.QName()+qnameSep+c.Name]+r.stackUnder(classParts(c.Fields, c.Methods), met))
		}
		most += cruntime.BinStackLevel
	} else {
		most = r.frames[t.Named.QName()] + r.stackUnder(partsOf(t.Named), met)
	}
	met[t.Named] = most
	return most
}

// stackCycle is stackIn of recursive class t, however deep its values nest: the loop over its cycle's steps, then the step that takes the most with what it calls, a value of the cycle itself being a level of the scratch.
func (r *reader) stackCycle(t ir.Type, met map[ir.Type]int) int {
	most, st := 0, &steps{cycle: &cycle{classes: r.cycleOf(t)}}
	for _, c := range st.cycle.classes {
		parts := slices.DeleteFunc(classParts(c.class.fields, c.class.fns), st.holds)
		if x, ok := c.of.(*ir.Variant); ok {
			most = max(most, r.stackBeside(st.cycle, x, met))
		}
		most = max(most, r.frames[c.class.qname]+r.stackUnder(parts, met))
	}
	met[t] = cruntime.BinStackLevel + most
	return met[t]
}

// stackBeside is stackIn of the one of variant x's cases outside its cycle that takes the most, checked by a function of its own.
func (r *reader) stackBeside(cy *cycle, x *ir.Variant, met map[ir.Type]int) int {
	most := 0
	for _, c := range x.Cases {
		if cy.index(c) < 0 {
			most = max(most, cruntime.BinStackLevel+r.frames[x.QName()+qnameSep+c.Name]+r.stackUnder(classParts(c.Fields, c.Methods), met))
		}
	}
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

// frameBytes is the most stack the functions checking j's class take beside those they call: a level each, two for one cut into parts, the words it keeps for its notes twice, a compiler holding them in places of their own beside the array, its key sets, and what each loop inside another keeps.
func frameBytes(j *judging, words int, cut bool) int {
	n := cruntime.BinStackLevel + cruntime.BinStackLoop*j.deepest
	if cut {
		n += cruntime.BinStackLevel
	}
	return n + cruntime.BinStackCopies*binWordBytes*words + j.sets
}

// deepType reports a type whose values nest past the levels a file may have (BINARY.md §7), whose checks count them.
func deepType(t *ir.TypeRef) bool { return typeDepth(t, map[ir.Type]int{}) > binwire.MaxDepth }

// typeDepth is the most levels a value of type t has, its own one (BINARY.md §7): one more than the deepest value it holds; an optional's value, a literal union's base and a ref's key add none.
func typeDepth(t *ir.TypeRef, met map[ir.Type]int) int {
	if n, ok := met[t.Named]; ok && t.Named != nil {
		return n
	}
	if classOf(t) != nil {
		met[t.Named] = binwire.MaxDepth // a value met again below itself nests past any bound
	}
	most := 0
	for _, part := range inner(t) {
		most = max(most, typeDepth(part, met))
	}
	if t.Kind == types.Optional || t.Kind == types.LitUnion {
		return most
	}
	if t.Named != nil {
		met[t.Named] = most + 1
	}
	return most + 1
}
