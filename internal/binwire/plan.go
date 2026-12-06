package binwire

import (
	"sync"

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

// storedFn reports an export fn whose results data stores: every one but the translated (WIRE.md §5.11).
func storedFn(fn *ir.ExportFn) bool { return fn.Kind != ir.FnTranslated }

// optionalOf is t's outer `?` and the type under it.
func optionalOf(t *ir.TypeRef) (bool, *ir.TypeRef) {
	if t.Kind == types.Optional && t.Elem != nil {
		return true, t.Elem
	}
	return false, t
}

// planCache holds the plan of each *ir.Record and *ir.Case, computed once per class, behind a mutex.
type planCache struct {
	sync.Mutex
	of map[any]*Plan
}

// plans is the package's plan cache.
var plans = newPlanCache()

func newPlanCache() *planCache { return &planCache{of: map[any]*Plan{}} }

// planOf is the cached plan of class, a *ir.Record or a *ir.Case, with its fields and functions.
func planOf(class any, fields []*ir.Field, fns []*ir.ExportFn) *Plan {
	plans.Lock()
	defer plans.Unlock()
	if p, ok := plans.of[class]; ok {
		return p
	}
	p := PlanOf(fields, fns)
	plans.of[class] = p
	return p
}
