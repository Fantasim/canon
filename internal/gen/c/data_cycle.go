package cgen

import (
	_ "embed"
	"fmt"
	"math/bits"
	"regexp"
	"slices"
	"strconv"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The values of a recursive type, checked and stepped over without C recursion (CODEGEN.md §8a.12 CBR-07, CBR-08): each class of its cycle has a step function doing one level's work up to the next level below, and a loop runs them, its levels in the caller's memory.
var (
	//go:embed text/bin/step_down.txt
	binStepDownText string
	//go:embed text/bin/step_back.txt
	binStepBackText string
	//go:embed text/bin/step_bits.txt
	binStepBitsText string
	//go:embed text/bin/step_loop.txt
	binStepLoopText string
	//go:embed text/bin/step_call.txt
	binStepCallText string
)

// backPattern finds the places a step function goes on from, statePattern the states its cycle's functions name before their bits are known.
var backPattern, statePattern = regexp.MustCompile(backRE), regexp.MustCompile(stateRE)

// cycle is a cycle of the class graph (CL-02) whose values one loop checks, or steps over: its classes by name, whether one holds a keyed list of another, whose earlier keys are judged when an element is refused, its step functions and the most words one level keeps; the most functions a class of it has and the most places one goes on from; the loop stepping over a value of any of its classes.
type cycle struct {
	classes      []*stepClass
	keyed        bool
	fns          []stepFn
	loop         string
	words        int
	parts, backs int
	bits         stateBits
}

// stateBits are where a level's state holds its function's part and its class: above the place it goes on from (CBR-07, DECISIONS 784 (3)).
type stateBits struct{ part, class int }

// stepClass is one class of a cycle: a record, a variant or a case, its name in a site, and the fields keying lists of it, whose places its level keeps.
type stepClass struct {
	of    any
	class class
	owner string
	keys  []*ir.Field
}

// stepFn is one step function: its class and its part, its name, and the arguments it takes beside the ones every one has.
type stepFn struct {
	class, part int
	name, args  string
}

// steps is one class of a cycle being written: the words of its level in use and the most of them, the first its state, and the places it goes on from after a level below.
type steps struct {
	cycle       *cycle
	at          *stepClass
	bits        string // the word holding its bit area's offset
	words, most int
	backs       int
	form        *stepForm
}

// stepForm is what the step functions that check and those that step over differ in: where offsets start, the line before one leaves, what tells each function's text, and the parameters a function takes when it uses them.
type stepForm struct {
	base, leave string
	text        *string
	params      []parameter
}

// recordClass and caseClass are a record and a case as the classes they are written as.
func recordClass(x *ir.Record) class { return class{x, x.QName(), x.Doc, x.Fields, x.Methods} }

func caseClass(x *ir.Variant, c *ir.Case) class {
	return class{c, x.QName() + qnameSep + c.Name, c.Doc, c.Fields, c.Methods}
}

// cycleOf are the classes of recursive class t's cycle, by name, found once for all of them.
func (r *reader) cycleOf(t ir.Type) []*stepClass {
	if out, ok := r.cycled[t]; ok {
		return out
	}
	out := r.stepClasses(t)
	for i := 0; i < len(out); i++ {
		for _, d := range ir.ClassDeps(out[i].of) {
			if r.cycles.SameCycle(t, d) && !slices.ContainsFunc(out, func(c *stepClass) bool { return c.of == d }) {
				out = append(out, r.stepClasses(d)...)
			}
		}
	}
	slices.SortFunc(out, func(a, b *stepClass) int { return strings.Compare(a.class.qname, b.class.qname) })
	for _, c := range out {
		if x, ok := c.of.(ir.Type); ok {
			r.cycled[x] = out
		}
	}
	return out
}

// stepClasses are class of of a cycle, and for a variant its cases on that cycle.
func (r *reader) stepClasses(of any) []*stepClass {
	switch x := of.(type) {
	case *ir.Record:
		return []*stepClass{{of: x, class: recordClass(x), owner: r.owner(x.Pkg, x.Name), keys: r.keyFields(x)}}
	case *ir.Variant:
		out := []*stepClass{{of: x, class: class{qname: x.QName()}}}
		for _, c := range x.Cases {
			if r.cycles.SameCycle(x, c) {
				out = append(out, &stepClass{of: c, class: caseClass(x, c), owner: r.owner(x.Pkg, x.Name) + qnameSep + c.Name})
			}
		}
		return out
	}
	return nil
}

// keyFields are the fields of record rec that key a list of it in a selected value, or a value's rows, in declaration order; those of every record are found once.
func (r *reader) keyFields(rec *ir.Record) []*ir.Field {
	if r.keyed == nil {
		r.keyed = map[*ir.Field]bool{}
		for _, v := range r.g.p.Values {
			if i, ok := ir.CodeField(v); ok {
				rows, _ := v.Type.Elem.Named.(*ir.Record)
				r.keyed[rows.Fields[i]] = true
			}
			holdAny([]*ir.TypeRef{&v.Type}, func(t *ir.TypeRef) bool {
				if t.Kind == types.List && t.KeyedBy != nil {
					r.keyed[keyField(t)] = true
				}
				return false
			})
		}
	}
	return slices.DeleteFunc(slices.Clone(rec.Fields), func(f *ir.Field) bool { return !r.keyed[f] })
}

// walk is recursive class t's cycle written for key, each class by write, once.
func (r *reader) walk(key fnKey, t ir.Type, form *stepForm, write func(st *steps)) *cycle {
	classes := r.cycleOf(t)
	key.of = classes[0].of
	if cy, ok := r.walks[key]; ok {
		return cy
	}
	cy := &cycle{classes: classes}
	cy.keyed = slices.ContainsFunc(classes, func(c *stepClass) bool { return cy.keyedIn(c) })
	r.walks[key] = cy
	outer := r.fns
	r.fns = writer{}
	for _, c := range classes {
		st := &steps{cycle: cy, at: c, form: form}
		write(st)
		cy.words, cy.backs = max(cy.words, st.most), max(cy.backs, st.backs)
	}
	text := r.fns.String()
	r.fns = outer
	cy.split(r, t)
	r.fns.write(statePattern.ReplaceAllStringFunc(text, cy.settled))
	return cy
}

// split gives a state's parts their bits: a place at least 12 and a part 8 where the class leaves them, each as many as this cycle needs; past the word's 32 the type is refused.
func (cy *cycle) split(r *reader, t ir.Type) {
	class, part := bits.Len(uint(len(cy.classes))), bits.Len(uint(max(cy.parts, 1)-1))
	cy.bits.part = max(binPlaceBits, bits.Len(uint(cy.backs)))
	cy.bits.class = cy.bits.part + part
	if at := cy.bits.part + binPartBits; part < binPartBits && at+class <= bits32 {
		cy.bits.class = at
	}
	if need := cy.bits.class + class; need > bits32 && r.g.err == nil {
		r.g.err = fmt.Errorf(fmtLevelState, ErrDataLevelState, t.QName(), need, len(cy.classes), cy.parts, cy.backs)
	}
}

// settled is the number a state named in the cycle's functions is: the class, the part and the place it holds, or the bits of any place.
func (cy *cycle) settled(name string) string {
	if name == binPlaceMask {
		return fmt.Sprintf(hexFormat, 1<<cy.bits.part-1)
	}
	var class, part, place uint64
	if _, err := fmt.Sscanf(name, binStateFormat, &class, &part, &place); err != nil {
		return name
	}
	return fmt.Sprintf(hexFormat, class<<cy.bits.class|part<<cy.bits.part|place)
}

// keyedIn reports class c holding a keyed list of a class of the cycle.
func (cy *cycle) keyedIn(c *stepClass) bool {
	st := &steps{cycle: cy}
	var keyed func(t *ir.TypeRef) bool
	keyed = func(t *ir.TypeRef) bool {
		return st.holds(t) && classOf(t) == nil && (t.KeyedBy != nil || keyed(t.Elem))
	}
	return slices.ContainsFunc(classParts(c.class.fields, c.class.fns), keyed)
}

// index is class c's place in the cycle, -1 for one outside it.
func (cy *cycle) index(c any) int {
	return slices.IndexFunc(cy.classes, func(x *stepClass) bool { return x.of == c })
}

// start is the state class c's level starts in, the first of its first step function.
func (cy *cycle) start(c any) string { return fmt.Sprintf(binStateFormat, cy.index(c)+1, 0, 0) }

// holds reports a value of type t holding a value of the cycle being written, itself or through optionals and collections.
func (st *steps) holds(t *ir.TypeRef) bool {
	switch {
	case st == nil:
		return false
	case classOf(t) != nil:
		return st.cycle.index(t.Named) >= 0
	case t.Kind == types.Optional, t.Kind == types.List, t.Kind == types.Map, t.Kind == types.Table:
		return st.holds(t.Elem)
	}
	return false
}

// word takes a word of the level, free once back is given the count of those in use before it.
func (st *steps) word() string {
	st.words++
	st.most = max(st.most, st.words)
	return fmt.Sprintf(binStepWordFormat, st.words-1)
}

// held is the count of words in use, which back goes back to.
func (st *steps) held() int {
	if st == nil {
		return 0
	}
	return st.words
}

func (st *steps) back(words int) {
	if st != nil {
		st.words = words
	}
}

// down leaves a level for a value of class c below it, and goes on after it.
func (st *steps) down(w *writer, depth int, c any) {
	st.backs++
	state := fmt.Sprintf(binPartStateFormat, st.cycle.index(st.at.of)+1, binPartMark, st.backs)
	w.textf(depth, binStepDownText, st.form.leave, state, st.cycle.start(c))
	w.textf(depth, binStepBackText, st.backs)
}

// write writes the step functions of the class from its units, the first its bit area's, named after stem and keeping notes words after its own: one, or as many as keep each under the bound on a function's lines (DECISIONS 435), each going on to the next in the same level.
func (st *steps) write(r *reader, stem string, units []string, notes int) {
	at := st.most
	st.most += notes
	lines := make([]int, len(units))
	for i, u := range units {
		lines[i] = strings.Count(u, newline) + len(backPattern.FindAllString(u, -1))
	}
	ends := ir.PartEnds(lines, r.g.partOver, binStepLines+notes, binStepLines+notes)
	if ends == nil {
		ends = []int{len(units)}
	}
	st.cycle.parts = max(st.cycle.parts, len(ends))
	from := 0
	for i, end := range ends {
		p := stepPart{st: st, n: i, last: end == len(units), body: strings.Join(units[from:end], ""), notes: notes, at: at}
		name := r.name(partName(stem+underscore+st.at.class.qname, i))
		st.cycle.fns = append(st.cycle.fns, p.write(r, name))
		from = end
	}
}

// partName is the stem of part i of a function of stem, the first its own.
func partName(stem string, i int) string {
	if i == 0 {
		return stem
	}
	return fmt.Sprintf(numberedFormat, stem, i+1)
}

// stepPart is one of the step functions of a class: its number, its body, and the first word of its notes and their count.
type stepPart struct {
	st        *steps
	n         int
	last      bool
	body      string
	notes, at int
}

// write writes the function: what it reads of its level, the place it goes on from, its body, then what is left to do.
func (p *stepPart) write(r *reader, name string) stepFn {
	st, id := p.st, p.st.cycle.index(p.st.at.of)+1
	body, next := strings.NewReplacer(binPartMark, strconv.Itoa(p.n), binLeaveFalse, binLeaveStep).Replace(p.body), oneText
	if !p.last {
		body += fmt.Sprintf("    w[0] = %s;\n", fmt.Sprintf(binStateFormat, id, p.n+1, 0))
		next = "2"
	}
	head, plain := p.head(body), ""
	if p.n == 0 && binWordBytes*p.notes > cruntime.BinPlainBytes {
		plain = r.use(binStemPlain) + space
	}
	decls, args := usedIn(head+body, st.form.params...)
	r.fns.blank()
	r.fns.write(fmt.Sprintf(*st.form.text, name, decls, head, body, next+lowerUnsigned, plain))
	return stepFn{class: id, part: p.n, name: name, args: args}
}

// head is a part's own lines: its bit area and its notes when it reads them, and the place it goes on from; the first part starts them.
func (p *stepPart) head(body string) string {
	var w writer
	backs := backPattern.FindAllStringSubmatch(body, -1)
	if _, names := usedIn(body, binBitsParameter); names != "" {
		at := p.st.bits
		switch {
		case p.n == 0 && len(backs) > 0:
			at = "((w[0] & " + binPlaceMask + ") != 0u ? " + at + " : 0u)"
		case p.n == 0:
			at = zeroRow
		}
		w.textf(1, binStepBitsText, p.st.form.base, at)
	}
	if _, names := usedIn(body, binWordsParameter); names != "" || p.n == 0 && p.notes > 0 {
		w.line(1, "uint32_t *const n = w + %d;", p.at)
	}
	if len(backs) > 0 {
		w.text(1, "switch (w[0] & "+binPlaceMask+") {")
		for _, b := range backs {
			w.line(1, "case %[1]su: goto back%[1]s;", b[1])
		}
		w.lines(1, binSwitchAllText)
	}
	if p.n == 0 {
		for i := range p.notes {
			w.line(1, assignFormat, fmt.Sprintf(binWordFormat, i), zeroRow)
		}
	}
	return w.String()
}

// calls are the arms of a cycle's loop, one a step function, words what it passes for the levels above the one it runs, "" for none.
func (cy *cycle) calls(first, levels string) string {
	var out strings.Builder
	for _, fn := range cy.fns {
		args := fn.args
		if levels != "" {
			args = strings.Replace(args, argSep+binLevelsVar, argSep+levels, 1)
		}
		fmt.Fprintf(&out, binStepCallText, fmt.Sprintf(hexFormat, fn.class<<(cy.bits.class-cy.bits.part)|fn.part), fn.name, first, args)
	}
	return out.String()
}
