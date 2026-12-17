package binwire

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Slot is one entry of a record's bit area (BINARY.md §4.5): a non-input field or a stored function without parameter.
type Slot struct {
	Field    *ir.Field    // nil for a stored function
	Fn       *ir.ExportFn // nil for a field
	Presence int          // bit index, -1 when not optional
	Value    int          // bit index, -1 when the type (outer ? removed) is not Bool
}

// Plan is a record's or case's bit area: its size in bits, and its slots, the non-input fields in declaration order, then the stored functions without parameters in order (BINARY.md §4.5, BIN-06).
type Plan struct {
	Bits  int
	Slots []Slot
}

// PlanOf is the bit plan of a record or case with these fields and export functions (BINARY.md §4.5): for each slot, a presence bit when it is optional, then a value bit when its type, its outer `?` removed, is Bool.
func PlanOf(fields []*ir.Field, fns []*ir.ExportFn) *Plan {
	p := &Plan{}
	for _, f := range fields {
		if f.Input == nil {
			p.add(Slot{Field: f}, f.Optional, f.Type.Kind == types.Bool)
		}
	}
	for _, fn := range fns {
		if storedFn(fn) && len(fn.Params) == 0 {
			opt, base := optionalOf(&fn.Result)
			p.add(Slot{Fn: fn}, opt, base.Kind == types.Bool)
		}
	}
	return p
}

// add appends s with its bits allocated in order: presence, then value.
func (p *Plan) add(s Slot, optional, isBool bool) {
	s.Presence, s.Value = noBit, noBit
	if optional {
		s.Presence, p.Bits = p.Bits, p.Bits+1
	}
	if isBool {
		s.Value, p.Bits = p.Bits, p.Bits+1
	}
	p.Slots = append(p.Slots, s)
}

// Reads reports a bit area some field or stored result reads a bit of: any bit but an optional Never field's or stored result's presence bit, which only the area's whole check reads (BINARY.md §4.5, §6.3; CODEGEN.md §4.4).
func (p *Plan) Reads() bool {
	return slices.ContainsFunc(p.Slots, func(s Slot) bool { return !s.never() && (s.Presence >= 0 || s.Value >= 0) })
}

// Never are the presence bits of the optional Never fields and stored results, in slot order: each is 0, a 1 refused at the bit area's first byte after absentBit (`neverPresent`, BINARY.md §4.5, §6.3; DECISIONS 690).
func (p *Plan) Never() []int {
	var out []int
	for _, s := range p.Slots {
		if s.never() {
			out = append(out, s.Presence)
		}
	}
	return out
}

// Pairs are the presence and value bit of each optional Bool slot, in slot order, two ints each: the bits absentBit judges, a value bit set while its presence bit is 0 (BINARY.md §4.5, §6.3).
func (p *Plan) Pairs() []int {
	var out []int
	for _, s := range p.Slots {
		if s.Presence >= 0 && s.Value >= 0 {
			out = append(out, s.Presence, s.Value)
		}
	}
	return out
}

// never reports the slot of an optional Never field or stored result, whose presence bit is always 0 (BINARY.md §4.5).
func (s Slot) never() bool {
	if s.Field != nil {
		return s.Field.Optional && s.Field.Type.Kind == types.Never
	}
	opt, base := optionalOf(&s.Fn.Result)
	return opt && base.Kind == types.Never
}

// storedFn reports an export fn whose results data stores: every one but the translated (WIRE.md §5.11).
func storedFn(fn *ir.ExportFn) bool { return fn.Kind != ir.FnTranslated }

// optionalOf is t's outer `?` and the type under it.
func optionalOf(t *ir.TypeRef) (bool, *ir.TypeRef) {
	if t.Kind == types.Optional && t.Elem != nil {
		return true, t.Elem
	}
	return false, t
}

// plans holds the plan of each *ir.Record and *ir.Case one Encode, Limits or Decode call meets, computed once per
// class: the cache dies with the call, so it pins no build's IR.
type plans map[any]*Plan

// of is the plan of class, a *ir.Record or a *ir.Case, with its fields and functions.
func (c plans) of(class any, fields []*ir.Field, fns []*ir.ExportFn) *Plan {
	if p, ok := c[class]; ok {
		return p
	}
	p := PlanOf(fields, fns)
	c[class] = p
	return p
}
