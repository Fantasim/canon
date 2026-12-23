package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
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

// judging is one class's checks being written: the value whose file is judged, the class, its bit area, the locals numbered so far, the site met, whether a ref there has its define looked up (§5.8), and what the class's notes read once its fields are (data_notes.go).
type judging struct {
	r      *reader
	of     judged
	class  class
	plan   *binwire.Plan
	w      writer
	n      int
	site   string
	define bool
	notes  []note
	saved  savedSlots
	words  int
}

// judged is what a class's checks are written for: the value whose key column its refs into itself are looked up in, nil when it holds no such ref; the field whose first byte they give back, nil for none; whether its levels are counted, a type nesting past BINARY.md §7's bound (CBR-02).
type judged struct {
	self *ir.Value
	key  *ir.Field
	deep bool
}

// params are the parameters after the cursor of a function checking for of, and args what a caller passes on.
func (o judged) params() (params, args string) {
	if o.self != nil {
		params, args = binKeysParam, binKeysArg
	}
	if o.key != nil {
		params, args = params+binFirstParam, args+binFirstArg
	}
	return params, args
}

// under is o for a class below, whose refs may reach the value's keys and which holds no field a caller reads again.
func (r *reader) under(o judged, t *ir.TypeRef) judged {
	o.key = nil
	if o.self != nil && !refsValue(t, r.g.p.Name, o.self, map[ir.Type]bool{}) {
		o.self = nil
	}
	return o
}

// refsValue reports a type whose values hold a ref into value v of package pkg.
func refsValue(t *ir.TypeRef, pkg string, v *ir.Value, met map[ir.Type]bool) bool {
	if t.Ref != nil {
		return t.Ref.Pkg == pkg && t.Ref.Value == v.Name
	}
	if t.Kind == types.LitUnion {
		return refsValue(t.Elem, pkg, v, met)
	}
	if t.Named == nil || met[t.Named] {
		return false
	}
	met[t.Named] = true
	return refsValueIn(partsOf(t.Named), pkg, v, met)
}

// refsValueIn is refsValue of one of parts.
func refsValueIn(parts []*ir.TypeRef, pkg string, v *ir.Value, met map[ir.Type]bool) bool {
	return slices.ContainsFunc(parts, func(t *ir.TypeRef) bool { return refsValue(t, pkg, v, met) })
}

// judge is the function checking a value of the record or variant t holds, written once per class and use.
func (r *reader) judge(t *ir.TypeRef, o judged) string {
	key := fnKey{word: binStemJudge, of: t.Named, also: fmt.Sprint(o.deep)}
	if o.self != nil {
		key.self = o.self.Name
	}
	if o.key != nil {
		key.also += o.key.Name
	}
	if name, ok := r.made[key]; ok {
		return name
	}
	switch x := t.Named.(type) {
	case *ir.Record:
		c := class{x, x.QName(), x.Doc, x.Fields, x.Methods}
		r.made[key] = r.judgeClass(c, r.owner(x.Pkg, x.Name), o)
	case *ir.Variant:
		r.made[key] = r.judgeVariant(x, t, o)
	default:
		r.fail(binStemJudge)
	}
	return r.made[key]
}

// judgeClass writes the checks of a record or a case, owner its name in a site: twice when a note reads a field, whose place its read then keeps (data_notes.go).
func (r *reader) judgeClass(c class, owner string, o judged) string {
	j := &judging{r: r, of: o, class: c, plan: binwire.PlanOf(c.fields, c.fns)}
	units := j.units(owner)
	if len(j.saved.at) > 0 {
		j = &judging{r: r, of: o, class: c, plan: j.plan, saved: j.saved}
		units = j.units(owner)
	}
	return r.cutJudge(j, binStemJudge+underscore+c.qname, units)
}

// judgeVariant writes the checks of a variant: its case's ordinal (`case`), then its case's fields (BINARY.md §4.6).
func (r *reader) judgeVariant(x *ir.Variant, t *ir.TypeRef, o judged) string {
	params, _ := o.params()
	var cases strings.Builder
	for i, c := range x.Cases {
		cc := class{c, x.QName() + qnameSep + c.Name, c.Doc, c.Fields, c.Methods}
		if zeroClass(cc) {
			continue
		}
		co := o
		if o.self != nil && !refsValueIn(classParts(c.Fields, c.Methods), r.g.p.Name, o.self, map[ir.Type]bool{}) {
			co.self = nil
		}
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

// units are the checks of the class in BINARY.md §6.3's order, a statement block each: its bit area, its fields, its stored results, then what its notes say of the arguments its fields held.
func (j *judging) units(owner string) []string {
	units := []string{j.take(j.area)}
	for i, s := range j.plan.Slots {
		if slotType(s).Kind == types.Never {
			continue // its presence bit is the area's
		}
		var name string
		if s.Field != nil {
			name = s.Field.Name
		} else {
			name = fnSite(s.Fn)
		}
		j.site = binwire.SiteOf(owner, name, nil)
		units = append(units, j.take(func() { j.slot(i, s) }))
	}
	for i := range j.notes {
		units = append(units, j.take(func() { j.judgeNote(&j.notes[i]) }))
	}
	return units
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
	j.w.textf(1, binAreaText, j.plan.Bits)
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
	j.refuseBits(absent, binVariantAbsentBit)
	j.refuseBits(never, binVariantNeverPresent)
}

// refuseBits refuses variant at the bit area when one of conds holds.
func (j *judging) refuseBits(conds []string, variant string) {
	if len(conds) > 0 {
		j.refuse(1, strings.Join(conds, orText), binAreaAt, j.r.refusal(variant, "", ""))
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
				j.noteNones(depth+1, t.NoneArgs, binAreaAt)
			}
			return
		}
		if j.of.key != nil && s.Field == j.of.key {
			j.w.text(depth+1, binFirstSet)
		}
		j.define = s.Field != nil && ir.DefineTarget(*t) != nil
		j.saved.open(j, depth+1, i)
		j.saved.close(j, depth+1, i, j.child(depth+1, t))
	})
	if body == "" {
		return
	}
	j.w.lines(depth, open)
	j.w.write(body)
	j.w.text(depth, blockClose)
}

// slotType is the type a slot's value has, an optional stored result's without its ?.
func slotType(s binwire.Slot) *ir.TypeRef {
	if s.Field != nil {
		return &s.Field.Type
	}
	return bare(&s.Fn.Result)
}

// child checks a value one level below the class's (BINARY.md §7), counting the level when the type nests past the bound.
func (j *judging) child(depth int, t *ir.TypeRef) string {
	if !j.of.deep || ir.ZeroSize(t) {
		return j.value(depth, t)
	}
	j.w.lines(depth, binEnterText)
	x := j.value(depth, t)
	j.w.lines(depth, binLeaveText)
	return x
}
