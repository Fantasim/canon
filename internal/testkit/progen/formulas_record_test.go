package progen_test

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// fshape is what a field of the record holds: a scalar, an optional scalar, the nested record
// or the variant.
type fshape uint8

const (
	shapePlain fshape = iota
	shapeOptional
	shapeSub
	shapeVariant
)

// ffield is a field of the record: its name, its scalar type (plain or optional) and its shape.
type ffield struct {
	name  string
	ty    ftype
	shape fshape
}

// genFields gives the package its record: scalar and optional fields, a nested record and a
// variant now and then or when needs asks, and with pre precomputed methods, read like fields
// (gen/cpp refuses that read, E8019 SelfReadNotAPath, so such a package has no cpp emit).
func (g *fgen) genFields(pre bool, needs fneeds) {
	hasSub, hasVar := g.r.OneIn(2) || needs.sub, g.r.OneIn(2) || needs.variant
	n := minFields + g.r.Intn(maxFields-minFields+1)
	for k := range n {
		f := ffield{name: fmt.Sprintf("%s%d", formulaField, k), ty: g.genType()}
		switch {
		case k == 0 && hasSub:
			f.shape = shapeSub
		case k == 1 && hasVar:
			f.shape = shapeVariant
		case g.r.OneIn(optionalOneIn):
			f.shape = shapeOptional
		}
		g.p.fields = append(g.p.fields, f)
	}
	if pre && !slices.ContainsFunc(g.p.fields, func(f ffield) bool { return f.shape == shapePlain }) {
		g.p.fields = append(g.p.fields, ffield{name: fmt.Sprintf("%s%d", formulaField, len(g.p.fields)), ty: g.genType()})
	}
	if needs.optional && !slices.ContainsFunc(g.p.fields, func(f ffield) bool { return f.shape == shapeOptional }) {
		g.p.fields = append(g.p.fields, ffield{name: fmt.Sprintf("%s%d", formulaField, len(g.p.fields)), ty: g.genType(), shape: shapeOptional})
	}
	if needs.optF32 && !slices.ContainsFunc(g.p.fields, optFloat) {
		g.p.fields = append(g.p.fields, ffield{name: fmt.Sprintf("%s%d", formulaField, len(g.p.fields)), ty: f32Type, shape: shapeOptional})
	}
	for j := range len(g.p.fields) {
		if g.p.fields[j].shape == shapeSub {
			for h := range 1 + g.r.Intn(maxSubFields) {
				g.p.sub = append(g.p.sub, fvar{name: fmt.Sprintf("%s%d", formulaSubField, h), ty: g.genType()})
			}
		}
	}
	for k := range maxPre * boolInt(pre) {
		f := &ffn{name: fmt.Sprintf("%s%d", formulaPre, k), pre: true, result: g.genType().base()}
		g.enter(f, true)
		f.last = fstmt{unit: -1, expr: g.expr(f.result, maxFormulaDepth)}
		g.p.pre = append(g.p.pre, f)
	}
	for range formulaRecvs {
		g.p.recvs = append(g.p.recvs, g.receiver())
	}
}

// receiver is one test receiver's field values; an optional field left out is none.
func (g *fgen) receiver() []string {
	vals := make([]string, len(g.p.fields))
	for k, f := range g.p.fields {
		switch f.shape {
		case shapeOptional:
			if g.r.OneIn(2) {
				vals[k] = g.value(f.ty)
			}
		case shapeSub:
			parts := make([]string, len(g.p.sub))
			for j, h := range g.p.sub {
				parts[j] = h.name + ": " + g.value(h.ty)
			}
			vals[k] = "{ " + strings.Join(parts, ", ") + " }"
		case shapeVariant:
			vals[k] = progen.Pick(g.r, []string{
				varCases[0] + " { " + varFields[0] + ": " + g.value(intType) + " }",
				varCases[1] + " { " + varFields[1] + ": " + g.value(floatType) + " }",
				varCases[2],
			})
		default:
			vals[k] = g.value(f.ty)
		}
	}
	return vals
}

// enter starts writing f: its parameters in scope and, for a method of the record (self), the
// reads of self: scalar fields and nested paths in scope, optional fields for ??, the variant
// for is, and the precomputed methods but from one of them.
func (g *fgen) enter(f *ffn, self bool) {
	g.fn, g.safe, g.letNum, g.varNum, g.binderNum, g.loops, g.opts, g.variant = f, f.lookup, 0, 0, 0, 0, nil, ""
	g.scope, g.lists, g.vars = nil, nil, nil
	for _, v := range f.params {
		if v.ty.list {
			g.lists = append(g.lists, v)
		} else {
			g.scope = append(g.scope, v)
		}
	}
	if !self {
		return
	}
	for _, fd := range g.p.fields {
		name := formulaSelf + fd.name
		switch fd.shape {
		case shapeOptional:
			g.opts = append(g.opts, fvar{name: name, ty: fd.ty})
		case shapeVariant:
			g.variant = name
		case shapeSub:
			for _, h := range g.p.sub {
				g.scope = append(g.scope, fvar{name: name + "." + h.name, ty: h.ty, tag: tagNested})
			}
		default:
			g.scope = append(g.scope, fvar{name: name, ty: fd.ty})
		}
	}
	for _, pm := range g.p.pre {
		if !f.pre {
			g.scope = append(g.scope, fvar{name: formulaSelf + pm.name + "()", ty: pm.result, tag: tagPreRead})
		}
	}
}

// prodOptional is an optional field of self of t's kind, or else a default (`self.f ?? d`), whose
// literal fits both the field's type and the destination's, which check it; nil when their
// ranges share no value.
func prodOptional(g *fgen, t ftype, depth int) *fnode {
	var opts []fvar
	for _, v := range g.opts {
		if v.ty.base() == t.base() {
			opts = append(opts, v)
		}
	}
	if len(opts) == 0 {
		return nil
	}
	v := progen.Pick(g.r, opts)
	dt := narrow(t, v.ty)
	if refined(dt) && dt.lo > dt.hi {
		return nil // no default fits both refinements: any literal breaks one (E3204)
	}
	n := g.node(t, tagOptional, "("+v.name+" ?? %s)", g.expr(dt, depth-1))
	n.dflt = n.kids[0]
	return typed(n, dt)
}

// prodIs tests the case of self's variant field (`self.f is alpha`).
func prodIs(g *fgen, t ftype, _ int) *fnode {
	if g.variant == "" {
		return nil
	}
	return g.node(t, tagIs, "("+g.variant+" is "+progen.Pick(g.r, varCases)+")")
}

// boolInt is 1 for true.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// fieldText is a field's type as Canon writes it.
func (p *fpkg) fieldText(f ffield) string {
	switch f.shape {
	case shapeOptional:
		return p.typeText(f.ty) + "?"
	case shapeSub:
		return formulaSub
	case shapeVariant:
		return formulaVariant
	}
	return p.typeText(f.ty)
}

// writeRecord writes the nested record and the variant its fields use, then the record: its
// fields, precomputed methods and the methods written.
func (p *fpkg) writeRecord(b *strings.Builder, only map[int]bool, keep []bool) {
	if len(p.sub) > 0 {
		fmt.Fprintf(b, "\n/// %s.\nrecord %s {\n", formulaSub, formulaSub)
		for _, h := range p.sub {
			fmt.Fprintf(b, "  /// %s.\n  %s: %s\n", h.name, h.name, p.typeText(h.ty))
		}
		b.WriteString("}\n")
	}
	if slices.ContainsFunc(p.fields, func(f ffield) bool { return f.shape == shapeVariant }) {
		b.WriteString(variantSrc)
	}
	fmt.Fprintf(b, "\n/// %s.\nrecord %s {\n", formulaRecord, formulaRecord)
	for _, f := range p.fields {
		fmt.Fprintf(b, "  /// %s.\n  %s: %s\n", f.name, f.name, p.fieldText(f))
	}
	for _, f := range p.pre {
		p.writeFn(b, f, "  ", keep)
	}
	for i, f := range p.fns {
		if f.method && p.written(i, only, keep) {
			p.writeFn(b, f, "  ", keep)
		}
	}
	b.WriteString("}\n")
}

// constructs counts the constructs p's whole tree holds, for the coverage judge.
func (p *fpkg) constructs() map[string]int {
	got := map[string]int{}
	for _, f := range append(slices.Clone(p.fns), p.pre...) {
		switch {
		case f.pre:
			got[tagPre]++
		case f.method:
			got[tagMethod]++
		case f.lookup:
			got[tagLookup]++
		}
		for _, v := range f.params {
			if !f.lookup {
				got[tagParam+typeTag(v.ty)]++
			}
		}
		if !f.pre {
			got[tagResult+typeTag(f.result)]++
		}
		eachStmt(stmtsOf(f), func(s fstmt) {
			got[s.tag]++
			for _, n := range s.nodes() {
				n.count(got)
			}
		})
	}
	got[tagPreNoCpp] = boolInt(p.readsPre(nil, p.all()))
	delete(got, "")
	return got
}

// count adds n's tree's tags to got.
func (n *fnode) count(got map[string]int) {
	if n == nil {
		return
	}
	got[n.tag]++
	for _, tag := range n.more {
		got[tag]++
	}
	for _, k := range n.kids {
		k.count(got)
	}
}

// typeTag is a parameter's or result's type as a construct.
func typeTag(t ftype) string {
	switch {
	case t.list:
		return tagList
	case t.sized != "":
		return tagSized
	case t.ranged:
		return tagRanged
	}
	return kindTags[t.kind]
}
