package gogen_test

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	controlPkgName = "ctl"
	controlGolden  = "testdata/control"
)

// ctl is a baked package whose translated fns use every control construct of CONFORMANCE.md §2.5 with hand-computed vectors; it has its own enums (a plain one, an @codes one), a variant and a record that reads it.
type ctl struct {
	tone, grade   *ir.Enum
	shape         *ir.Variant
	gadget        *ir.Record
	toneT, gradeT ir.TypeRef
	shapeT        ir.TypeRef
	incr, ten     *ir.ExportFn
	ranged        ir.TypeRef
}

func newCtl() *ctl {
	c := &ctl{}
	c.tone = &ir.Enum{Pkg: controlPkgName, Name: "Tone", Doc: "A tone.", Members: []*ir.EnumMember{
		{Name: "soft", Wire: "soft"}, {Name: "mid", Wire: "mid", Index: 1}, {Name: "loud", Wire: "loud", Index: 2},
	}}
	c.grade = &ir.Enum{Pkg: controlPkgName, Name: "Grade", Doc: "A grade.", Codes: &u8T, Members: []*ir.EnumMember{
		{Name: "low", Wire: "low", Code: 1}, {Name: "high", Wire: "high", Index: 1, Code: 2},
	}}
	circle := &ir.Case{Name: "circle", Wire: "circle", Doc: "A circle.", Fields: []*ir.Field{wired("r", "r", "Its radius.", intT)}}
	c.shape = &ir.Variant{Pkg: controlPkgName, Name: "Shape", Doc: "A shape.", Tag: "kind", Cases: []*ir.Case{circle, {Name: "dot", Wire: "dot", Doc: "A dot."}}}
	c.gadget = &ir.Record{Pkg: controlPkgName, Name: "Gadget", Doc: "A gadget.", Fields: []*ir.Field{wired("shape", "shape", "Its shape.", typed(c.shape, types.Variant))}}
	c.toneT, c.gradeT, c.shapeT = typed(c.tone, types.Enum), typed(c.grade, types.Enum), typed(c.shape, types.Variant)
	c.ranged = intT
	c.ranged.Range = &types.Bound{HasLo: true, HasHi: true, HiIncluded: true, Hi: types.Limit{I: 10}}
	return c
}

// memb is the enum member value at index i.
func memb(i int) *value.Member { return &value.Member{Index: i} }

// kind is the case kind a variant read passes.
func kind(i int) *value.CaseKind { return &value.CaseKind{Index: i} }

// arm is a match arm naming members, evaluating x; wild is the `_` arm.
func arm(x ir.PExpr, members ...int) *ir.MatchArm { return &ir.MatchArm{Members: members, X: x} }
func wild(x ir.PExpr) *ir.MatchArm                { return &ir.MatchArm{Default: true, X: x} }

// armB is a statement arm naming members, running body; wildB is the `_` one.
func armB(body *ir.Block, members ...int) *ir.MatchArm {
	return &ir.MatchArm{Members: members, Body: body}
}
func wildB(body *ir.Block) *ir.MatchArm { return &ir.MatchArm{Default: true, Body: body} }

func lit0(n int64) *ir.Lit { return lit(intT, num(n)) }

func add(x, y ir.PExpr) *ir.Binary { return bin(ir.OpAdd, intT, x, y) }
func gt(x, y ir.PExpr) *ir.Binary  { return bin(ir.OpGt, boolT, x, y) }

// setVar is `name = value` of an Int var; plus is `name += value`.
func setVar(name string, value ir.PExpr) *ir.AssignStmt {
	return &ir.AssignStmt{Name: name, T: intT, Value: value}
}

func plus(name string, value ir.PExpr) *ir.AssignStmt {
	return setVar(name, add(lcl(name), value))
}

func intVar(name string, value ir.PExpr) *ir.VarStmt {
	return &ir.VarStmt{Name: name, T: intT, Value: value}
}

func forTo(v string, lo, hi ir.PExpr, body ...ir.Stmt) *ir.ForRange {
	return &ir.ForRange{Var: v, Lo: lo, Hi: hi, Body: blk(body...)}
}

func forThrough(v string, lo, hi ir.PExpr, body ...ir.Stmt) *ir.ForRange {
	f := forTo(v, lo, hi, body...)
	f.Inclusive = true
	return f
}

func ifThen(cond ir.PExpr, then ...ir.Stmt) *ir.IfStmt {
	return &ir.IfStmt{Cond: cond, Then: blk(then...)}
}

// pkg is the package: its types, the helpers the bodies call, the gadget's method, then the fns in declaration order.
func (c *ctl) pkg() *ir.Package {
	order := 0
	next := func(s spec) *ir.ExportFn { order++; return s.build(order) }
	c.incr = next(spec{
		name: "incr", params: params(intT, "x"), result: intT, body: add(prm(0, intT), lit0(1)),
		vecs: []vec{ok(nil, num(2), num(1))},
	})
	c.ten = next(spec{
		name: "ten", params: params(intT, "x"), result: intT, body: bin(ir.OpDiv, intT, lit0(10), prm(0, intT)),
		vecs: []vec{ok(nil, num(5), num(2))},
	})
	for _, s := range c.methods() {
		c.gadget.Methods = append(c.gadget.Methods, next(s))
	}
	fns := []*ir.ExportFn{c.incr, c.ten}
	for _, group := range [][]spec{c.matchFns(), c.nestedFns(), c.varFns(), c.checkedFns(), c.forFns(), c.breakFns()} {
		for _, s := range group {
			fns = append(fns, next(s))
		}
	}
	emit := &ir.Emit{Target: ir.TargetGo, Out: "out/go/", Dir: controlPkgName + "/out/go", GoImport: calcModule, Mode: ir.ModeBaked, GoPackage: controlPkgName}
	return &ir.Package{
		Name: controlPkgName, Dir: controlPkgName, Types: []ir.Type{c.tone, c.grade, c.shape, c.gadget}, Fns: fns, Emits: []*ir.Emit{emit},
	}
}

// methods are the gadget's: a match on the variant kind a read passes.
func (c *ctl) methods() []spec {
	return []spec{{
		name: "size", params: params(intT, "n"), result: intT,
		reads: []*ir.Read{{Name: "shape", Path: []string{"shape"}, Type: c.shapeT}},
		body:  &ir.Match{T: intT, X: rd(0, c.shapeT), Arms: []*ir.MatchArm{arm(prm(0, intT), 0), arm(lit0(0), 1)}},
		vecs:  []vec{ok(vals(kind(0)), num(7), num(7)), ok(vals(kind(1)), num(0), num(7))},
	}}
}
