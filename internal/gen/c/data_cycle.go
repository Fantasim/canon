package cgen

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"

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

// backPattern finds the places a step function goes on from.
var backPattern = regexp.MustCompile(backRE)

// cycle is a cycle of the class graph (CL-02) whose values one loop checks, or steps over: its classes by name, whether one holds a keyed list of another, whose earlier keys are judged when an element is refused, its step functions and the most words one level keeps.
type cycle struct {
	classes []*stepClass
	keyed   bool
	fns     []stepFn
	words   int
}

// stepClass is one class of a cycle: a record, a variant or a case, its name in a site, and the fields keying lists of it, whose places its level keeps.
type stepClass struct {
	of    any
	class class
	owner string
	keys  []*ir.Field
}

// stepFn is one step function: the high bits of the states it goes on from, its name, and the arguments it takes beside the ones every one has.
type stepFn struct{ state, name, args string }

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

// cycleOf are the classes of recursive class t's cycle, by name.
func (r *reader) cycleOf(t ir.Type) []*stepClass {
	out := r.stepClasses(t)
	for i := 0; i < len(out); i++ {
		for _, d := range ir.ClassDeps(out[i].of) {
			if r.cycles.SameCycle(t, d) && !slices.ContainsFunc(out, func(c *stepClass) bool { return c.of == d }) {
				out = append(out, r.stepClasses(d)...)
			}
		}
	}
	slices.SortFunc(out, func(a, b *stepClass) int { return strings.Compare(a.class.qname, b.class.qname) })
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

// keyFields are the fields of record rec that key a list of it in a selected value, or a value's rows, in declaration order.
func (r *reader) keyFields(rec *ir.Record) []*ir.Field {
	keyed := map[*ir.Field]bool{}
	for _, v := range r.g.p.Values {
		if i, ok := ir.CodeField(v); ok && v.Type.Elem.Named == rec {
			keyed[rec.Fields[i]] = true
		}
		holdAny([]*ir.TypeRef{&v.Type}, func(t *ir.TypeRef) bool {
			if t.Kind == types.List && t.KeyedBy != nil && t.Elem.Named == rec {
				keyed[keyField(t)] = true
			}
			return false
		})
	}
	return slices.DeleteFunc(slices.Clone(rec.Fields), func(f *ir.Field) bool { return !keyed[f] })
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
	for _, c := range classes {
		st := &steps{cycle: cy, at: c, form: form}
		write(st)
		cy.words = max(cy.words, st.most)
	}
	return cy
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
func (cy *cycle) start(c any) string {
	return fmt.Sprintf(binStateFormat, cy.index(c)+1, binFirstPart, 0)
}

// holds reports a value of type t holding a value of the cycle being written, itself or through optionals and collections.
func (st *steps) holds(t *ir.TypeRef) bool {
	switch {
	case st == nil:
		return false
	case classOf(t) != nil:
		return st.cycle.index(t.Named) >= 0
	case t.Kind == types.Optional, t.Kind == types.List, t.Kind == types.Map, t.Kind == types.DepMap, t.Kind == types.Table:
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
	state := fmt.Sprintf(binStateFormat, st.cycle.index(st.at.of)+1, binPartMark, st.backs)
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
	if len(ends) > binStepParts || st.backs > binStepBacks {
		r.fail(st.at.class.qname)
	}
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
	number := fmt.Sprintf(binStepPart, p.n)
	body, next := strings.ReplaceAll(p.body, binPartMark, number), oneText
	if !p.last {
		body += fmt.Sprintf("    w[0] = %s;\n", fmt.Sprintf(binStateFormat, id, fmt.Sprintf(binStepPart, p.n+1), 0))
		next = "2"
	}
	head := p.head(body)
	decls, args := usedIn(head+body, st.form.params...)
	r.fns.blank()
	r.fns.write(fmt.Sprintf(*st.form.text, name, decls, head, body, next+lowerUnsigned))
	return stepFn{state: fmt.Sprintf(binArmFormat, id, number), name: name, args: args}
}

// head is a part's own lines: its bit area and its notes when it reads them, and the place it goes on from; the first part starts them.
func (p *stepPart) head(body string) string {
	var w writer
	backs := backPattern.FindAllStringSubmatch(body, -1)
	if _, names := usedIn(body, binBitsParameter); names != "" {
		at := p.st.bits
		switch {
		case p.n == 0 && len(backs) > 0:
			at = "((w[0] & 0xfffu) != 0u ? " + at + " : 0u)"
		case p.n == 0:
			at = zeroRow
		}
		w.textf(1, binStepBitsText, p.st.form.base, at)
	}
	if _, names := usedIn(body, binWordsParameter); names != "" || p.n == 0 && p.notes > 0 {
		w.line(1, "uint32_t *const n = w + %d;", p.at)
	}
	if len(backs) > 0 {
		w.text(1, "switch (w[0] & 0xfffu) {")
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
		fmt.Fprintf(&out, binStepCallText, fn.state, fn.name, first, args)
	}
	return out.String()
}
