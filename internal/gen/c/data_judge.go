package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A class's checks (CODEGEN.md §8a.12 CBR-02; BINARY.md §4.5, §6.3).
var (
	//go:embed text/bin/judge.txt
	binJudgeText string
	//go:embed text/bin/judge_variant.txt
	binJudgeVariantText string
	//go:embed text/bin/judge_case.txt
	binJudgeCaseText string
	//go:embed text/bin/area.txt
	binAreaText string
	//go:embed text/bin/when.txt
	binWhenText string
	//go:embed text/bin/refuse_if.txt
	binRefuseIfText string
	//go:embed text/bin/refuse_with.txt
	binRefuseWithText string
	//go:embed text/bin/refuse_named.txt
	binRefuseNamedText string
	//go:embed text/bin/enter.txt
	binEnterText string
	//go:embed text/bin/leave.txt
	binLeaveText string
)

// judging is one class's checks being written: the value whose file is judged, the class, its bit area, the steps of a class of a cycle, nil for any other (data_cycle.go), the locals numbered so far, the site met and its levels, whether a ref there has its define looked up (§5.8), what the class's notes read once its fields are (data_notes.go), and the loops the text stands in, the most of them and the bytes of its key sets (data_stack.go).
type judging struct {
	r            *reader
	of           judged
	class        class
	plan         *written
	steps        *steps
	w            writer
	n            int
	owner, field string
	levels       []binwire.Level
	site         string
	define       bool
	notes        []note
	saved        savedSlots
	words        int
	loops        int
	deepest      int
	sets         int
}

// judged is what a class's checks are written for: the key columns its refs are looked up in, nil when it holds no such ref (data_snapshot.go); the field whose first byte they give back, nil for none; whether its levels are counted, a type nesting past BINARY.md §7's bound (CBR-02); whether it is passed the scratch of a value that takes one (CBR-08).
type judged struct {
	refs    *columns
	key     *ir.Field
	deep    bool
	scratch bool
}

// params are the parameters after the cursor of a function checking for o, and args what a caller that has them passes on.
func (o judged) params() (params, args string) {
	var b strings.Builder
	for _, p := range o.parameters() {
		b.WriteString(argSep + p.decl)
	}
	return b.String(), o.args(nil)
}

// args are what a caller passes for those parameters: the ones it has under other names, by name, else its own.
func (o judged) args(own map[string]string) string {
	var b strings.Builder
	for _, p := range o.parameters() {
		name := p.name
		if other := own[name]; other != "" {
			name = other
		}
		b.WriteString(argSep + name)
	}
	return b.String()
}

// parameters are those parameters: the scratch, the key columns, the place of the key a caller reads again.
func (o judged) parameters() []parameter {
	var out []parameter
	if o.scratch {
		out = append(out, binScratchParameter)
	}
	if o.refs != nil {
		out = append(out, o.refs.parameter())
	}
	if o.key != nil {
		out = append(out, binFirstParameter)
	}
	return out
}

// under is o for a class below, whose refs may reach the key columns and which holds no field a caller reads again.
func (r *reader) under(o judged, t *ir.TypeRef) judged {
	return r.underParts(o, []*ir.TypeRef{t})
}

// underParts is under for a class that holds parts.
func (r *reader) underParts(o judged, parts []*ir.TypeRef) judged {
	o.key = nil
	if o.refs != nil && !holdAny(parts, r.refsInto(o.refs)) {
		o.refs = nil
	}
	o.scratch = o.scratch && holdAny(parts, r.scratches)
	return o
}

// scratches reports a type whose checks are passed the scratch where the value has one: a collection whose keys are judged not to repeat, a recursive class, whose levels it holds.
func (r *reader) scratches(t *ir.TypeRef) bool {
	return repeats(t) || r.recursive(t)
}

// recursive reports a record or a variant of a recursive type (CL-02).
func (r *reader) recursive(t *ir.TypeRef) bool {
	c := classOf(t)
	return c != nil && r.cycles.Recursive(c)
}

// judge is the function checking a value of the record or variant t holds, written once per class and use.
func (r *reader) judge(t *ir.TypeRef, o judged) string {
	key := fnKey{word: binStemJudge, of: t.Named, refs: o.refs.name(), also: fmt.Sprint(o.deep, o.scratch)}
	if o.key != nil {
		key.also += o.key.Name
	}
	if name, ok := r.made[key]; ok {
		return name
	}
	x, isRecord := t.Named.(*ir.Record)
	v, isVariant := t.Named.(*ir.Variant)
	switch {
	case r.recursive(t):
		r.made[key] = r.judgeCycle(t.Named, o)
	case isRecord:
		r.made[key] = r.judgeClass(recordClass(x), r.owner(x.Pkg, x.Name), o)
	case isVariant:
		r.made[key] = r.judgeVariant(v, t, o)
	default:
		r.fail(binStemJudge)
	}
	return r.made[key]
}

// judgeClass writes the checks of a record or a case, owner its name in a site.
func (r *reader) judgeClass(c class, owner string, o judged) string {
	j := r.judging(c, o, nil)
	return r.cutJudge(j, binStemJudge+underscore+c.qname, j.units(owner))
}

// judging starts the checks of class c, st its steps when it is of a cycle.
func (r *reader) judging(c class, o judged, st *steps) *judging {
	return &judging{r: r, of: o, class: c, plan: writtenOf(c.fields, c.fns), steps: st, saved: savedSlots{map[int]int{}, map[int]savedRead{}}}
}

// judgeVariant writes the checks of a variant: its case's ordinal (`case`), then its case's fields (BINARY.md §4.6).
func (r *reader) judgeVariant(x *ir.Variant, t *ir.TypeRef, o judged) string {
	params, _ := o.params()
	var cases strings.Builder
	for i, c := range x.Cases {
		cc := caseClass(x, c)
		if zeroClass(cc) {
			continue
		}
		co := r.underParts(o, classParts(c.Fields, c.Methods))
		_, args := co.params()
		fmt.Fprintf(&cases, binJudgeCaseText, i, r.judgeClass(cc, r.owner(x.Pkg, x.Name)+qnameSep+c.Name, co), args)
	}
	name := r.name(binStemJudge + underscore + x.QName())
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binJudgeVariantText, name, params, len(x.Cases), r.textExpr(binwire.TypeName(t)), cases.String()))
	return name
}

// zeroClass reports a case that writes no byte (ir.ZeroSize).
func zeroClass(c class) bool {
	cs, ok := c.of.(*ir.Case)
	return ok && ir.ZeroSize(&ir.TypeRef{Kind: types.Case, Case: cs})
}

// units are the checks of the class in BINARY.md §6.3's order, a statement block each: its bit area, its fields, its stored results, then what its notes say of the arguments its fields held; what the reads keep for those is written last, so that a class is written once and leaves nothing behind that it does not use.
func (j *judging) units(owner string) []string {
	units := []string{j.take(j.area)}
	for i, s := range j.plan.order {
		if slotType(s).Kind == types.Never {
			continue // its presence bit is the area's
		}
		j.owner, j.field = owner, siteOf(s)
		j.relevel(nil)
		units = append(units, j.take(func() { j.slot(i, s) }))
	}
	for i := range j.notes {
		units = append(units, j.take(func() { j.judgeNote(&j.notes[i]) }))
	}
	for i := range units {
		units[i] = j.settled(units[i])
	}
	return units
}

// siteOf is a slot's field in a site: a field's name, a stored result's after $, a method's cell's as its call (BINARY.md §6.5).
func siteOf(s binwire.Slot) string {
	switch {
	case s.Field != nil:
		return s.Field.Name
	case isCells(s):
		return cruntime.BinFnMark + s.Fn.Name + callMark
	}
	return cruntime.BinFnMark + s.Fn.Name
}

// relevel makes levels those of the site met below its field: an element, a key, a value (BINARY.md §6.5).
func (j *judging) relevel(levels []binwire.Level) {
	j.levels, j.site = levels, binwire.SiteOf(j.owner, j.field, levels)
}

// below is what write writes one level of the site down.
func (j *judging) below(l binwire.Level, write func()) {
	outer := j.levels
	j.relevel(append(slices.Clone(outer), l))
	write()
	j.relevel(outer)
}

// take is what write writes, a unit of its own.
func (j *judging) take(write func()) string {
	outer := j.w
	j.w = writer{}
	write()
	out := j.w.String()
	j.w = outer
	return out
}

// area reads the bit area whole and refuses, at its first byte, a value bit without its presence bit (`absentBit`), then a Never's presence bit (`neverPresent`; BINARY.md §4.5, §6.3).
func (j *judging) area() {
	if j.plan.Bits == 0 {
		return
	}
	if j.steps == nil {
		j.w.textf(1, binAreaText, j.plan.Bits)
	} else {
		j.steps.bits = j.steps.word()
		j.w.textf(1, binStepAreaText, j.plan.Bits, j.steps.bits)
	}
	pairs := j.plan.Pairs()
	var absent, never []string
	for i := 0; i+1 < len(pairs); i += binPairBits {
		pair := fmt.Sprintf(binPairFormat, bitText(pairs[i]), bitText(pairs[i+1]))
		if len(pairs) > binPairBits {
			pair = paren(pair)
		}
		absent = append(absent, pair)
	}
	for _, bit := range j.plan.Never() {
		never = append(never, bitText(bit))
	}
	j.refuseBits(absent, cruntime.BinVariantAbsentBit)
	j.refuseBits(never, cruntime.BinVariantNeverPresent)
}

// refuseBits refuses variant at the bit area when one of conds holds.
func (j *judging) refuseBits(conds []string, variant string) {
	if len(conds) > 0 {
		j.refuse(1, strings.Join(conds, orText), cruntime.BinAreaAt, j.r.refusal(variant, "", ""))
	}
}

// bitText is bit i of the class's bit area.
func bitText(i int) string { return fmt.Sprintf(binBitFormat, i) }

// refuse refuses with refusal d at offset at when cond holds.
func (j *judging) refuse(depth int, cond, at string, d int) {
	j.w.textf(depth, binRefuseIfText, cond, j.r.refuser(binStemRefuse), at, d)
}

// refuser is the refusing function of stem, with the table and the texts it reads.
func (r *reader) refuser(stem string) string {
	r.use(binStemRefusals)
	r.use(binStemText)
	return r.use(stem)
}

// slot checks a field or a stored result: nothing for an absent one, a Bool of the bit area, else its value one level below (BINARY.md §4.5, §7).
func (j *judging) slot(i int, s binwire.Slot) {
	t := slotType(s)
	depth, open := 1, blockOpen+newline
	if s.Presence >= 0 {
		open = fmt.Sprintf(binWhenText, bitText(s.Presence))
	}
	body := j.take(func() {
		if s.Value >= 0 {
			if s.Field != nil {
				j.noteNones(depth+1, t.NoneArgs, cruntime.BinAreaAt)
			}
			return
		}
		if j.of.key != nil && s.Field == j.of.key {
			j.w.text(depth+1, binFirstSet)
		}
		if at := j.steps.keyWord(s.Field); at > 0 {
			j.w.line(depth+1, assignFormat, fmt.Sprintf(binStepWordFormat, at), cruntime.BinOffsetCall)
		}
		j.define = s.Field != nil && ir.DefineTarget(*t) != nil
		j.held(depth+1, i, s, t)
	})
	if body == "" {
		return
	}
	j.w.lines(depth, open)
	j.w.write(body)
	j.w.text(depth, blockClose)
}

// held checks the value of slot i, of type t, marking what a note may read of it: a record's first byte, an enum's ordinal.
func (j *judging) held(depth, i int, s binwire.Slot, t *ir.TypeRef) {
	if t.Kind == types.Record && !ir.ZeroSize(t) {
		j.mark(depth, i, cruntime.BinOffsetCall)
	}
	switch {
	case isCells(s):
		j.cells(depth, s.Fn)
	case isMask(s):
		j.counted(depth, t.Elem, func() { j.mask(depth, t) })
	default:
		if x := j.child(depth, t); t.Kind == types.Enum {
			j.mark(depth, i, x)
		}
	}
}

// slotType is the type a slot's value has, an optional stored result's without its ?, a method's cells' as the list they are.
func slotType(s binwire.Slot) *ir.TypeRef {
	switch {
	case s.Field != nil:
		return &s.Field.Type
	case isCells(s):
		return cellsType(s.Fn)
	}
	return bare(&s.Fn.Result)
}

// isMask reports the slot of a list written as a mask of its members' codes (BINARY.md §4.2).
func isMask(s binwire.Slot) bool { return s.Field != nil && s.Field.Enc == types.EncBits }

// child checks a value one level below the class's (BINARY.md §7), counting the level when the type nests past the bound.
func (j *judging) child(depth int, t *ir.TypeRef) string {
	x := ""
	j.counted(depth, t, func() { x = j.value(depth, t) })
	return x
}

// counted is what write writes for a value of type t, its level counted around it when the type nests past the bound; one that holds no other value is at its level alone.
func (j *judging) counted(depth int, t *ir.TypeRef, write func()) {
	if !j.of.deep || t != nil && ir.ZeroSize(t) {
		write()
		return
	}
	if t != nil && len(inner(t)) == 0 && classOf(t) == nil {
		j.w.text(depth, "if (!canon_bin_leaf(c)) return false;")
		write()
		return
	}
	j.w.lines(depth, binEnterText)
	write()
	j.w.lines(depth, binLeaveText)
}
