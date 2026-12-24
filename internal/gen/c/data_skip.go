package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The steps over checked bytes (CODEGEN.md §8a.12 CBR-04): no bound is tested.
var (
	//go:embed text/bin/skip.txt
	binSkipText string
	//go:embed text/bin/skip_variant.txt
	binSkipVariantText string
	//go:embed text/bin/skip_union.txt
	binSkipUnionText string
	//go:embed text/bin/skip_case.txt
	binSkipCaseText string
)

// skipSlots writes the steps over a checked record's values before slot upto of plan, p past its bit area.
func (r *reader) skipSlots(w *writer, plan *written, upto int) {
	for _, s := range plan.order[:upto] {
		r.skipOne(w, s)
	}
}

// skipOne writes the step over a checked slot, nothing for one of no byte, one that may be absent when it is there.
func (r *reader) skipOne(w *writer, s binwire.Slot) {
	if s.Value >= 0 || slotType(s).Kind == types.Never {
		return
	}
	depth := 1
	if s.Presence >= 0 {
		depth = nestedDepth
	}
	step := r.skipSlot(depth, s)
	if step == "" || s.Presence < 0 {
		w.write(step)
		return
	}
	w.textf(1, binWhenText, bitText(s.Presence))
	w.write(step)
	w.text(1, blockClose)
}

// skipSlot is the step over a checked slot's own bytes: a method's cells follow no count, a list written as a mask is one varint.
func (r *reader) skipSlot(depth int, s binwire.Slot) string {
	var w writer
	switch {
	case isCells(s):
		r.skipRun(&w, depth, &s.Fn.Result, countText(cellCount(s.Fn)))
	case isMask(s):
		w.text(depth, binSkipVarint)
	default:
		return r.skip(depth, slotType(s))
	}
	return w.String()
}

// skip is the step over a checked value of type t written as its own bytes, "" for one that writes none.
func (r *reader) skip(depth int, t *ir.TypeRef) string {
	write, ok := skips[t.Kind]
	if !ok {
		r.fail(binStemSkip)
		return ""
	}
	var w writer
	write(r, &w, depth, t)
	return w.String()
}

// skipVarint steps over an integer, a Duration, an enum's ordinal.
func skipVarint(_ *reader, w *writer, depth int, _ *ir.TypeRef) { w.text(depth, binSkipVarint) }

// skipBool steps over a byte.
func skipBool(_ *reader, w *writer, depth int, _ *ir.TypeRef) { w.line(depth, binSkipBytesFormat, 1) }

// skipFloat steps over a Float's 8 bytes, a Float32's 4.
func skipFloat(_ *reader, w *writer, depth int, t *ir.TypeRef) {
	w.line(depth, binSkipBytesFormat, width(*t)/bitsPerByte)
}

// skipString steps over a String's length and its bytes.
func skipString(_ *reader, w *writer, depth int, _ *ir.TypeRef) { w.text(depth, binSkipStr) }

// skipRef steps over a ref's key at its chain's leaf.
func skipRef(r *reader, w *writer, depth int, t *ir.TypeRef) {
	k := r.g.keyOf(t)
	w.write(r.skip(depth, &k.wire))
}

// skipUnion steps over a literal union's selector and, for its base, the base.
func skipUnion(r *reader, w *writer, depth int, t *ir.TypeRef) {
	w.textf(depth, binSkipUnionText, r.skip(1, t.Elem))
}

// skipClass steps over a record or a variant through its class's function, one of the cycle being written in a level below; a record that writes no byte has none.
func skipClass(r *reader, w *writer, depth int, t *ir.TypeRef) {
	switch {
	case ir.ZeroSize(t):
	case r.steps.holds(t):
		r.steps.down(w, depth, t.Named)
	default:
		name := r.skipper(t.Named)
		w.line(depth, binSkipCallFormat, name, r.pass(name))
	}
}

// skipDependent steps over a dependent value's tag, then the value of its arm.
func skipDependent(r *reader, w *writer, depth int, t *ir.TypeRef) {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		r.fail(binStemSkip)
		return
	}
	w.textf(depth, binSwitchOpenText, binOrdinalCall)
	for b, br := range dep.Branches {
		w.textf(depth, binSwitchArmText, caseLabels(dep, b))
		w.write(r.skip(depth+1, &br.Type))
		w.lines(depth, binSwitchBreakText)
	}
	w.lines(depth, binSwitchAllText)
}

// skipper is the function stepping over a checked value of class t, written once.
func (r *reader) skipper(t ir.Type) string {
	key := fnKey{word: binStemSkip, of: t}
	if name, ok := r.made[key]; ok {
		return name
	}
	if r.cycles.Recursive(t) {
		name := r.skipCycle(t)
		r.made[key], r.deep[name] = name, true
		return name
	}
	outer := r.steps
	r.steps = nil // a function of its own
	name, source := r.name(binStemSkip+underscore+t.QName()), ""
	r.made[key] = name
	switch x := t.(type) {
	case *ir.Record:
		source = r.skipRecord(name, writtenOf(x.Fields, x.Methods))
	case *ir.Variant:
		source = r.skipVariant(name, x)
	}
	r.steps = outer
	r.fns.blank()
	r.fns.write(source)
	return name
}

// skipRecord is the function name stepping over a record that writes plan.
func (r *reader) skipRecord(name string, plan *written) string {
	var w writer
	r.skipSlots(&w, plan, len(plan.order))
	return fmt.Sprintf(binSkipText, name, areaBytes(plan.Plan), w.String(), r.levelled(name, w.String()))
}

// skipVariant is the function name stepping over variant x.
func (r *reader) skipVariant(name string, x *ir.Variant) string {
	var cases strings.Builder
	for i, c := range x.Cases {
		if !zeroClass(class{of: c}) {
			cases.WriteString(r.skipCase(i, c))
		}
	}
	return fmt.Sprintf(binSkipVariantText, name, cases.String(), r.levelled(name, cases.String()))
}

// skipCase is the arm stepping over the fields of case c, the i-th of its variant.
func (r *reader) skipCase(i int, c *ir.Case) string {
	plan := writtenOf(c.Fields, c.Methods)
	var w writer
	r.skipSlots(&w, plan, len(plan.order))
	return fmt.Sprintf(binSkipCaseText, i, areaBytes(plan.Plan), indented(w.String(), 1))
}

// areaBytes is a bit area's size.
func areaBytes(plan *binwire.Plan) int { return (plan.Bits + bitsPerByte - 1) / bitsPerByte }
