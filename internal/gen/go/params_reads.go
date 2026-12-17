package gogen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// stepKind is how a getter marks what it reads absent (see errors.go).
type stepKind uint8

// getStep is one call of a path read through the public getters of a structured parameter.
type getStep struct {
	call    string
	kind    stepKind
	t       ir.TypeRef // what the step reads
	foreign bool       // another package's class: its list is of that package's rt (CODEGEN.md §6.3)
	key     string     // a single ref's key getter call, which a lookup's test compares: written for every ref, resolved or not, of this package or another (CODEGEN.md §5.8)
}

// getterSteps resolves path from root, the type a structured parameter (or self) holds: a record field or precomputed method, a variant's case, then a case's field (CONFORMANCE.md §2.3; DECISIONS 524 (D-STRUCTPARAM)).
func (g *gen) getterSteps(root ir.TypeRef, path []string) []getStep {
	cur := root
	if cur.Kind == types.Optional && cur.Elem != nil {
		cur = *cur.Elem
	}
	out := make([]getStep, 0, len(path))
	for _, seg := range path {
		st, ok := g.getterStep(cur, seg)
		if !ok {
			g.failf(ErrMalformed, noGetterFormat, seg, kindText(cur.Kind), g.at)
			return nil
		}
		out, cur = append(out, st), st.t
	}
	return out
}

// getterStep is the step reading seg of a value of type cur.
func (g *gen) getterStep(cur ir.TypeRef, seg string) (getStep, bool) {
	switch v := cur.Named.(type) {
	case *ir.Record:
		return slotStep(g.names.RecordHook(v).Slots, seg, v.Pkg != g.p.Name)
	case *ir.Variant:
		if cur.Kind == types.Case && cur.Case != nil {
			return slotStep(g.names.CaseHook(v, cur.Case).Slots, seg, v.Pkg != g.p.Name)
		}
		for _, c := range v.Cases {
			if c.Name == seg {
				return getStep{call: dot + g.names.AsName(c) + callSuffix, kind: stepCase, t: ir.TypeRef{Kind: types.Case, Named: v, Case: c}}, true
			}
		}
	}
	return getStep{}, false
}

// slotStep is the getter of the field or precomputed fn seg among a class's hook slots.
func slotStep(slots []ir.GoHookSlot, seg string, foreign bool) (getStep, bool) {
	for _, hs := range slots {
		name := ""
		switch {
		case hs.Field != nil:
			name = hs.Field.Name
		case hs.Fn != nil && hs.Fn.Kind == ir.FnPrecomputed:
			name = hs.Fn.Name
		}
		if name != seg {
			continue
		}
		kind := stepPlain
		switch {
		case hs.Slot.OK:
			kind = stepPair
		case hs.Slot.Optional:
			kind = stepNilable
		}
		st := getStep{call: dot + hs.Slot.Getter + callSuffix, kind: kind, t: hs.Slot.T, foreign: foreign}
		if hs.Slot.Ref != nil && !hs.Slot.List {
			st.key = dot + hs.Slot.KeyGetter + callSuffix
		}
		return st, true
	}
	return getStep{}, false
}

// readArgs are the pure function's arguments, in Reads order, and the statements an optional path needs first (CONFORMANCE.md §2.3: `(x T, xOk bool)` in Go): self's through its storage, a structured parameter's through its getters.
func (g *gen) readArgs(b *body, p *pure) (pre string, args []string) {
	var sb strings.Builder
	for i, r := range p.fn.Reads {
		if idx, ok := r.Root(); ok {
			prm := p.fn.Params[idx]
			args = append(args, g.getterRead(&sb, p, i, p.plan.Locals[prm.Name], prm.Type)...)
			continue
		}
		if b == nil {
			g.failf(ErrMalformed, noSelfFormat, g.at)
			continue
		}
		args = append(args, g.selfRead(&sb, b, p, i)...)
	}
	return sb.String(), args
}

// selfRead is the argument or arguments of the read i of self: through its storage when the path is fields and precomputed fns, else through the getters of self's record.
func (g *gen) selfRead(sb *strings.Builder, b *body, p *pure, i int) []string {
	r := p.fn.Reads[i]
	if !r.Presence && plainPath(b, r.Path) {
		return g.storageRead(sb, b, p, i)
	}
	return g.getterRead(sb, p, i, selfRecv, g.selfType(b))
}

// selfType is the type of self in a method of b: its record, or its case of its variant.
func (g *gen) selfType(b *body) ir.TypeRef {
	switch k := b.key.(type) {
	case *ir.Record:
		return ir.TypeRef{Kind: types.Record, Named: k}
	case *ir.Case:
		return ir.TypeRef{Kind: types.Case, Named: b.variant, Case: k}
	}
	g.failf(ErrMalformed, noCaseSelfFormat, g.at)
	return ir.TypeRef{}
}

// plainPath reports a path of fields, the first possibly a precomputed fn, through records of b's own package: the storage reads it. A field of another package's record is unexported there, so a path into one reads through its getters (CODEGEN.md §5.4).
func plainPath(b *body, path []string) bool {
	fields := b.fields
	for i, seg := range path {
		f := ir.FieldNamed(fields, seg)
		switch {
		case f != nil:
			rec, isRec := f.Type.Named.(*ir.Record)
			if fields = nil; isRec && f.Type.Kind == types.Record && rec.Pkg == b.pkg {
				fields = rec.Fields
			}
		case i == 0 && ir.MethodNamed(b.methods, seg) != nil:
			fields = nil
		default:
			return false
		}
	}
	return true
}

// getterRead is read i through the getters from root: an expression when nothing can be absent, else locals set in nested ifs, one per optional step (CONFORMANCE.md §2.3).
func (g *gen) getterRead(sb *strings.Builder, p *pure, i int, root string, rootT ir.TypeRef) []string {
	r := p.fn.Reads[i]
	steps := g.getterSteps(rootT, r.Path)
	nilable := rootT.Kind == types.Optional
	guarded := r.Presence && !r.Optional && mayBeAbsent(steps, nilable)
	if !r.Optional && !guarded {
		return []string{g.pathValue(r, root, steps, nilable)}
	}
	v, ok := p.plan.Locals[r.Name], ""
	fmt.Fprintf(sb, varFormat, v, g.pureType(r.Type))
	if r.Optional {
		ok = p.plan.OKs[i]
		fmt.Fprintf(sb, varFormat, ok, goBool)
	}
	depth, cur := 0, root
	if nilable {
		fmt.Fprintf(sb, ifNotNilFormat, root)
		depth++
	}
	for j, st := range steps {
		if j == len(steps)-1 {
			break
		}
		next, opened := g.openStep(sb, p, cur, st)
		cur, depth = next, depth+opened
	}
	depth += g.assignLast(readSink{sb, p, r, v, ok}, cur, steps)
	sb.WriteString(strings.Repeat(closeBrace, depth))
	if ok == "" {
		return []string{v}
	}
	return []string{v, ok}
}

// mayBeAbsent reports a path with an optional root or an optional or case step before its last: a presence read through it is false where the path does not hold, and is not one chained expression (CONFORMANCE.md §2.3).
func mayBeAbsent(steps []getStep, nilable bool) bool {
	if nilable && len(steps) > 0 {
		return true
	}
	for _, st := range steps[:max(len(steps)-1, 0)] {
		if st.kind == stepNilable || st.kind == stepCase {
			return true
		}
	}
	return false
}

// openStep opens the block a step that can be absent needs and returns the local it binds, and how many blocks it opened.
func (g *gen) openStep(sb *strings.Builder, p *pure, cur string, st getStep) (string, int) {
	switch st.kind {
	case stepNilable:
		tmp := p.temp(g, tempElem)
		fmt.Fprintf(sb, ifBindFormat, tmp, cur+st.call, tmp)
		return tmp, 1
	case stepCase:
		tmp, ok := p.temp(g, tempElem), p.temp(g, tempOK)
		fmt.Fprintf(sb, ifPairFormat, tmp, ok, cur+st.call, ok)
		return tmp, 1
	case stepPair:
		g.failf(ErrMalformed, pairMidFormat, g.at)
	case stepPlain:
	}
	return cur + st.call, 0
}

// readSink is where a read through getters is assigned: the builder holding its statements, the read, and its value and presence locals.
type readSink struct {
	sb    *strings.Builder
	p     *pure
	r     *ir.Read
	v, ok string
}

// assignLast sets v and ok from the last step on cur: present with a value, or as the step marks it (an optional step's own presence, a presence read's nil test); it returns the blocks it left open.
func (g *gen) assignLast(s readSink, cur string, steps []getStep) int {
	sb, p, r, v, ok := s.sb, s.p, s.r, s.v, s.ok
	if len(steps) == 0 {
		fmt.Fprintf(sb, assignPairFormat, v, ok, g.toPure(r.Type, cur), trueLit)
		return 0
	}
	last := steps[len(steps)-1]
	switch {
	case r.Presence && ok == "":
		fmt.Fprintf(sb, assignLineFormat, v, cur+last.call+nilTest)
	case r.Presence:
		fmt.Fprintf(sb, assignPairFormat, v, ok, cur+last.call+nilTest, trueLit)
	case last.kind == stepPair:
		x, xok := p.temp(g, tempElem), p.temp(g, tempOK)
		fmt.Fprintf(sb, definePairFormat, x, xok, cur+last.call)
		fmt.Fprintf(sb, assignPairFormat, v, ok, g.fromGetter(last, x), xok)
	case last.kind == stepNilable:
		tmp := p.temp(g, tempElem)
		fmt.Fprintf(sb, ifBindFormat, tmp, cur+last.call, tmp)
		fmt.Fprintf(sb, assignPairFormat, v, ok, g.fromGetter(last, tmp), trueLit)
		return 1
	default:
		fmt.Fprintf(sb, assignPairFormat, v, ok, g.fromGetter(last, cur+last.call), trueLit)
	}
	return 0
}

// pathValue is a read nothing can make absent as one expression of the pure type: a presence read tests its last step for nil.
func (g *gen) pathValue(r *ir.Read, root string, steps []getStep, nilable bool) string {
	var sb strings.Builder
	sb.WriteString(root)
	var last getStep
	for _, st := range steps {
		sb.WriteString(st.call)
		last = st
	}
	switch {
	case r.Presence && len(steps) == 0 && nilable:
		return root + nilTest
	case r.Presence:
		return sb.String() + nilTest
	case len(steps) == 0:
		return g.toPure(r.Type, root)
	}
	return g.fromGetter(last, sb.String())
}

// fromGetter is what a getter returned as the pure type. A list of another package is copied into this package's rt: each generated package has its own rt, so the two List types differ (CODEGEN.md §6.3); any other value converts as toPure does.
func (g *gen) fromGetter(st getStep, x string) string {
	if st.t.Kind == types.List && st.foreign {
		return g.rt() + makeList + x + cloneCall + rparen
	}
	return g.toPure(st.t, x)
}
