package cppgen_test

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const armoryPkg = "demo.armory"

// armory is a baked package whose translated fns hold refs into a table with an id enum in their locals, and store into every scalar type.
type armory struct {
	kind  *ir.Enum
	item  *ir.Record
	best  *ir.ExportFn
	kindT ir.TypeRef
	refT  ir.TypeRef
}

// armoryPackage is demo.armory: `let items: table Item`, `best(k) -> ref Item`, `pick` with a local named like the id enum, `stores` with a typed let of every scalar type, `spare` with a local named like the record.
func armoryPackage() *ir.Package {
	a := &armory{kind: enumOf("Kind", "sword", "axe")}
	a.kind.Pkg = armoryPkg
	a.kindT = ir.TypeRef{Kind: types.Enum, Named: a.kind}
	a.item = &ir.Record{Pkg: armoryPkg, Name: "Item", Fields: []*ir.Field{
		field("name", "name", "", tString), field("level", "level", "", tInt), field("kind", "kind", "", a.kindT),
	}}
	key := tString
	a.refT = ir.TypeRef{Kind: types.Ref, Key: &key, Ref: &ir.RefTarget{Coll: types.CollLet, Pkg: armoryPkg, Value: "items", Elem: a.item}}
	a.best = a.bestFn()
	emit := &ir.Emit{Target: ir.TargetCpp, Out: "out/", Dir: "demo/armory/out", Mode: ir.ModeBaked, Namespace: "demo::armory"}
	return &ir.Package{
		Name: armoryPkg, Dir: "demo/armory", Types: []ir.Type{a.kind, a.item}, Values: []*ir.Value{a.items()},
		Fns: []*ir.ExportFn{a.best, a.pickFn(), a.storesFn(), spareFn()}, Emits: []*ir.Emit{emit},
	}
}

// items is the table: starter and big.
func (a *armory) items() *ir.Value {
	rt := &types.RecordType{Pkg: armoryPkg, Name: "Item", Fields: []*types.Field{{Name: "name", Index: 0}, {Name: "level", Index: 1}, {Name: "kind", Index: 2}}}
	coll := &types.Collection{Kind: types.CollLet, Pkg: armoryPkg, Name: "items"}
	entry := func(id, name string, kind int) *value.Record {
		return &value.Record{T: rt, Fields: []value.Value{str(name), num(1), memberOf(kind)}, Ident: &value.Identity{Coll: coll, Key: value.Key{S: id}}}
	}
	elem := ir.TypeRef{Kind: types.Record, Named: a.item}
	return &ir.Value{Name: "items", IDs: []string{"starter", "big"}, Type: ir.TypeRef{Kind: types.Table, Elem: &elem},
		V: &value.Table{Entries: []*value.Record{entry("starter", "S", 0), entry("big", "B", 1)}}}
}

// bestFn is `fn best(k: Kind) -> ref Item { return match k { sword => items.starter  _ => items.big } }`.
func (a *armory) bestFn() *ir.ExportFn {
	k := param(0, a.kindT)
	return specOf("best", []*ir.Param{{Name: "k", Type: a.kindT}}, a.refT, block(
		ret(&ir.Match{T: a.refT, X: k, Arms: []*ir.MatchArm{exprArm(lit(a.refT, key("starter")), 0), exprDflt(lit(a.refT, key("big")))}}),
	), good(memberOf(0), key("starter")), good(memberOf(1), key("big"))).build()
}

// pickFn is `fn pick(k: Kind, n: Int) -> ref Item { let ItemId = n  let r = best(k)  if ItemId > 5 { return r }  return r }`.
func (a *armory) pickFn() *ir.ExportFn {
	r := &ir.LocalRef{T: a.refT, Name: "r"}
	return specOf("pick", []*ir.Param{{Name: "k", Type: a.kindT}, {Name: "n", Type: tInt}}, a.refT, block(
		&ir.LetStmt{Name: "ItemId", Value: param(1, tInt)},
		&ir.LetStmt{Name: "r", Value: &ir.CallFn{T: a.refT, Fn: a.best, Args: []ir.PExpr{param(0, a.kindT)}}},
		ifThen(compare(ir.OpGt, ref("ItemId"), intLit(5)), ret(r)),
		ret(r),
	), good(memberOf(0), num(9), key("starter")), good(memberOf(1), num(1), key("big"))).build()
}

// spareFn is `fn spare(n: Int) -> Int { let Item = n  return Item + 1 }`: a local named like a type the file declares and its body never writes.
func spareFn() *ir.ExportFn {
	return specOf("spare", params(tInt, "n"), tInt, block(
		&ir.LetStmt{Name: "Item", Value: param(0, tInt)},
		ret(add(ref("Item"), intLit(1))),
	), good(num(1), num(2))).build()
}

// scalarStores are a typed let of every scalar type a translated body stores into, and an untyped String let.
func (a *armory) scalarStores() []*ir.LetStmt {
	typed := func(name string, t ir.TypeRef, v ir.PExpr) *ir.LetStmt {
		return &ir.LetStmt{Name: name, Value: v, Check: &t}
	}
	x := param(0, tInt)
	return []*ir.LetStmt{
		typed("i8", tInt8, x), typed("i16", tInt16, x), typed("i32", tInt32, x), typed("u8", sized(8, false), x),
		typed("u16", tUInt16, x), typed("u32", sized(32, false), x), typed("u64", tUInt64, x),
		typed("ranged", within(tInt, bound(0, 100)), x),
		typed("f64", tFloat, param(1, tFloat)), typed("f32", tFloat32, &ir.Convert{T: tFloat32, X: param(1, tFloat)}),
		typed("wait", tDuration, param(2, tDuration)), typed("flag", tBool, param(5, tBool)), typed("which", a.kindT, param(4, a.kindT)),
		{Name: "label", Value: param(3, tString)},
	}
}

// storesFn stores its arguments into every scalar type, loops over one, and returns a template of an Int, an enum and a String local.
func (a *armory) storesFn() *ir.ExportFn {
	ps := []*ir.Param{{Name: "x", Type: tInt}, {Name: "f", Type: tFloat}, {Name: "d", Type: tDuration}, {Name: "s", Type: tString}, {Name: "k", Type: a.kindT}, {Name: "b", Type: tBool}}
	var stmts []ir.Stmt
	for _, s := range a.scalarStores() {
		stmts = append(stmts, s)
	}
	stmts = append(stmts, vr("total", tInt, intLit(0)), tally("i", ref("u8"), accumulate("total", ref("i8"))),
		ret(&ir.Template{T: tString, Parts: []ir.TemplatePart{
			{Text: "total=", X: ref("total")}, {Text: " kind=", X: &ir.LocalRef{T: a.kindT, Name: "which"}}, {Text: " label=", X: &ir.LocalRef{T: tString, Name: "label"}},
		}}))
	args := func(x int64) []value.Value {
		return []value.Value{num(x), flt(1.5), dur(1000), str("hi"), memberOf(1), boolean(true)}
	}
	return specOf("stores", ps, tString, block(stmts...),
		good(append(args(3), str("total=9 kind=axe label=hi"))...), fails(codeWidth, args(300)...), fails(codeRange, args(120)...)).build()
}
