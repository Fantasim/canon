package progen_test

import (
	"slices"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// ffocus is a construct a fn holds first, so that every run of shortFormulas cases from case 0
// holds every rare row of the coverage table, whatever its seed: the fn is a method, or its first
// parameter is of param's type, and force writes the construct.
type ffocus struct {
	tag      string
	method   bool
	param    func(g *fgen) ftype
	force    func(g *fgen, depth int) []fstmt
	last     string // the final return: tagIfElse or tagElseIf
	unlooped bool   // no for over a ranged parameter, so that a caller may pass it unclamped (free)
	callee   bool   // a focus's callee: no list parameter and calleeWorkCap, so that any focus fn can call it
}

// fneeds is what a package's focuses need of it: a record, its variant, an optional field, an
// optional Float32 field and a nested record, a lookup to call, a collection keyed by Int.
type fneeds struct{ record, variant, optional, optF32, sub, lookup, intKey bool }

// focusOf is the focus of fn k of case i: the focuses are dealt minFormulaFns to each of the
// short run's cases; nil past them, so a long run draws its constructs at their own rates.
func focusOf(i, k int) *ffocus {
	at := i*minFormulaFns + k
	if i >= shortFormulas || k >= minFormulaFns || at >= len(focuses) {
		return nil
	}
	return &focuses[at]
}

func needsOf(i int) fneeds {
	var n fneeds
	for k := range minFormulaFns {
		if f := focusOf(i, k); f != nil {
			n.record = n.record || f.method
			n.optional = n.optional || f.tag == tagOptional
			n.variant = n.variant || f.tag == tagIs
			n.sub = n.sub || f.tag == tagNested
			n.lookup = n.lookup || f.tag == tagLookupCall
			n.optF32 = n.optF32 || f.tag == tagF32RangedCoalesce
			n.intKey = n.intKey || f.tag == tagEdgeKeys
		}
	}
	return n
}

// bind is a let of n, which its construct then holds; none when n is nil.
func (g *fgen) bind(n *fnode) []fstmt {
	if n == nil || g.budget < 1 {
		return nil
	}
	g.budget--
	s := fstmt{unit: g.unit(), tag: tagLet, bound: &fvar{name: g.letName(), ty: n.ty}, expr: n}
	if refined(n.decl) {
		s.bound.ty = n.decl
	}
	g.scope = append(g.scope, *s.bound)
	return []fstmt{s}
}

// focusExpr is a focus whose construct is an expression, bound by a let.
func focusExpr(tag string, method bool, param func(*fgen) ftype, n func(g *fgen, depth int) *fnode) ffocus {
	return ffocus{tag: tag, method: method, param: param, force: func(g *fgen, depth int) []fstmt { return g.bind(n(g, depth)) }}
}

// focusMany binds each expression of ns, the constructs a short run of some seeds would miss.
func focusMany(tag string, param func(*fgen) ftype, ns ...func(g *fgen, depth int) *fnode) ffocus {
	return ffocus{tag: tag, param: param, force: func(g *fgen, depth int) []fstmt {
		var out []fstmt
		for _, n := range ns {
			out = append(out, g.bind(n(g, depth))...)
		}
		return out
	}}
}

// focusAssign declares a numeric var, then assigns it by the op of tag.
func focusAssign(tag string) ffocus {
	return ffocus{tag: tag, force: func(g *fgen, depth int) []fstmt {
		if g.budget < 2 {
			return nil
		}
		v := g.declVar(ftype{kind: progen.Pick(g.r, assignKinds)}, depth)
		op := assignNumeric[slices.IndexFunc(assignNumeric, func(o assignOp) bool { return o.tag == tag })]
		g.budget -= 2
		return []fstmt{v, g.assignOf(*v.bound, op, depth)}
	}}
}

// focusLoop is a for over head, its body first holding first's statement when given.
func focusLoop(tag string, param func(*fgen) ftype, head func(*fgen) (fhead, bool), first fstmtProd) ffocus {
	return ffocus{tag: tag, param: param, force: func(g *fgen, depth int) []fstmt {
		h, ok := head(g)
		if !ok {
			return nil
		}
		out, _ := g.loopOf(h, first, depth)
		return out
	}}
}

// readOn reads the collection of kind by the method given (none: `c[k]`) at its first value.
func readOn(kind, method string) func(*fgen, int) *fnode {
	return func(g *fgen, depth int) *fnode {
		c := g.p.colls[slices.IndexFunc(g.p.colls, func(c fcoll) bool { return c.kind == kind })]
		step, t := "", c.val
		switch kind {
		case collTable:
			step, t = "."+g.p.rows[0].name, g.p.rows[0].ty
		case collKeyed:
			step, t = "."+g.p.items[1].name, g.p.items[1].ty
		}
		return g.readOf(c, step, method, t, depth)
	}
}

// hasOn tests a key of the collection of kind: hasKey, or a map's contains or in.
func hasOn(kind, tag string) func(*fgen, int) *fnode {
	return func(g *fgen, depth int) *fnode {
		c := g.p.colls[slices.IndexFunc(g.p.colls, func(c fcoll) bool { return c.kind == kind })]
		if tag == tagIn {
			return g.node(boolType, tagIn, "(%s in "+c.name+")", leaf(c.key, progen.Pick(g.r, c.keys), false))
		}
		return g.hasOf(c, false, depth)
	}
}

// arithOn is t's arithmetic operator of construct tag; minMaxOn and toIntOn their builtins.
func arithOn(t ftype, tag string) func(*fgen, int) *fnode {
	op := arithOps[t.kind][slices.IndexFunc(arithOps[t.kind], func(o arithOp) bool { return o.tag == tag })]
	return func(g *fgen, depth int) *fnode { return g.arithOf(t, op, depth) }
}

func prodOn(p fprod, t ftype) func(*fgen, int) *fnode {
	return func(g *fgen, depth int) *fnode { return p(g, t, depth) }
}

func bitsOn(name string) func(*fgen, int) *fnode {
	return func(g *fgen, depth int) *fnode { return g.bitsOf(intType, name, depth) }
}

func minMaxOn(t ftype, name string) func(*fgen, int) *fnode {
	return func(g *fgen, depth int) *fnode { return g.minMaxOf(t, name, depth) }
}

func toIntOn(name string) func(*fgen, int) *fnode {
	return func(g *fgen, depth int) *fnode { return g.toIntOf(intType, name, floatType, depth) }
}

// The parameter types a focus asks for.
func boolParam(*fgen) ftype     { return boolType }
func f32Param(*fgen) ftype      { return f32Type }
func stringParam(*fgen) ftype   { return ftype{kind: fkString} }
func listParam(g *fgen) ftype   { return g.listType() }
func enumParam(g *fgen) ftype   { return ftype{kind: fkEnum, enum: g.r.Intn(len(g.p.enums))} }
func rangedParam(g *fgen) ftype { t := intType; g.refineAs(&t, 1); return t }
func sizedParam(g *fgen) ftype  { t := intType; g.refineAs(&t, 0); return t }
func loopedParam(g *fgen) ftype {
	lo := int64(g.r.Intn(2*rangeSpan+1) - rangeSpan)
	return ftype{kind: fkInt, ranged: true, lo: lo, hi: lo + 1 + int64(g.r.Intn(maxParamSpan))}
}
func firstListElem(g *fgen) ftype { return g.lists[0].ty.elem().base() }

// focuses are dealt to the fns of each case (focusOf), minFormulaFns to a case: the rows of the
// coverage table a run of shortFormulas cases would otherwise miss now and then.
var focuses = slices.Concat(baseFocuses[:owedFocusAt], owedFocuses, baseFocuses[owedFocusAt:])

// baseFocuses are the focuses of the v0.3 and v0.4 rows; the last one falls to case preCase.
var baseFocuses = []ffocus{
	focusExpr(tagOptional, true, nil, func(g *fgen, depth int) *fnode {
		if len(g.opts) == 0 {
			return nil
		}
		return prodOptional(g, progen.Pick(g.r, g.opts).ty.base(), depth)
	}),
	focusExpr(tagIs, true, nil, func(g *fgen, depth int) *fnode { return prodIs(g, boolType, depth) }),
	focusExpr(tagNested, true, nil, func(g *fgen, _ int) *fnode { return g.selfRead(tagNested) }),
	focusExpr(tagBoolCompare, false, boolParam, func(g *fgen, depth int) *fnode { return g.compareBools(boolType, depth) }),
	focusMany("templates", f32Param, func(g *fgen, depth int) *fnode { return g.specTemplate(tagTemplateSpec, depth) },
		func(g *fgen, depth int) *fnode { return g.specTemplate(tagTemplateHex, depth) },
		func(g *fgen, depth int) *fnode { return g.partTemplate(fkFloat, tagTemplateSpec, depth) },
		func(g *fgen, depth int) *fnode { return g.partTemplate(fkF32, "", depth) }),
	{tag: tagParam + tagRanged, param: rangedParam},
	{tag: tagParam + tagSized, param: sizedParam},
	focusExpr(tagLookupCall, false, nil, func(g *fgen, depth int) *fnode {
		k := slices.IndexFunc(g.p.fns, func(f *ffn) bool { return f.lookup })
		if k < 0 {
			return nil
		}
		return g.callOf(k, g.p.fns[k].result, depth)
	}),
	withLast(focusMany("intOps", stringParam, bitsOn(bitFns[0]), bitsOn(bitFns[1]), bitsOn(bitFns[2]),
		arithOn(intType, "mod"), arithOn(intType, "div")), tagIfElse),
	withLast(focusMany("toInt", nil, toIntOn("Int"), toIntOn("floor"), toIntOn("ceil"), toIntOn("round"),
		func(g *fgen, depth int) *fnode { return g.toF32(f32Type, true, depth) },
		func(g *fgen, depth int) *fnode { return g.toF32(f32Type, false, depth) }), tagElseIf),
	focusAssign("assign"), focusAssign("assignAdd"), focusAssign("assignSub"), focusAssign("assignMul"), focusAssign("assignDiv"),
	focusLoop(tagForParam, loopedParam, (*fgen).paramHead, nil),
	focusLoop(tagForList, listParam, (*fgen).listHead, nil),
	focusLoop(tagBreak, nil, (*fgen).rangeHead, func(g *fgen, depth int) ([]fstmt, bool) { return g.jumpOf(tagBreak, depth), true }),
	focusLoop(tagContinue, nil, (*fgen).rangeHead, func(g *fgen, depth int) ([]fstmt, bool) { return g.jumpOf(tagContinue, depth), true }),
	focusLoop(tagLoopReturn, nil, (*fgen).rangeHead, genEarlyReturn),
	{tag: tagMatchStmt, param: enumParam, force: func(g *fgen, depth int) []fstmt { out, _ := g.matchStmt(wildNo, depth); return out }},
	{tag: tagMatchWildStmt, param: enumParam, force: func(g *fgen, depth int) []fstmt { out, _ := g.matchStmt(wildYes, depth); return out }},
	focusMany("readsByKey", nil, readOn(collTable, methodGet), readOn(collTable, methodFind), readOn(collKeyed, methodGet),
		readOn(collKeyed, methodFind), readOn(collMap, methodGet)),
	focusMany("readsDirect", nil, readOn(collTable, ""), readOn(collKeyed, ""), readOn(collMap, ""),
		hasOn(collTable, tagHas+collTable), hasOn(collKeyed, tagHas+collKeyed), hasOn(collMap, tagIn), hasOn(collMap, tagContains)),
	focusExpr(tagListIndex, false, listParam, func(g *fgen, depth int) *fnode { return prodListIndex(g, firstListElem(g), depth) }),
	focusExpr(tagListLen, false, listParam, func(g *fgen, depth int) *fnode { return prodListLen(g, intType, depth) }),
	focusMany("f32Arith", f32Param, arithOn(f32Type, "add"), arithOn(f32Type, "sub"), arithOn(f32Type, "mul"), arithOn(f32Type, "div"),
		minMaxOn(f32Type, tagMin), minMaxOn(f32Type, tagMax), func(g *fgen, depth int) *fnode { return prodSqrt(g, f32Type, depth) }),
	focusMany("f32More", f32Param, prodOn(prodNeg, f32Type), prodOn(prodAbs, f32Type), prodOn(prodClamp, f32Type)),
	focusMany("floats", f32Param, prodOn(prodSqrt, floatType), func(g *fgen, depth int) *fnode { return g.pow(floatType, true, depth) },
		prodOn(prodWiden, floatType), prodOn(prodMixed, floatType), prodOn(prodToFloat, floatType)),
	{tag: tagF32Store, param: f32Param, force: func(g *fgen, depth int) []fstmt { return g.bindTyped(f32Type, g.forcedStore(depth)) }},
	focusExpr(tagPreRead, true, nil, func(g *fgen, _ int) *fnode { return g.selfRead(tagPreRead) }), // case preCase: its record has precomputed methods
}

// withLast is f asking for the final return last too.
func withLast(f ffocus, last string) ffocus {
	f.last = last
	return f
}

// bindTyped is a let of n written at type t, a storage point.
func (g *fgen) bindTyped(t ftype, n *fnode) []fstmt {
	out := g.bind(n)
	if len(out) > 0 {
		out[0].typed, out[0].bound.ty = true, t
		g.scope[len(g.scope)-1].ty = t
	}
	return out
}

// selfRead is a read of self the scope holds as tag says (a nested path, a precomputed method),
// or nil: case preCase is the one of a short run whose record has precomputed methods.
func (g *fgen) selfRead(tag string) *fnode {
	i := slices.IndexFunc(g.scope, func(v fvar) bool { return v.tag == tag })
	if i < 0 {
		return nil
	}
	n := leaf(g.scope[i].ty, g.scope[i].name, true)
	n.decl, n.tag = g.scope[i].ty, tag
	return n
}
