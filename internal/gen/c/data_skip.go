package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The steps over a value (CODEGEN.md §8a.12 CBR-04, DECISIONS 784): none passes end, whatever the bytes a handle names are.
var (
	//go:embed text/bin/skip.txt
	binSkipText string
	//go:embed text/bin/skip_variant.txt
	binSkipVariantText string
	//go:embed text/bin/skip_union.txt
	binSkipUnionText string
	//go:embed text/bin/skip_case.txt
	binSkipCaseText string
	//go:embed text/bin/skip_tag.txt
	binSkipTagText string
)

// leaves is the statement leaving the function being written at an item that does not end by the file's end: r.leave, a trap where it is "".
func (r *reader) leaves() string {
	if r.leave == "" {
		return trapText
	}
	return r.leave
}

// checked is the statement making call, which reads or steps over an item, and leaving where it gives false.
func (r *reader) checked(call string) string { return fmt.Sprintf("if (!%s) %s", call, r.leaves()) }

// passed is checked's of a step over n bytes.
func (r *reader) passed(n string) string {
	return r.checked(fmt.Sprintf(cruntime.BinPassFormat, n))
}

// apart writes a function of its own, whose steps leave it by leave; the one being written goes on after it.
func (r *reader) apart(leave string, write func()) {
	steps, was := r.steps, r.leave
	r.steps, r.leave = nil, leave
	write()
	r.steps, r.leave = steps, was
}

// skipSlots writes the steps over a record's values before slot upto of plan, p past its bit area.
func (r *reader) skipSlots(w *writer, plan *written, upto int) {
	for _, s := range plan.order[:upto] {
		r.skipOne(w, s)
	}
}

// skipOne writes the step over a slot, nothing for one of no byte, one that may be absent when it is there.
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

// skipSlot is the step over a slot's own bytes: a method's cells follow no count, a list written as a mask is one varint.
func (r *reader) skipSlot(depth int, s binwire.Slot) string {
	var w writer
	switch {
	case isCells(s):
		r.skipRun(&w, depth, &s.Fn.Result, countText(cellCount(s.Fn)))
	case isMask(s):
		w.text(depth, r.checked(cruntime.BinPassVarint))
	default:
		return r.skip(depth, slotType(s))
	}
	return w.String()
}

// skip is the step over a value of type t written as its own bytes, "" for one that writes none.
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
func skipVarint(r *reader, w *writer, depth int, _ *ir.TypeRef) {
	w.text(depth, r.checked(cruntime.BinPassVarint))
}

// skipBool steps over a byte.
func skipBool(r *reader, w *writer, depth int, _ *ir.TypeRef) { w.text(depth, r.passed(countText(1))) }

// skipFloat steps over a Float's 8 bytes, a Float32's 4.
func skipFloat(r *reader, w *writer, depth int, t *ir.TypeRef) {
	w.text(depth, r.passed(countText(width(*t)/bitsPerByte)))
}

// skipString steps over a String's length and its bytes.
func skipString(r *reader, w *writer, depth int, _ *ir.TypeRef) {
	w.text(depth, r.checked(cruntime.BinPassStr))
}

// skipRef steps over a ref's key at its chain's leaf.
func skipRef(r *reader, w *writer, depth int, t *ir.TypeRef) {
	k := r.g.keyOf(t)
	w.write(r.skip(depth, &k.wire))
}

// skipUnion steps over a literal union's selector and, for its base, the base.
func skipUnion(r *reader, w *writer, depth int, t *ir.TypeRef) {
	k := fmt.Sprintf(freshFormat, binLocalStem, depth)
	w.textf(depth, binSkipUnionText, k, r.checked(fmt.Sprintf(cruntime.BinNextOrdinalFormat, len(t.Literals)+1, k)), r.skip(nestedDepth, t.Elem))
}

// skipClass steps over a record or a variant through its class's function, one of the cycle being written in a level below; a record that writes no byte has none.
func skipClass(r *reader, w *writer, depth int, t *ir.TypeRef) {
	switch {
	case ir.ZeroSize(t):
	case r.steps.holds(t):
		r.steps.down(w, depth, t.Named)
	default:
		name := r.skipper(t.Named)
		w.text(depth, r.checked(fmt.Sprintf(binSkipCallFormat, name, r.pass(name))))
	}
}

// skipDependent steps over a dependent value's tag, then the value of its arm.
func skipDependent(r *reader, w *writer, depth int, t *ir.TypeRef) {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		r.fail(binStemSkip)
		return
	}
	k := fmt.Sprintf(freshFormat, binLocalStem, depth)
	var arms writer
	for b, br := range dep.Branches {
		arms.textf(1, binSwitchArmText, caseLabels(dep, b))
		arms.write(r.skip(nestedDepth, &br.Type))
		arms.lines(1, binSwitchBreakText)
	}
	arms.lines(1, r.others(dep, true))
	w.textf(depth, binSkipTagText, k, r.checked(fmt.Sprintf(cruntime.BinNextOrdinalFormat, len(dep.ByMember), k)), arms.String())
}

// skipper is the function stepping over a value of class t, false for one that does not end by its end, written once.
func (r *reader) skipper(t ir.Type) string {
	key := fnKey{word: binStemSkip, of: t}
	if name, ok := r.made[key]; ok {
		return name
	}
	if r.cycles.Recursive(t) {
		r.made[key] = r.skipCycle(t)
		return r.made[key]
	}
	name, source := r.name(binStemSkip+underscore+t.QName()), ""
	r.made[key] = name
	r.apart(binLeaveFalse, func() {
		switch x := t.(type) {
		case *ir.Record:
			source = r.skipRecord(name, writtenOf(x.Fields, x.Methods))
		case *ir.Variant:
			source = r.skipVariant(name, x)
		}
	})
	r.fns.blank()
	r.fns.write(source)
	return name
}

// skipRecord is the function name stepping over a record that writes plan.
func (r *reader) skipRecord(name string, plan *written) string {
	body := r.skipPlan(plan)
	return fmt.Sprintf(binSkipText, name, r.levelled(name, body), body)
}

// skipPlan is the steps over a bit area and the values after it.
func (r *reader) skipPlan(plan *written) string {
	var w writer
	r.skipSlots(&w, plan, len(plan.order))
	return r.passArea(areaBytes(plan.Plan), w.String()) + w.String()
}

// skipVariant is the function name stepping over variant x.
func (r *reader) skipVariant(name string, x *ir.Variant) string {
	var cases strings.Builder
	for i, c := range x.Cases {
		if !zeroClass(class{of: c}) {
			cases.WriteString(r.skipCase(i, c))
		}
	}
	return fmt.Sprintf(binSkipVariantText, name, r.levelled(name, cases.String()+binEndVar), len(x.Cases), cases.String())
}

// skipCase is the arm stepping over the fields of case c, the i-th of its variant.
func (r *reader) skipCase(i int, c *ir.Case) string {
	return fmt.Sprintf(binSkipCaseText, i, indented(r.skipPlan(writtenOf(c.Fields, c.Methods)), 1))
}

// passArea is the step over a bit area of n bytes, "" for none, its first one kept for a body that reads it.
func (r *reader) passArea(n int, body string) string {
	if n == 0 {
		return ""
	}
	step := indent + r.passed(countText(n)) + newline
	if _, names := usedIn(body, binBitsParameter); names == "" {
		return step
	}
	return binBitsHere + step
}

// areaBytes is a bit area's size.
func areaBytes(plan *binwire.Plan) int { return (plan.Bits + bitsPerByte - 1) / bitsPerByte }
