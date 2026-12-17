package progen_test

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fgen generates one package: its source of draws, the package, and the scope of the fn being
// written (its parameters, the fields of self, its lets), with the fns it may call.
type fgen struct {
	r         *progen.Rand
	p         *fpkg
	scope     []fvar
	lists     []fvar // the list parameters, which only a list position reads
	vars      []fvar // the vars in scope, which an assignment writes
	opts      []fvar // the optional fields of self, read through ??
	variant   string // the variant-typed field of self, tested by is
	fn        *ffn
	safe      bool    // a lookup's body: no operation that can fail over its whole domain (SPEC §9.4)
	results   []ftype // the round of result types resultType draws from
	letNum    int
	varNum    int
	binderNum int
	loops     int    // the fors enclosing the statement being written
	in32      bool   // a Float expression where a Float32 is expected: no literal past binary32
	last      string // the final return a focus asks for: tagIfElse, tagElseIf or any
	budget    int    // the work the rest of the block may still do (genFor)
	edge      string // the computed key the next key asks for (edgeKey), "" for none
	unclamp   bool   // the next call passes its arguments unclamped when it may (free)
	unlooped  bool   // the fn runs no for over a ranged parameter, nor calls one that does
	cap       int    // the work the fn may do: fnWorkCap, calleeWorkCap for a focus's callee
}

// genFormulaPkg is case i's package, from its seed alone (DECISIONS 546 (D-FUZZFORMULAS)).
func genFormulaPkg(seed uint64, i int) *fpkg {
	g := &fgen{r: progen.NewRand(seed), p: &fpkg{name: fmt.Sprintf("%s%d", formulaPkgPrefix, i), num: i, seed: seed}}
	for k := range 1 + g.r.Intn(maxFormulaEnums) {
		g.genEnum(k)
	}
	needs := needsOf(i)
	if g.r.Intn(recordOneIn) != 0 || i%preEvery == preCase || needs.record {
		g.genFields(i%preEvery == preCase, needs)
	}
	g.genColls(needs.intKey)
	if needs.lookup {
		g.genFn(&ffocus{tag: tagLookup})
	}
	n := minFormulaFns + g.r.Intn(maxFormulaFns-minFormulaFns+1)
	for k := range n {
		g.genFn(focusOf(i, k))
	}
	g.genCalls()
	for range len(g.p.enums) + 2 {
		g.p.declUnits = append(g.p.declUnits, g.unit())
	}
	for range g.p.fns {
		g.p.fnUnits = append(g.p.fnUnits, g.unit())
	}
	return g.p
}

// letName is the next local's name.
func (g *fgen) letName() string {
	g.letNum++
	return fmt.Sprintf("%s%d", formulaLet, g.letNum-1)
}

func (g *fgen) unit() int {
	g.p.units++
	return g.p.units - 1
}

func (g *fgen) genEnum(k int) {
	n := minMembers + g.r.Intn(maxMembers-minMembers+1)
	e := fenum{name: fmt.Sprintf("%s%d", formulaEnum, k), ordered: g.r.OneIn(2), members: slices.Clone(memberNames[:n])}
	g.p.enums = append(g.p.enums, e)
}

// genType is a parameter's, field's, let's or result's type.
func (g *fgen) genType() ftype {
	t := ftype{kind: progen.Pick(g.r, typeKinds)}
	switch t.kind {
	case fkEnum:
		t.enum = g.r.Intn(len(g.p.enums))
	case fkInt:
		g.refine(&t)
	}
	return t
}

// paramType is a translated fn's parameter type: genType's, or a list now and then.
func (g *fgen) paramType() ftype {
	if g.r.OneIn(listParamOneIn) {
		return g.listType()
	}
	t := g.genType()
	g.rangeF32(&t)
	return t
}

// resultType is the next result type of a shuffled round of every kind, sized and range-refined
// Int included, so that each package returns each of them once its fns outnumber them.
func (g *fgen) resultType() ftype {
	if len(g.results) == 0 {
		for _, choice := range resultChoices {
			t := ftype{kind: choice.kind}
			switch {
			case choice.kind == fkEnum:
				t.enum = g.r.Intn(len(g.p.enums))
			case choice.refine >= 0:
				g.refineAs(&t, choice.refine)
			}
			g.results = append(g.results, t)
		}
		shuffle(g, g.results)
	}
	t := g.results[0]
	g.results = g.results[1:]
	return t
}

// refine sometimes gives an integer a sized type or a range refinement.
func (g *fgen) refine(t *ftype) { g.refineAs(t, g.r.Intn(refineChoices)) }

// refineAs gives an integer a sized type (choice 0), a range refinement (1), or nothing.
func (g *fgen) refineAs(t *ftype, choice int) {
	switch choice {
	case 0:
		s := progen.Pick(g.r, sizedInts)
		t.sized = s.name
		t.lo, t.hi = s.lo, s.hi
	case 1:
		t.ranged = true
		t.lo = int64(g.r.Intn(2*rangeSpan+1) - rangeSpan)
		t.hi = t.lo + int64(g.r.Intn(rangeSpan))
	}
}

// finite tells a parameter type whose values a signature lists (SPEC §9.4).
func finite(t ftype) bool {
	return !t.list && (t.kind == fkBool || t.kind == fkEnum || t.kind == fkInt && (t.sized != "" || t.ranged))
}

// genFn adds a fn: a lookup now and then, a method when the package has a record, else a
// package-level translated fn, which always takes a parameter no signature bounds. A focus
// (focusOf) makes it hold its construct first.
func (g *fgen) genFn(focus *ffocus) {
	k := len(g.p.fns)
	f := &ffn{name: fmt.Sprintf("%s%d", formulaFn, k)}
	switch {
	case focus != nil && focus.tag == tagLookup || focus == nil && g.r.OneIn(lookupOneIn):
		g.genLookup(f)
	case len(g.p.fields) > 0 && (focus != nil && focus.method || focus == nil && g.r.OneIn(methodOneIn)):
		f.name = fmt.Sprintf("%s%d", formulaMethod, k)
		f.method = true
	}
	if !f.lookup {
		g.genParams(f, focus)
		f.result = g.resultType()
	}
	g.enter(f, f.method)
	g.cap = fnWorkCap
	if focus != nil && focus.callee {
		g.cap = calleeWorkCap
	}
	g.budget = g.cap - 1 // the final return's own step
	g.last, g.unlooped = "", false
	if focus != nil {
		g.last, g.unlooped = focus.last, focus.unlooped
	}
	if focus != nil && focus.force != nil {
		f.body = focus.force(g, maxFormulaDepth)
	}
	g.genBody(f)
	if f.lookup {
		f.work = 0
	}
	g.p.fns = append(g.p.fns, f)
}

// genParams gives f one to three parameters, the first of the type a focus asks for.
func (g *fgen) genParams(f *ffn, focus *ffocus) {
	n := 1 + g.r.Intn(maxFormulaParams)
	forced := focus != nil && focus.param != nil
	if forced {
		n = max(n, 2)
	}
	for k := range n {
		t := g.paramType()
		for t.list && focus != nil && focus.callee {
			t = g.paramType() // every argument of a callee's call is then written (callOf)
		}
		if k == 0 && forced {
			t = focus.param(g)
		}
		ps := append(slices.Clone(f.params), fvar{ty: t})
		if k == n-1 && (forced || !slices.ContainsFunc(ps, open) || !slices.ContainsFunc(ps, scalar)) {
			t = ftype{kind: progen.Pick(g.r, openKinds)}
		}
		f.params = append(f.params, fvar{name: paramNames[k], ty: t})
	}
}

// open tells a parameter no signature bounds, a list included: a translated fn takes one.
func open(v fvar) bool { return !finite(v.ty) }

// scalar tells a parameter the scope of the body holds: every fn takes one.
func scalar(v fvar) bool { return !v.ty.list }

// genLookup makes f a lookup: one or two finite parameters, few cells, an Int or enum result.
func (g *fgen) genLookup(f *ffn) {
	f.lookup = true
	f.name = fmt.Sprintf("%s%d", formulaLookup, len(g.p.fns))
	for k := range 1 + g.r.Intn(maxLookupParams) {
		t := ftype{kind: fkInt, ranged: true, hi: int64(g.r.Intn(lookupSpan) + 1)}
		switch {
		case g.r.OneIn(2):
			t = ftype{kind: fkEnum, enum: g.r.Intn(len(g.p.enums))}
		case g.r.OneIn(2):
			t = ftype{kind: fkBool}
		}
		f.params = append(f.params, fvar{name: paramNames[k], ty: t})
	}
	f.result = ftype{kind: fkInt}
	if g.r.OneIn(2) {
		f.result = ftype{kind: fkEnum, enum: g.r.Intn(len(g.p.enums))}
	}
}

// genBody writes its statements (bodyStmts), then the final return: a plain one or an if/else.
// f's work is what the body spent of its cap.
func (g *fgen) genBody(f *ffn) {
	depth := maxFormulaDepth
	if g.safe {
		depth = lookupDepth
	}
	for range g.r.Intn(maxFormulaStmts + 1) {
		if g.safe {
			break
		}
		f.body = append(f.body, g.genStmt(bodyStmts, depth)...)
	}
	f.last = fstmt{unit: -1, expr: g.storeExpr(f.result, depth)}
	if !g.safe && (g.last != "" || g.r.OneIn(ifElseOneIn)) {
		f.last.tag = tagIfElse
		f.last.cond, f.last.other = g.expr(boolType, depth), g.storeExpr(f.result, depth)
		if g.last == tagElseIf || g.last == "" && g.r.OneIn(2) {
			f.last.tag = tagElseIf
			f.last.cond2, f.last.expr2 = g.expr(boolType, depth), g.storeExpr(f.result, depth)
		}
	}
	f.work = g.cap - g.budget
}

// genLet binds a new local: untyped, or typed with its type's refinement (a storage point).
// A Float32 one now and then carries a range refinement (rangeF32).
func (g *fgen) genLet(depth int) fstmt {
	t := g.genType()
	g.rangeF32(&t)
	return g.genLetOf(t, depth)
}

// genLetOf is genLet of a local of type t.
func (g *fgen) genLetOf(t ftype, depth int) fstmt {
	s := fstmt{unit: g.unit(), bound: &fvar{name: g.letName(), ty: t}}
	s.typed = t.kind == fkEnum || t.sized != "" || t.ranged || t.f32r > 0 || g.r.OneIn(2)
	s.tag = tagLetTyped
	switch {
	case s.typed:
		s.expr = g.storeExpr(t, depth)
	case t.kind == fkF32:
		s.tag, s.expr = tagLet, g.anchor(g.expr(t.base(), depth))
	default:
		s.tag, s.expr = tagLet, g.expr(t.base(), depth)
	}
	if !s.typed {
		s.bound.ty = s.expr.decl
		if !refined(s.expr.decl) {
			s.bound.ty = t.base()
		}
	}
	g.scope = append(g.scope, *s.bound)
	return s
}

// genCalls gives every fn its test calls: a method on one of the receivers (CONFORMANCE.md §6.1).
func (g *fgen) genCalls() {
	for k, f := range g.p.fns {
		for range formulaCalls {
			c := fcall{unit: g.unit(), fn: k, recv: g.r.Intn(formulaRecvs)}
			for _, v := range f.params {
				c.args = append(c.args, g.value(v.ty))
			}
			g.p.calls = append(g.p.calls, c)
		}
	}
}
