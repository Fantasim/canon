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
func (r *reader) skipSlots(w *writer, plan *binwire.Plan, upto int) {
	for _, s := range plan.Slots[:upto] {
		if s.Value >= 0 || slotType(s).Kind == types.Never {
			continue
		}
		step := r.skip(1, slotType(s))
		switch {
		case step == "":
		case s.Presence < 0:
			w.write(step)
		default:
			w.textf(1, binWhenText, bitText(s.Presence))
			w.write(r.skip(nestedDepth, slotType(s)))
			w.text(1, blockClose)
		}
	}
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

// skipClass steps over a record or a variant through its class's function; a record that writes no byte has none.
func skipClass(r *reader, w *writer, depth int, t *ir.TypeRef) {
	if !ir.ZeroSize(t) {
		w.line(depth, binSkipCallFormat, r.skipper(t.Named))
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
	name, source := r.name(binStemSkip+underscore+t.QName()), ""
	r.made[key] = name
	switch x := t.(type) {
	case *ir.Record:
		source = r.skipRecord(name, binwire.PlanOf(x.Fields, x.Methods))
	case *ir.Variant:
		source = r.skipVariant(name, x)
	}
	r.fns.blank()
	r.fns.write(source)
	return name
}

// skipRecord is the function name stepping over a record of bit plan plan.
func (r *reader) skipRecord(name string, plan *binwire.Plan) string {
	var w writer
	r.skipSlots(&w, plan, len(plan.Slots))
	return fmt.Sprintf(binSkipText, name, areaBytes(plan), w.String())
}

// skipVariant is the function name stepping over variant x.
func (r *reader) skipVariant(name string, x *ir.Variant) string {
	var cases strings.Builder
	for i, c := range x.Cases {
		if zeroClass(class{of: c}) {
			continue
		}
		plan := binwire.PlanOf(c.Fields, c.Methods)
		var w writer
		r.skipSlots(&w, plan, len(plan.Slots))
		fmt.Fprintf(&cases, binSkipCaseText, i, areaBytes(plan), indented(w.String(), 1))
	}
	return fmt.Sprintf(binSkipVariantText, name, cases.String())
}

// areaBytes is a bit area's size.
func areaBytes(plan *binwire.Plan) int { return (plan.Bits + bitsPerByte - 1) / bitsPerByte }
