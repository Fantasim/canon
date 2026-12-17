package progen_test

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// text is r as Canon writes it after Float32 (TYPES.md §7.4).
func (r f32range) text() string {
	op := "..="
	if r.excl {
		op = ".."
	}
	return "(" + r.lo + op + r.hi + ")"
}

// holds tells v inside r, each bound rounded to binary32 as a Float32 refinement's is (TYPES.md §7.4).
func (r f32range) holds(v float32) bool {
	switch {
	case r.lo != "" && v < f32Bound(r.lo):
		return false
	case r.hi == "":
		return true
	case r.excl:
		return v < f32Bound(r.hi)
	}
	return v <= f32Bound(r.hi)
}

// f32Bound is a bound's binary32 value.
func f32Bound(s string) float32 {
	f, _ := strconv.ParseFloat(s, float32Bits)
	return float32(f)
}

// inRangeF32 is a Float32 literal r holds: a bound, its neighbour inside, their middle, or a body value inside.
func (g *fgen) inRangeF32(r f32range) string {
	cands := slices.Clone(bodyFloat32s)
	lo, hi := float32(-math.MaxFloat32), float32(math.MaxFloat32)
	if r.lo != "" {
		lo = f32Bound(r.lo)
	}
	if r.hi != "" {
		hi = f32Bound(r.hi)
	}
	cands = append(cands, lo, hi, math.Nextafter32(lo, hi), math.Nextafter32(hi, lo), lo/f32RangeMid+hi/f32RangeMid)
	var in []float32
	for _, v := range cands {
		if r.holds(v) {
			in = append(in, v)
		}
	}
	return float32Text(progen.Pick(g.r, in))
}

// rangeF32 now and then gives a Float32 parameter or typed let a range refinement (row 61).
func (g *fgen) rangeF32(t *ftype) {
	if t.kind == fkF32 && !t.list && g.r.OneIn(f32RangedOneIn) {
		t.f32r = 1 + g.r.Intn(len(f32Ranges))
	}
}

// f32RangedExpr is an expression at a position that expects a ranged Float32 t (row 61): a branch of an if, a ??
// operand, or any other operand, by form (formF32Any draws one). A literal there, at its top or in a branch, lies in
// the range, which checks it statically; any other value may leave it (E3204) or binary32 (E3202).
func (g *fgen) f32RangedExpr(t ftype, form, depth int) *fnode {
	r := f32Ranges[t.f32r-1]
	if form == formF32Any {
		form = g.r.Intn(f32RangedForms)
	}
	var n *fnode
	switch form {
	case formF32Branch:
		n = g.node(f32Type, tagF32RangedBranch, "(if %s { %s } else { %s })", g.expr(boolType, depth-1), g.f32Operand(r, depth-1), g.f32Operand(r, depth-1))
	case formF32Coalesce:
		n = g.f32Coalesce(r, depth)
	}
	if n == nil {
		return g.f32Operand(r, depth)
	}
	n.alt = leaf(f32Type, g.inRangeF32(r), false)
	return n
}

// f32Coalesce is `self.f ?? d` over an optional Float32 or Float field (rounded where a Float32 is expected), d an
// operand of r; nil without such a field.
func (g *fgen) f32Coalesce(r f32range, depth int) *fnode {
	var opts []fvar
	for _, v := range g.opts {
		if v.ty.kind == fkF32 || v.ty.kind == fkFloat {
			opts = append(opts, v)
		}
	}
	if len(opts) == 0 {
		return nil
	}
	n := g.node(f32Type, tagF32RangedCoalesce, "("+progen.Pick(g.r, opts).name+" ?? %s)", g.f32Operand(r, depth-1))
	n.dflt = n.kids[0]
	return n
}

// f32Operand is a Float32 operand of a ranged position that is no join: a literal r holds, a Float32 or Float variable,
// an operator on two Float32s or two Floats, or Float32(x).
func (g *fgen) f32Operand(r f32range, depth int) *fnode {
	if depth > 0 {
		switch g.r.Intn(f32OperandForms) {
		case 0:
			if v := g.varOf(f32Type); v != nil {
				return v
			}
		case 1:
			if v := g.varOf(floatType); v != nil {
				return v
			}
		case 2:
			return g.arithOf(f32Type, progen.Pick(g.r, arithOps[fkF32]), depth)
		case 3:
			return g.arithOf(floatType, progen.Pick(g.r, arithOps[fkFloat]), depth)
		case 4:
			return g.toF32(f32Type, g.r.OneIn(2), depth)
		}
	}
	return leaf(f32Type, g.inRangeF32(r), false)
}

// edgeKey is now and then, or when g.edge asks for one, an Int key computed at a domain edge (row 82): `k + 1` or
// `k - 1` of an Int parameter, else of any Int variable; nil for another key type or with no such variable.
func (g *fgen) edgeKey(c fcoll) *fnode {
	forced := g.edge
	g.edge = ""
	if c.key.kind != fkInt || forced == "" && !g.r.OneIn(edgeKeyOneIn) {
		return nil
	}
	var params, ints []fvar
	for _, v := range g.scope {
		if v.ty.kind == fkInt && !v.ty.list {
			ints = append(ints, v)
			if isParam(g.fn, v.name) {
				params = append(params, v)
			}
		}
	}
	if len(params) > 0 {
		ints = params
	}
	if len(ints) == 0 {
		return nil
	}
	e := progen.Pick(g.r, edgeForms)
	if forced != "" {
		e = edgeForms[slices.IndexFunc(edgeForms, func(f edgeForm) bool { return f.format == forced })]
	}
	v := progen.Pick(g.r, ints)
	k := leaf(v.ty, v.name, true)
	k.decl = v.ty
	return g.node(intType, e.tag, e.format, k)
}

// edgeValue is now and then an Int test value next to a key of an Int-keyed collection, inside t (row 82): with
// k = key - 1, c[k + 1] reads that key, the in-domain edge; false when it draws none.
func (g *fgen) edgeValue(t ftype) (int64, bool) {
	var keys []string
	for _, c := range g.p.colls {
		if c.key.kind == fkInt {
			keys = append(keys, c.keys...)
		}
	}
	if len(keys) == 0 || !g.r.OneIn(edgeValueOneIn) {
		return 0, false
	}
	k, _ := strconv.Atoi(progen.Pick(g.r, keys))
	v := int64(k) + progen.Pick(g.r, []int64{-1, 1})
	if refined(t) && (v < t.lo || v > t.hi) {
		return 0, false
	}
	return v, true
}

// free tells a call of f unclamped (row 100): one eligible call site in unclampOneIn, or the one g.unclamp asks for.
// Eligible: translated, a ranged parameter, no for over one here or in a callee, so that a test call past a range,
// E3204 at the entry and carried on from as a soft finding, runs no loop past the work its caller reserved.
func (g *fgen) free(f *ffn) bool {
	forced := g.unclamp
	g.unclamp = false
	if f.lookup || f.looped || !slices.ContainsFunc(f.params, func(p fvar) bool { return p.ty.ranged }) {
		return false
	}
	return forced || g.r.OneIn(unclampOneIn)
}

// readsPre tells that a method the source writes reads a precomputed method: gen/cpp refuses that read (E8019
// SelfReadNotAPath), so the package has no cpp emit, which the coverage table counts (row 99).
func (p *fpkg) readsPre(only map[int]bool, keep []bool) bool {
	if len(p.pre) == 0 || !keep[p.declUnits[len(p.enums)]] {
		return false
	}
	for i, f := range p.fns {
		if !f.method || !p.written(i, only, keep) {
			continue
		}
		var b strings.Builder
		p.writeFn(&b, f, "", keep)
		if strings.Contains(b.String(), formulaSelf+formulaPre) {
			return true
		}
	}
	return false
}

// The owed focuses' parameter types and constructs.
func intParam(*fgen) ftype { return intType }
func f32RangedParam(g *fgen) ftype {
	return ftype{kind: fkF32, f32r: 1 + g.r.Intn(len(f32Ranges))}
}

// f32RangedLet is a typed let of a ranged Float32 written by form.
func f32RangedLet(form int) func(g *fgen, depth int) []fstmt {
	return func(g *fgen, depth int) []fstmt {
		t := f32RangedParam(g)
		return g.bindTyped(t, g.f32RangedExpr(t, form, depth))
	}
}

// callWhere calls the last translated fn match accepts that callOf can write, unclamped when free asks it; nil
// without one. The focus's callee, a callee focus, always can.
func callWhere(match func(f *ffn) bool, free bool) func(g *fgen, depth int) *fnode {
	return func(g *fgen, depth int) *fnode {
		defer func() { g.unclamp = false }()
		for k := len(g.p.fns) - 1; k >= 0; k-- {
			if f := g.p.fns[k]; f.method || f.lookup || !match(f) {
				continue
			}
			g.unclamp = free
			if n := g.callOf(k, g.p.fns[k].result, depth); n != nil {
				return n
			}
		}
		return nil
	}
}

// readEdge reads an Int-keyed collection, a map or a keyed list, at the computed key of form (row 82): `c[k + 1]`.
func readEdge(form string) func(g *fgen, depth int) *fnode {
	return func(g *fgen, depth int) *fnode {
		for _, c := range g.p.colls {
			if c.key.kind != fkInt {
				continue
			}
			step, t := "", c.val
			if c.kind == collKeyed {
				step, t = "."+g.p.items[1].name, g.p.items[1].ty
			}
			g.edge = form
			return g.readOf(c, step, "", t, depth)
		}
		return nil
	}
}

// owedFocuses are the focuses of rows 61, 82 and 100, dealt to the short run's case 2 (focusOf); case 3 reads its
// precomputed methods, row 99.
var owedFocuses = []ffocus{
	{tag: tagF32RangedParam, param: f32RangedParam, callee: true},
	focusExpr(tagF32RangedArg, false, nil, callWhere(func(f *ffn) bool {
		return slices.ContainsFunc(f.params, func(p fvar) bool { return p.ty.f32r > 0 })
	}, false)),
	{tag: tagF32RangedBranch, force: f32RangedLet(formF32Branch)},
	{tag: tagF32RangedCoalesce, method: true, force: f32RangedLet(formF32Coalesce)},
	{tag: tagUnclampCallee, param: rangedParam, unlooped: true, callee: true},
	focusExpr(tagUnclamped, false, nil, callWhere(func(f *ffn) bool {
		return !f.looped && slices.ContainsFunc(f.params, func(p fvar) bool { return p.ty.ranged })
	}, true)),
	focusMany(tagEdgeKeys, intParam, readEdge(edgeNext)),
	focusMany(tagEdgeKeys, intParam, readEdge(edgePrev)),
}

// TestFormulasOwed is DECISIONS 640 (D-FUZZOWED): rows 61, 82, 99 and 100 are rows of the coverage table, each met by the short run of every gate seed.
func TestFormulasOwed(t *testing.T) {
	for _, row := range owedConstructs {
		if !slices.Contains(formulaCoverage, row) {
			t.Errorf("the coverage table has no row %s", row)
		}
	}
	seeds := formulaGateSeeds
	if !slices.Contains(seeds, *flagSeed) {
		seeds = append([]uint64{*flagSeed}, seeds...)
	}
	for _, seed := range seeds {
		first := caseSeed(suiteFormulas, 0) - *flagSeed + seed
		got := constructsOf(first, shortFormulas)
		for _, row := range owedConstructs {
			if got[row] == 0 {
				t.Errorf("seed %d: the first %d cases generate no %s", seed, shortFormulas, row)
			}
		}
	}
}

// TestFormulaCppExclusion pins row 99 (DECISIONS 640): a package has no cpp emit exactly when a method it writes reads
// a precomputed method, and the coverage table counts it then.
func TestFormulaCppExclusion(t *testing.T) {
	met := 0
	for i := range rangedCases {
		p := genFormulaPkg(caseSeed(suiteFormulas, i), i)
		src := string(p.source(nil, p.all()))
		reads := strings.Contains(src, formulaSelf+formulaPre)
		if strings.Contains(src, emitCppWord) == reads {
			t.Errorf("case %d: a method reads a precomputed method %t, cpp emit %t", i, reads, !reads)
		}
		if p.constructs()[tagPreNoCpp] != boolInt(reads) {
			t.Errorf("case %d: %s counted %d, a precomputed method read %t", i, tagPreNoCpp, p.constructs()[tagPreNoCpp], reads)
		}
		met += boolInt(reads)
	}
	t.Logf("%d of %d cases have no cpp emit (%s)", met, rangedCases, tagPreNoCpp)
}

// owedTags are the owed constructs a call of f holds: an argument at a ranged Float32 (row 61), arguments unclamped
// (row 100).
func owedTags(f *ffn, free bool) []string {
	var tags []string
	for _, p := range f.params {
		if p.ty.f32r > 0 {
			tags = append(tags, tagF32RangedArg)
		}
	}
	if free {
		tags = append(tags, tagUnclamped)
	}
	return tags
}

// optFloat tells an optional Float32 or Float field, which f32Coalesce reads.
func optFloat(f ffield) bool {
	return f.shape == shapeOptional && (f.ty.kind == fkF32 || f.ty.kind == fkFloat)
}

// unrange is t with the range of the first of kids that reads a ranged Float32, whose join then writes each Float32
// literal of kids, nested joins included, as Float32(lit): the checker holds a literal joined with a ranged operand
// to its range, as refit's Int literals are, and a conversion to none (row 61).
func unrange(kids []*fnode, t ftype) ftype {
	i := slices.IndexFunc(kids, func(k *fnode) bool { return k.decl.f32r > 0 })
	if i < 0 {
		return t
	}
	for _, k := range kids {
		convertF32(k)
	}
	t.f32r = kids[i].decl.f32r
	return t
}

// convertF32 writes n, a Float32 literal, as Float32(lit), and so each one of a nested join.
func convertF32(n *fnode) {
	switch {
	case n.joinAt > 0:
		for _, k := range n.kids[n.joinAt-1:] {
			convertF32(k)
		}
	case len(n.kids) == 0 && !n.anchored && n.ty.kind == fkF32:
		n.format, n.anchored = f32Call+n.format+")", true
	}
}
