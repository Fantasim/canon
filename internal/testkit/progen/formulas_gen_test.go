package progen_test

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fgen generates one package: its source of draws, the package, and the scope of the fn being
// written (its parameters, the fields of self, its lets), with the fns it may call.
type fgen struct {
	r       *progen.Rand
	p       *fpkg
	scope   []fvar
	opts    []fvar // the optional fields of self, read through ??
	variant string // the variant-typed field of self, tested by is
	fn      *ffn
	safe    bool    // a lookup's body: no operation that can fail over its whole domain (SPEC §9.4)
	results []ftype // the round of result types resultType draws from
	letNum  int
}

// genFormulaPkg is case i's package, from its seed alone (DECISIONS 546 (D-FUZZFORMULAS)).
func genFormulaPkg(seed uint64, i int) *fpkg {
	g := &fgen{r: progen.NewRand(seed), p: &fpkg{name: fmt.Sprintf("%s%d", formulaPkgPrefix, i), num: i, seed: seed}}
	for k := range g.r.Intn(maxFormulaEnums + 1) {
		g.genEnum(k)
	}
	if g.r.Intn(recordOneIn) != 0 || i%preEvery == preCase {
		g.genFields(i%preEvery == preCase)
	}
	n := minFormulaFns + g.r.Intn(maxFormulaFns-minFormulaFns+1)
	for range n {
		g.genFn()
	}
	g.genCalls()
	for range len(g.p.enums) + 1 {
		g.p.declUnits = append(g.p.declUnits, g.unit())
	}
	for range g.p.fns {
		g.p.fnUnits = append(g.p.fnUnits, g.unit())
	}
	return g.p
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
	for {
		t := ftype{kind: progen.Pick(g.r, typeKinds)}
		switch {
		case t.kind == fkEnum && len(g.p.enums) == 0:
			continue
		case t.kind == fkEnum:
			t.enum = g.r.Intn(len(g.p.enums))
		case t.kind == fkInt:
			g.refine(&t)
		}
		return t
	}
}

// resultType is the next result type of a shuffled round of every kind, sized and range-refined
// Int included, so that each package returns each of them once its fns outnumber them.
func (g *fgen) resultType() ftype {
	if len(g.results) == 0 {
		for _, choice := range resultChoices {
			t := ftype{kind: choice.kind}
			switch {
			case choice.kind == fkEnum && len(g.p.enums) == 0:
				continue
			case choice.kind == fkEnum:
				t.enum = g.r.Intn(len(g.p.enums))
			case choice.refine >= 0:
				g.refineAs(&t, choice.refine)
			}
			g.results = append(g.results, t)
		}
		for i := len(g.results) - 1; i > 0; i-- {
			j := g.r.Intn(i + 1)
			g.results[i], g.results[j] = g.results[j], g.results[i]
		}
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
	return t.kind == fkBool || t.kind == fkEnum || t.kind == fkInt && (t.sized != "" || t.ranged)
}

// genFn adds a fn: a lookup now and then, a method when the package has a record, else a
// package-level translated fn, which always takes a parameter no signature bounds.
func (g *fgen) genFn() {
	k := len(g.p.fns)
	f := &ffn{name: fmt.Sprintf("%s%d", formulaFn, k)}
	switch {
	case g.r.OneIn(lookupOneIn):
		g.genLookup(f)
	case len(g.p.fields) > 0 && g.r.OneIn(methodOneIn):
		f.name = fmt.Sprintf("%s%d", formulaMethod, k)
		f.method = true
	}
	if !f.lookup {
		g.genParams(f)
		f.result = g.resultType()
	}
	g.enter(f, f.method)
	g.genBody(f)
	g.p.fns = append(g.p.fns, f)
}

func (g *fgen) genParams(f *ffn) {
	n := 1 + g.r.Intn(maxFormulaParams)
	for k := range n {
		t := g.genType()
		if k == n-1 && !slices.ContainsFunc(f.params, func(v fvar) bool { return !finite(v.ty) }) && finite(t) {
			t = ftype{kind: progen.Pick(g.r, openKinds)}
		}
		f.params = append(f.params, fvar{name: paramNames[k], ty: t})
	}
}

// genLookup makes f a lookup: one or two finite parameters, few cells, an Int or enum result.
func (g *fgen) genLookup(f *ffn) {
	f.lookup = true
	f.name = fmt.Sprintf("%s%d", formulaLookup, len(g.p.fns))
	for k := range 1 + g.r.Intn(maxLookupParams) {
		t := ftype{kind: fkInt, ranged: true, hi: int64(g.r.Intn(lookupSpan) + 1)}
		switch {
		case g.r.OneIn(2) && len(g.p.enums) > 0:
			t = ftype{kind: fkEnum, enum: g.r.Intn(len(g.p.enums))}
		case g.r.OneIn(2):
			t = ftype{kind: fkBool}
		}
		f.params = append(f.params, fvar{name: paramNames[k], ty: t})
	}
	f.result = ftype{kind: fkInt}
	if len(g.p.enums) > 0 && g.r.OneIn(2) {
		f.result = ftype{kind: fkEnum, enum: g.r.Intn(len(g.p.enums))}
	}
}

// genBody writes lets and early returns, then the final return: a plain one or an if/else.
func (g *fgen) genBody(f *ffn) {
	depth := maxFormulaDepth
	if g.safe {
		depth = lookupDepth
	}
	for range g.r.Intn(maxFormulaStmts + 1) {
		if g.safe {
			break
		}
		if g.r.OneIn(2) {
			f.body = append(f.body, g.genLet(depth))
			continue
		}
		f.body = append(f.body, fstmt{unit: g.unit(), tag: tagEarlyReturn, cond: g.expr(boolType, depth), expr: g.expr(f.result, depth)})
	}
	f.last = fstmt{unit: -1, expr: g.expr(f.result, depth)}
	if !g.safe && g.r.OneIn(ifElseOneIn) {
		f.last.tag = tagIfElse
		f.last.cond, f.last.other = g.expr(boolType, depth), g.expr(f.result, depth)
		if g.r.OneIn(2) {
			f.last.tag = tagElseIf
			f.last.cond2, f.last.expr2 = g.expr(boolType, depth), g.expr(f.result, depth)
		}
	}
}

// genLet binds a new local: untyped, or typed with its type's refinement (a storage point).
func (g *fgen) genLet(depth int) fstmt {
	t := g.genType()
	s := fstmt{unit: g.unit(), bound: &fvar{name: fmt.Sprintf("%s%d", formulaLet, g.letNum), ty: t}}
	g.letNum++
	s.typed = t.kind == fkEnum || t.sized != "" || t.ranged || g.r.OneIn(2)
	et := t
	s.tag = tagLetTyped
	if !s.typed {
		s.tag, et = tagLet, t.base()
	}
	s.expr = g.expr(et, depth)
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
