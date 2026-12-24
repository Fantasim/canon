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

// The two ways a value of a recursive type is walked (CODEGEN.md §8a.12 CBR-07, CBR-08): checked, its levels in the scratch, and stepped over once checked, its levels in an array of the accessor's.
var (
	//go:embed text/bin/step_judge.txt
	binStepJudgeText string
	//go:embed text/bin/step_skip.txt
	binStepSkipText string
	//go:embed text/bin/step_area.txt
	binStepAreaText string
	//go:embed text/bin/step_variant.txt
	binStepVariantText string
	//go:embed text/bin/step_pass.txt
	binStepPassText string
	//go:embed text/bin/step_case.txt
	binStepCaseText string
	//go:embed text/bin/step_keyed.txt
	binStepKeyedText string
	//go:embed text/bin/cycle_judge.txt
	binCycleJudgeText string
	//go:embed text/bin/cycle_refused.txt
	binCycleRefusedText string
	//go:embed text/bin/cycle_skip.txt
	binCycleSkipText string
	//go:embed text/bin/cycle_entry.txt
	binCycleEntryText string
	//go:embed text/bin/levels.txt
	binLevelsText string
	//go:embed text/bin/above.txt
	binAboveText string
)

// judgeCycle writes the function checking a value of recursive class t: its cycle's step functions, once for every class of it, then the loop that runs them, a level's words charged when it is entered (CBR-08).
func (r *reader) judgeCycle(t ir.Type, o judged) string {
	own, self := o, ""
	own.key = nil
	if o.self != nil {
		self = o.self.Name
	}
	cy := r.walk(fnKey{word: binStemJudge, self: self}, t, &judgeForm, func(st *steps) { r.judgeStep(st, own) })
	if r.passWords(cy) > cy.words {
		r.fail(t.QName())
	}
	for _, c := range cy.classes {
		r.levels[c.of] = cy.words
	}
	link, refused, up, place := "", "            return false;\n", countText(cy.words), ""
	if cy.keyed {
		link, refused, up = "            below[1] = n == 0u ? 0u : (uint32_t)(below - w);\n", binCycleRefusedText, "w[1]"
	}
	if o.key != nil {
		place = fmt.Sprintf("                *key = c->file + w[%d];\n", cy.keyWord(t, o.key))
	}
	r.use(binStemLevels)
	name := r.name(binStemJudge + underscore + t.QName())
	params, _ := o.params()
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binCycleJudgeText, name, params, cy.settled(cy.start(t)), r.use(binStemDown), cy.words, link, refused, r.use(binStemUp), place, up, cy.calls("c", ""), t.QName(), cy.bits.part))
	return name
}

// keyWord is the word of class c's level that keeps the offset of its key field f.
func (cy *cycle) keyWord(c any, f *ir.Field) int {
	i := cy.index(c)
	if i < 0 {
		return 0
	}
	for at, k := range cy.classes[i].keys {
		if k == f {
			return cy.linked() + at
		}
	}
	return 0
}

// keyWord is the word keeping the offset of field f of the class being written, 0 for one that keys no list.
func (st *steps) keyWord(f *ir.Field) int {
	if st == nil || f == nil {
		return 0
	}
	return st.cycle.keyWord(st.at.of, f)
}

// linked is how many words every level starts with: its state and, where a refusal goes back to the levels above, how far the level above is.
func (cy *cycle) linked() int {
	if cy.keyed {
		return 1 + 1
	}
	return 1
}

// levelsSource is the scratch with the levels a measuring one keeps apart, and what holds a level and gives it back.
func levelsSource(r *reader, _ string) string {
	return fmt.Sprintf(binLevelsText, r.use(binStemLevels), r.use(binStemDown), r.use(binStemUp))
}

// aboveSource is the place in the scratch after what it holds.
func aboveSource(r *reader, _ string) string {
	return fmt.Sprintf(binAboveText, r.use(binStemAbove), r.use(binStemLevels))
}

// levelled are the parameters function name takes for what its body steps over: the end of the bytes, and, for one that passes a recursive value, where its levels go and how many may; pass and above are then what its callers pass for them.
func (r *reader) levelled(name, body string) string {
	decls, names := usedIn(body, binCarried...)
	r.carried[name] = names
	return decls
}

// pass is a caller's own end and levels, or those after the level it steps over.
func (r *reader) pass(name string) string { return r.carried[name] }

// above is a row's end, and the scratch after what it holds, where the levels of what was read last were.
func (r *reader) above(name string) string {
	out := strings.Replace(r.carried[name], argSep+binEndVar, argSep+binRowEnd, 1)
	if !strings.Contains(out, binLevelsVar) {
		return out
	}
	return strings.NewReplacer(binLevelsVar, fmt.Sprintf(callFormat, r.use(binStemAbove), binScratchVar), binLeftVar, binMostLevels).Replace(out)
}

// begin takes the words a level of a class being judged starts with.
func (st *steps) begin() {
	st.words = st.cycle.linked() + len(st.at.keys)
	st.most, st.backs = st.words, 0
}

// judgeStep writes the step functions checking class st.at, twice as judgeClass does.
func (r *reader) judgeStep(st *steps, o judged) {
	st.begin()
	if x, ok := st.at.of.(*ir.Variant); ok {
		r.variantStep(st, x, o)
		return
	}
	c := st.at.class
	j := &judging{r: r, of: o, class: c, plan: writtenOf(c.fields, c.fns), steps: st}
	units := j.units(st.at.owner)
	if len(j.saved.at) > 0 {
		st.begin()
		j = &judging{r: r, of: o, class: c, plan: j.plan, saved: j.saved, steps: st}
		units = j.units(st.at.owner)
	}
	r.frames[c.qname] = max(r.frames[c.qname], frameBytes(j, 0, false))
	st.write(r, binStemStep, units, max(j.words, j.saved.words))
}

// variantStep writes the step function checking a variant: its case's ordinal, then its case's fields, in the same level (BINARY.md §4.6, §7).
func (r *reader) variantStep(st *steps, x *ir.Variant, o judged) {
	var cases strings.Builder
	for i, c := range x.Cases {
		cc := caseClass(x, c)
		switch {
		case zeroClass(cc):
		case st.cycle.index(c) >= 0:
			fmt.Fprintf(&cases, binStepCaseText, i, st.cycle.start(c), "")
		default:
			co := r.underParts(o, classParts(c.Fields, c.Methods))
			_, args := co.params()
			fmt.Fprintf(&cases, binJudgeCaseText, i, r.judgeClass(cc, r.owner(x.Pkg, x.Name)+qnameSep+c.Name, co), args)
		}
	}
	typ := r.textExpr(binwire.TypeName(&ir.TypeRef{Kind: types.Variant, Named: x}))
	st.alone(r, binStemStep, func(name, decls string) string {
		return fmt.Sprintf(binStepVariantText, name, decls, len(x.Cases), typ, cases.String())
	}, cases.String())
}

// alone writes the one step function of a variant, body what tells the parameters it takes.
func (st *steps) alone(r *reader, stem string, text func(name, decls string) string, body string) {
	name := r.name(stem + underscore + st.at.class.qname)
	decls, args := usedIn(body, st.form.params...)
	r.fns.blank()
	r.fns.write(text(name, decls))
	st.cycle.fns = append(st.cycle.fns, stepFn{class: st.cycle.index(st.at.of) + 1, name: name, args: args})
}

// keyedSteps checks the elements of keyed list t, of the class' own cycle: each in a level below, whose key's place is left there, then the keys, sorted in the scratch, once the last is read or one is refused, then its count's refinement, the count read again (BINARY.md §6.3).
func (j *judging) keyedSteps(depth int, t *ir.TypeRef, n tally) {
	st, rec, key := j.steps, t.Elem.Named, keyField(t)
	left, at, first := st.word(), st.word(), st.word()
	var down writer
	st.down(&down, 1, rec)
	refuse := j.take(func() {
		if cond := lengthOutside(t, indexVar); cond != "" {
			j.refuse(1, cond, at, j.r.refusal(cruntime.BinVariantElementCount, j.site, ir.RangeText(t)))
		}
	})
	element := j.r.element(t)
	j.w.textf(depth, binStepKeyedText, left, at, first, down.String(), n.name(), n.at, j.r.use(binStemHold), j.r.use(binStemAbove), st.cycle.keyWord(rec, key), j.r.compare(&key.Type), element, j.r.above(element), refuse)
}

// levelsOf is the most words a level of a recursive value takes in a value of type t, 0 for a type that holds none: checked, in the scratch, the Lv of its rows (CBR-07, CBR-08), and stepped over, in an accessor's array.
func (r *reader) levelsOf(t *ir.TypeRef) (checked, passed int) {
	met := map[*stepClass]bool{}
	holdAny([]*ir.TypeRef{t}, func(t *ir.TypeRef) bool {
		if !r.recursive(t) {
			return false
		}
		if classes := r.cycleOf(t.Named); !met[classes[0]] { // each cycle once
			met[classes[0]] = true
			checked = max(checked, r.levels[t.Named])
			passed = max(passed, r.passWords(&cycle{classes: classes}))
		}
		return false
	})
	return checked, passed
}

// passWords is the most words a step over a value of cycle cy keeps a level: its state, its bit area's offset, and what is left of each collection inside another down to a value of the cycle. Its checks keep no fewer, so that what was read can be stepped over in the scratch it was read in.
func (r *reader) passWords(cy *cycle) int {
	st, most := &steps{cycle: cy}, 1
	var nested func(t *ir.TypeRef) int
	nested = func(t *ir.TypeRef) int {
		if classOf(t) != nil || !st.holds(t) {
			return 0
		}
		if t.Kind == types.Optional {
			return nested(t.Elem)
		}
		return 1 + nested(t.Elem)
	}
	for _, c := range cy.classes {
		deepest := 0
		for _, part := range classParts(c.class.fields, c.class.fns) {
			deepest = max(deepest, nested(part))
		}
		if binwire.PlanOf(c.class.fields, c.class.fns).Bits > 0 {
			deepest++
		}
		most = max(most, 1+deepest)
	}
	return most
}

// skipCycle writes the function stepping over a value of recursive class t: its cycle's step functions and the loop over them once, which a cycle of several classes starts in the state of the one it is given.
func (r *reader) skipCycle(t ir.Type) string {
	var cy *cycle
	r.apart(binLeaveStep, func() { cy = r.walk(fnKey{word: binStemSkip}, t, &skipForm, r.skipStep) })
	start, first := cy.settled(cy.start(t)), cy.classes[0].class.qname
	if slices.ContainsFunc(cy.classes, func(c *stepClass) bool { x, ok := c.of.(ir.Type); return ok && x != t }) {
		if cy.loop == "" {
			cy.loop = r.name(binStemSkipCycle + underscore + first)
			r.skipLoop(cy, cy.loop, fmt.Sprintf(binCycleOfFormat, first), binStartVar, argSep+binStartParam)
		}
		name := r.name(binStemSkip + underscore + t.QName())
		call := fmt.Sprintf(callFormat, cy.loop, binSteppedPlace+r.pass(cy.loop)+argSep+start)
		r.fns.blank()
		r.fns.write(fmt.Sprintf(binCycleEntryText, name, r.levelled(name, call), call))
		return name
	}
	name := r.name(binStemSkip + underscore + t.QName())
	r.skipLoop(cy, name, t.QName(), start, "")
	return name
}

// skipLoop writes function name, the loop stepping over a value of what, from the state start.
func (r *reader) skipLoop(cy *cycle, name, what, start, param string) {
	if cy.words > r.passWords(cy) {
		r.fail(what)
	}
	calls, from := cy.calls(binSteppedPlace, fmt.Sprintf("w + %d", cy.words)), ""
	if _, names := usedIn(calls, binFromParameter); names != "" {
		from = "    const uint8_t *const from = *pp;\n"
	}
	r.fns.blank()
	text := fmt.Sprintf(binCycleSkipText, name, start, calls, cy.words, what, from, cy.bits.part, param)
	r.levelled(name, text)
	r.fns.write(text)
}

// skipStep writes the step functions stepping over class st.at.
func (r *reader) skipStep(st *steps) {
	r.steps = st
	st.words, st.most = 1, 1
	x, ok := st.at.of.(*ir.Variant)
	if !ok {
		plan := writtenOf(st.at.class.fields, st.at.class.fns)
		if plan.Bits > 0 {
			st.bits = st.word()
		}
		units := []string{""}
		for _, s := range plan.order {
			var w writer
			r.skipOne(&w, s)
			units = append(units, w.String())
		}
		units[0] = st.pass(r, areaBytes(plan.Plan), strings.Join(units, ""))
		st.write(r, binStemPass, units, 0)
		return
	}
	var cases strings.Builder
	for i, c := range x.Cases {
		switch {
		case zeroClass(class{of: c}):
		case st.cycle.index(c) >= 0:
			fmt.Fprintf(&cases, binStepCaseText, i, st.cycle.start(c), indented(skipForm.leave, nestedDepth))
		default:
			cases.WriteString(r.skipCase(i, c))
		}
	}
	st.alone(r, binStemPass, func(name, decls string) string {
		return fmt.Sprintf(binStepPassText, name, decls, cases.String(), len(x.Cases))
	}, cases.String()+binEndVar)
}

// pass steps over the bit area of a class of n bytes, its offset kept for the steps that read it.
func (st *steps) pass(r *reader, n int, body string) string {
	if n == 0 {
		return ""
	}
	step := indent + r.passed(countText(n)) + newline
	if _, names := usedIn(body, binBitsParameter); names == "" {
		return step
	}
	return "    bits = p;\n" + step + fmt.Sprintf("    %s = (uint32_t)(bits - from);\n", st.bits)
}
